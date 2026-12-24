package main

import (
	"bearlist/website/internal/pub"
	"encoding/json"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// The server embeds the entire dist directory, including any stale chunks.
func TestPublishedBundles(t *testing.T) {
	files, err := fs.Glob(assets, "dist/assets/*.js")
	if err != nil || len(files) == 0 {
		t.Fatal("missing compiled site assets", err)
	}
	for _, name := range files {
		b, err := assets.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(b), "/deploy") || strings.Contains(string(b), "自建同步服务") {
			t.Errorf("%s still contains the retired guide", name)
		}
	}
}

func TestWebsitePages(t *testing.T) {
	handler := (&App{}).routes()
	for path, want := range map[string]int{
		"/": 200, "/download": 200, "/history": 200, "/admin": 200,
		"/deploy": 404, "/deploy/": 404,
	} {
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		if w.Code != want {
			t.Errorf("GET %s returned %d, want %d", path, w.Code, want)
		}
	}
}

func TestPublishBoundaries(t *testing.T) {
	a, url := fixture(t)
	raw := random()
	token := Token{pub.Hash([]byte(raw)), "ci", "ios", true, time.Now().Unix() + 3600}
	a.set("", "tokens", []Token{token})
	call := func(route string, v any, want int) pub.Job {
		req, _ := http.NewRequest("POST", url+"/api/releases/"+route, strings.NewReader(enc(v)))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+raw)
		resp, e := http.DefaultClient.Do(req)
		if e != nil {
			t.Fatal(e)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		if resp.StatusCode != want {
			t.Fatalf("%s got %d %s", route, resp.StatusCode, b)
		}
		var j pub.Job
		if want == 200 {
			if e = json.Unmarshal(b, &j); e != nil {
				t.Fatal(e)
			}
		}
		return j
	}
	i := pub.Item{Platform: "ios", Build: 100, Notes: pub.Notes{Version: "2.10.0", Title: "测试", Changes: []string{"新增功能"}, Features: []string{"任务"}, Store: "https://apps.apple.com/cn/app/id123456789"}}
	call("prepare", []pub.Item{i}, 400)
	a.set("", "storage", Storage{Bucket: "demo-12345678", Region: "ap-guangzhou", Prefix: "releases/", Mode: "env"})
	invalid := i
	invalid.Store = "https://example.com/id1"
	call("prepare", []pub.Item{invalid}, 400)
	call("prepare", []pub.Item{i, i}, 400)
	apk := i
	apk.Store = ""
	apk.Platform = "android"
	apk.Name = apk.Filename()
	apk.Size = 3
	apk.Hash = pub.Hash([]byte("abc"))
	call("prepare", []pub.Item{apk}, 400)
	token.Scope = "*"
	a.set("", "tokens", []Token{token})
	batch := call("prepare", []pub.Item{i, apk}, 200)
	if batch.Files[1].URL != "" || batch.UploadMode != pub.UploadMode {
		t.Fatal("external upload")
	}
	part := pub.Chunk{ID: batch.ID, File: batch.Files[1].ID, Data: []byte("xyz")}
	part.Offset = 3
	call("upload", part, 400)
	part.Offset = 0
	call("upload", part, 200)
	call("upload", part, 200)
	call("commit", map[string]string{"ID": batch.ID}, 400)
	if len(a.catalog()) != 0 || call("status", map[string]string{"ID": batch.ID}, 200).State != "failed" {
		t.Fatal("partial publication")
	}
	publish := func(it pub.Item, want int) {
		j := call("prepare", []pub.Item{it}, 200)
		call("commit", map[string]string{"ID": j.ID}, want)
	}
	publish(i, 200)
	i.Version = "2.9.0"
	i.Features = []string{"旧功能"}
	publish(i, 200)
	if rs := a.catalog(); len(rs) != 2 || rs[0].Version != "2.10.0" || rs[1].Features[0] != "旧功能" {
		t.Fatal(rs)
	}
	i.Build++
	publish(i, 400)
	token.Expires = 1
	a.set("", "tokens", []Token{token})
	call("prepare", []pub.Item{i}, 400)
}
func TestDownloadCenter(t *testing.T) {
	a, _ := fixture(t)
	rows := []Record{}
	for n, platform := range []string{"android", "ios", "windows-amd64", "android", "android", "darwin-arm64", "darwin-amd64"} {
		rec := Record{Item: pub.Item{Platform: platform}, ID: string(rune('a' + n)), Key: "private", Storage: Storage{Bucket: "hidden"}}
		if n == 0 {
			rec.Reason = "已撤回"
		}
		rows = append(rows, rec)
	}
	a.set("", "catalog", rows)
	r := httptest.NewRequest("GET", "/api/catalog?device=downloads", nil)
	r.Header.Set("User-Agent", "Windows")
	result, _ := a.public(httptest.NewRecorder(), r)
	got := result.([]Record)
	if len(got) != 4 || got[0].ID != "c" || got[1].ID != "d" || strings.Contains(enc(got), "private") || strings.Contains(enc(got), "hidden") {
		t.Fatal(got)
	}
	for _, ua := range []string{"Android", "HarmonyOS", "iPhone", "Macintosh Mobile", "Mobile"} {
		r.Header.Set("User-Agent", ua)
		result, _ = a.public(httptest.NewRecorder(), r)
		if got := result.([]Record); len(got) != 1 || got[0].ID != "d" {
			t.Fatalf("%s: %v", ua, got)
		}
	}
	a.set("", "catalog", rows[:1])
	result, _ = a.public(httptest.NewRecorder(), r)
	if len(result.([]Record)) != 0 {
		t.Fatal("withdrawn APK offered")
	}
}
func TestDevicesAndWithdrawal(t *testing.T) {
	a, url := fixture(t)
	rs := []Record{}
	for _, p := range []string{"android", "ios", "windows-amd64", "linux-amd64"} {
		rs = append(rs, Record{Item: pub.Item{Platform: p}, ID: p})
	}
	a.set("", "catalog", rs)
	for ua, want := range map[string]string{"Android Mobile": "android", "iPhone": "ios", "iPad": "ios", "Macintosh Mobile": "ios", "Windows": "windows-amd64"} {
		req, _ := http.NewRequest("GET", url+"/api/catalog?device=desktop", nil)
		req.Header.Set("User-Agent", ua)
		r, e := http.DefaultClient.Do(req)
		if e != nil {
			t.Fatal(e)
		}
		var got []Record
		json.NewDecoder(r.Body).Decode(&got)
		r.Body.Close()
		if len(got) == 0 || got[0].Platform != want || pub.Mobile(want) && len(got) != 1 {
			t.Fatal(ua, got)
		}
	}
	req := httptest.NewRequest("POST", "/", strings.NewReader(`{"ID":"windows-amd64","Reason":"已停用"}`))
	if _, e := a.moderate("withdraw", req); e != nil {
		t.Fatal(e)
	}
	r, e := http.Get(url + "/downloads/windows-amd64")
	if e != nil {
		t.Fatal(e)
	}
	defer r.Body.Close()
	if r.StatusCode != 404 {
		t.Fatal("withdrawal")
	}
}
func TestRetentionFailureAndOffline(t *testing.T) {
	a, _ := fixture(t)
	s := Storage{Bucket: "demo-12345678", Region: "ap-guangzhou", Prefix: "releases/", Mode: "env"}
	a.set("", "storage", s, "tokens", []Token{{ID: random()}})
	if e := a.runBackup(false); e != nil {
		t.Fatal(e)
	}
	h := a.state().Backups
	old := h[0]
	h[0].At = 1
	a.set("", "backups", h)
	k := os.Getenv("SITE_BACKUP_KEY")
	t.Setenv("SITE_BACKUP_KEY", "")
	if a.runBackup(false) == nil {
		t.Fatal("missing key")
	}
	t.Setenv("SITE_BACKUP_KEY", k)
	data, e := s.read(backups+old.ID, int64(old.Size))
	if e != nil {
		t.Fatal("lost old backup")
	}
	tmp := t.TempDir()
	in := filepath.Join(tmp, "snapshot.enc")
	must(os.WriteFile(in, data, 0600))
	orig := os.Args
	defer func() { os.Args = orig }()
	os.Args = []string{"site", "restore", in}
	offline(tmp)
	recovered := open(tmp, "http://localhost", random())
	defer recovered.db.Close()
	if recovered.storage() != s || len(recovered.tokens()) != 0 {
		t.Fatal("offline recovery")
	}
	data[12] ^= 1
	if unpack(data, filepath.Join(tmp, "bad")) == nil {
		t.Fatal("corruption")
	}
	if e = a.runBackup(false); e != nil {
		t.Fatal(e)
	}
	if _, e = s.read(backups+old.ID, int64(old.Size)); e == nil {
		t.Fatal("retention")
	}
	a.backup.Lock()
	if a.runBackup(true) == nil {
		t.Fatal("duplicate backup")
	}
	a.backup.Unlock()
}
func TestSignatureAndSchedule(t *testing.T) {
	p := Plan{On: true, Time: "02:00", Days: 30, Weekday: 1}
	now := time.Date(2026, 12, 20, 2, 0, 0, 0, cn)
	if time.Unix(p.due(now), 0).In(cn).Day() != 14 {
		t.Fatal("weekday")
	}
	x := pub.Item{Platform: "windows-amd64", Build: 123, Name: "BearList-2.2.0-windows-amd64.msi", Hash: strings.Repeat("0", 64), Size: 1, Notes: pub.Notes{Version: "2.2.0", Title: "x", Changes: []string{"a"}, Features: []string{"b"}}}
	if x.Validate() == nil {
		t.Fatal("missing signature")
	}
}
