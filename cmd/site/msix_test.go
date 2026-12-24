package main

import (
	"archive/zip"
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"bearlist/website/internal/pub"
	"bearlist/website/internal/release"
)

// Synthetic container, never a real Windows signature. The cryptographic
// manifest is tested independently without a production key.
func msixFixture(t *testing.T, name, version, arch string, signed bool) []byte {
	t.Helper()
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for _, part := range []string{"AppxManifest.xml", "AppxBlockMap.xml", "[Content_Types].xml", "AppxSignature.p7x"} {
		if !signed && part == "AppxSignature.p7x" {
			continue
		}
		w, err := z.Create(part)
		if err != nil {
			t.Fatal(err)
		}
		text := "fixture"
		if part == "AppxManifest.xml" {
			publisher := "CN=Fixture"
			if name == "BearList.DirectPreview" {
				publisher = release.UnsignedPublisher
			}
			text = "<Package><Identity Name=\"" + name + "\" Publisher=\"" + publisher + "\" ProcessorArchitecture=\"" + arch + "\" Version=\"" + version + "\"/></Package>"
		}
		if _, err = io.WriteString(w, text); err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestMSIXRelease(t *testing.T) {
	t.Run("signed", func(t *testing.T) { testMSIXRelease(t, false) })
	t.Run("unsigned", func(t *testing.T) { testMSIXRelease(t, true) })
}

func testMSIXRelease(t *testing.T, unsigned bool) {
	const version = "2.2.13"
	for _, bad := range [][]byte{
		[]byte("MSI"),
		msixFixture(t, "BearList.StorePreview", "2.2.13.0", "x64", true),
		msixFixture(t, "Example", "2.2.13.0", "x64", false),
		msixFixture(t, "Example", "2.2.12.0", "x64", true),
		msixFixture(t, "Example", "2.2.13.0", "arm64", true),
	} {
		if release.CheckMSIX(bytes.NewReader(bad), int64(len(bad)), version, false) == nil {
			t.Fatal("bad package accepted")
		}
	}
	for _, bad := range [][]byte{
		msixFixture(t, "Example", "2.2.13.0", "x64", false),
		msixFixture(t, "BearList.StorePreview", "2.2.13.0", "x64", false),
		msixFixture(t, "BearList.DirectPreview", "2.2.13.0", "x64", true),
		msixFixture(t, "BearList.DirectPreview", "2.2.13.0", "arm64", false),
	} {
		if release.CheckMSIX(bytes.NewReader(bad), int64(len(bad)), version, true) == nil {
			t.Fatal("invalid unsigned package accepted")
		}
	}
	a, _, storage, template := cdnFixture(t)
	a.set("", "catalog", []Record{})
	pk, sk, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	task := Task{Storage: storage, Job: pub.Job{ID: random()}}
	for _, platform := range []string{"windows-amd64", release.WindowsMSIX} {
		payload := []byte("legacy")
		if platform == release.WindowsMSIX {
			if unsigned {
				payload = msixFixture(t, "BearList.DirectPreview", "2.2.13.0", "x64", false)
			} else {
				payload = msixFixture(t, "Example", "2.2.13.0", "x64", true)
			}
		}
		m := release.Manifest{Version: version, Platform: platform, SHA256: pub.Hash(payload), UnsignedMSIX: unsigned && platform == release.WindowsMSIX}
		if err = m.Sign(sk); err != nil || !m.Verify(pk, platform) {
			t.Fatal("sign manifest", err)
		}
		if platform == release.WindowsMSIX && (m.Verify(pk, "windows-amd64") || m.Filename() != "BearList-2.2.13-windows-amd64.msix") {
			t.Fatal("wrong target")
		}
		altered := m
		altered.UnsignedMSIX = !m.UnsignedMSIX
		if altered.Verify(pk, platform) {
			t.Fatal("unsigned status not bound to signature")
		}
		i := template.Item
		i.Version, i.Platform, i.Name, i.Hash, i.Signed, i.Size = version, platform, m.Filename(), m.SHA256, &m, int64(len(payload))
		if !pub.Target.MatchString(platform) || i.Filename() != m.Filename() {
			t.Fatal("target not supported")
		}
		if err = i.Validate(); err == nil || !strings.Contains(err.Error(), "签名清单") {
			t.Fatal("non-production release signature should fail", err)
		}
		id := random()
		if err = os.MkdirAll(filepath.Dir(a.stageFile(id)), 0700); err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(a.stageFile(id), payload, 0600); err != nil {
			t.Fatal(err)
		}
		task.Files = append(task.Files, pub.Upload{ID: id, Item: i})
	}
	if err = a.finish(&task, true, "test"); err != nil {
		t.Fatal(err)
	}
	if len(a.catalog()) != 0 || task.State != "draft" {
		t.Fatal("draft exposed")
	}
	act := func(action, id string) {
		r := httptest.NewRequest("POST", "/", strings.NewReader(enc(map[string]string{"ID": id, "Reason": "test"})))
		if _, err := a.moderate(action, r); err != nil {
			t.Fatal(err)
		}
	}
	act("publish", task.ID)
	if len(a.catalog()) != 2 {
		t.Fatal("missing installer")
	}
	routes := a.routes()
	get := func(path string, code int) string {
		w := httptest.NewRecorder()
		routes.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != code {
			t.Fatalf("%s: %d", path, w.Code)
		}
		return w.Body.String()
	}
	get("/downloads/"+task.Files[0].ID, http.StatusFound)
	get("/downloads/"+task.Files[1].ID, http.StatusFound)
	if !strings.Contains(get("/api/catalog?device=downloads", 200), release.WindowsMSIX) {
		t.Fatal("MSIX not listed")
	}
	if strings.Contains(get("/api/catalog?device=downloads", 200), "\"UnsignedMSIX\":true") != unsigned {
		t.Fatal("wrong unsigned label")
	}
	get("/updates/windows-amd64-msix.json", 404)
	get("/updates/"+task.Files[1].Item.Name, 404)
	if get("/updates/windows-amd64.json", 200) != enc(task.Files[0].Item.Signed) {
		t.Fatal("MSI manifest changed")
	}
	act("withdraw", task.Files[1].ID)
	get("/downloads/"+task.Files[1].ID, 404)
	if strings.Contains(get("/api/catalog?device=downloads", 200), release.WindowsMSIX) {
		t.Fatal("withdrawn installer listed")
	}
	if get("/updates/"+task.Files[0].Item.Name, 200) != "legacy" {
		t.Fatal("MSI update broken")
	}
}
