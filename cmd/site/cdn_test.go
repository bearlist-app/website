package main

import (
	"bearlist/website/internal/pub"
	"bearlist/website/internal/release"
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestCDNDomain(t *testing.T) {
	for raw, want := range map[string]string{" ": "", " Dl.Example.com ": "dl.example.com", "HTTPS://downloads-2.example.com/": "downloads-2.example.com"} {
		if got, err := normalizeCDN(raw); err != nil || got != want {
			t.Errorf("%q -> %q, %v", raw, got, err)
		}
	}
	for _, raw := range []string{"https://", "http://cdn.example.org", "//example.com", "https://admin@x.com", "host.example.org:443", "x.com/a", "x.com?q", "x.com#id", "*.example.com", "a..com", "localhost", "127.0.0.1", "[::1]", "a.local", "bad-.org", "a.com\n.location", strings.Repeat("a", 64) + ".org"} {
		if _, err := normalizeCDN(raw); err == nil {
			t.Errorf("accepted %q", raw)
		}
	}
}

func cdnFixture(t *testing.T) (*App, string, Storage, Record) {
	a, base := fixture(t)
	origin := Storage{Bucket: "demo-12345678", Region: "ap-guangzhou", Prefix: "releases/", Mode: "env"}
	item := pub.Item{Notes: pub.Notes{Version: "2.2.8", Title: "Android 更新", Changes: []string{"新增语音输入"}, Features: []string{"清单"}}, Platform: "android", Build: 20208}
	item.Name = item.Filename()
	row := Record{Item: item, Storage: origin, ID: random()}
	row.Key = origin.Prefix + row.Platform + "/" + row.ID + "/" + row.Name
	a.set("", "storage", origin, "catalog", []Record{row})
	return a, base, origin, row
}

func TestCDNSettingsAndDownload(t *testing.T) {
	a, _, origin, rec := cdnFixture(t)
	routes := a.routes()
	const host = "dl.example.com"
	settings := storageSettings{Storage: origin, CDNDomain: "HTTPS://DL.Example.com/"}
	cookie := &http.Cookie{Name: "bear_admin"}
	post := func(action string, data any, status int) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest("POST", "/api/admin/"+action, strings.NewReader(enc(data)))
		req.Header.Set("Content-Type", "application/json")
		req.AddCookie(cookie)
		w := httptest.NewRecorder()
		routes.ServeHTTP(w, req)
		if w.Code != status {
			t.Fatalf("%s status %d", action, w.Code)
		}
		return w
	}
	get := func(path string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		routes.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		return w
	}
	link := "/downloads/" + rec.ID
	signed := func() {
		t.Helper()
		url := get(link).Header().Get("Location")
		if !strings.HasPrefix(url, qaEndpoint+"/") || !strings.Contains(url, "q-sign") || !strings.Contains(url, "response-content-type") {
			t.Fatal("expected original signed APK download")
		}
	}
	signed()
	post("enable", settings, 401)
	cookie = post("login", map[string]string{"Password": a.password}, 200).Result().Cookies()[0]
	want := "https://" + host + "/" + rec.Key
	if !strings.Contains(post("test", settings, 200).Body.String(), want) {
		t.Fatal("missing preview")
	}
	signed()
	post("enable", settings, 200)
	if a.storage() != origin || a.state().Storage.CDNDomain != host {
		t.Fatal("storage changed or CDN not persisted")
	}
	badSettings := settings
	badSettings.CDNDomain = "http://example.com"
	post("enable", badSettings, 400)
	w := get(link + "?q-signature=ignored")
	if w.Code != 302 || w.Header().Get("Location") != want || !strings.Contains(w.Header().Get("Cache-Control"), "no-store") {
		t.Fatal("unexpected redirect")
	}
	if strings.Contains(get("/api/catalog?device=downloads").Body.String(), host) {
		t.Fatal("CDN settings leaked into catalog")
	}
	for _, field := range []string{"bucket", "region", "prefix", "backup", "withdrawn"} {
		r := rec
		switch field {
		case "bucket":
			r.Storage.Bucket = "other-12345678"
		case "region":
			r.Storage.Region = "ap-shanghai"
		case "prefix":
			r.Storage.Prefix = "other/"
		case "backup":
			r.Key = backups + "private"
		case "withdrawn":
			r.Reason = "withdrawn"
		}
		if settings.cdnURL(r) != "" {
			t.Errorf("unexpected CDN for %s", field)
		}
	}
	for _, platform := range []string{"windows-amd64", "darwin-arm64", "linux-amd64"} {
		desktop := rec
		desktop.Platform = platform
		desktop.Name = desktop.Filename()
		desktop.Key = origin.Prefix + platform + "/" + desktop.ID + "/" + desktop.Name
		desktop.Signed = &release.Manifest{Platform: platform}
		a.set("", "catalog", []Record{desktop})
		if get(link).Header().Get("Location") != "https://"+host+"/"+desktop.Key {
			t.Fatal(platform)
		}
		manifest := "/updates/" + platform + ".json"
		for _, domain := range []string{"", "new.example.org", host} {
			settings.CDNDomain = domain
			post("enable", settings, 200)
			r := get(manifest)
			if r.Code != 200 || r.Body.String() != enc(desktop.Signed) || r.Header().Get("X-BearList-Update-URL") != settings.cdnURL(desktop) {
				t.Fatalf("incorrect update metadata for %s with %q", platform, domain)
			}
		}
		if err := origin.put(desktop.Key, bytes.NewReader([]byte("binary"))); err != nil {
			t.Fatal(err)
		}
		if u := get("/updates/" + desktop.Name); u.Code != 200 || u.Body.String() != "binary" {
			t.Fatal("updater must not redirect")
		}
		desktop.Reason = "withdrawn"
		a.set("", "catalog", []Record{desktop})
		if u := get(manifest); u.Code != 404 || u.Header().Get("X-BearList-Update-URL") != "" {
			t.Fatal("withdrawn update advertised")
		}
	}
	a.set("", "catalog", []Record{rec})
	settings.CDNDomain = "new.example.org"
	post("enable", settings, 200)
	if get(link).Header().Get("Location") != "https://new.example.org/"+rec.Key {
		t.Fatal("old record did not switch")
	}
	settings.CDNDomain = ""
	post("enable", settings, 200)
	signed()
	settings.CDNDomain = host
	post("enable", settings, 200)
	post("withdraw", map[string]string{"ID": rec.ID, "Reason": "退回"}, 200)
	if get(link).Code != 404 || strings.Contains(post("test", settings, 200).Body.String(), "DownloadURL") {
		t.Fatal("withdrawn package accessible")
	}
}

func TestCDNBrowser(t *testing.T) {
	script := os.Getenv("QA_CDN_BROWSER")
	if script == "" {
		t.Skip("set QA_CDN_BROWSER for browser QA")
	}
	a, base, _, _ := cdnFixture(t)
	t.Setenv("TEST_URL", base)
	t.Setenv("TEST_PASSWORD", a.password)
	if out, err := exec.Command("node", script).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	} else {
		t.Log(string(out))
	}
}
