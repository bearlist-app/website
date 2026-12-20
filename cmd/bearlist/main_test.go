package main

import (
	"bearlist/website/internal/pub"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestTransport(t *testing.T) {
	for _, s := range []string{"http://example.org", "ftp://example.org", "https://user@example.org", "http://127.0.0.1.example.org"} {
		if safe(s) {
			t.Fatal(s)
		}
	}
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "PUT" {
			b, _ := io.ReadAll(r.Body)
			if string(b) != "pkg" || r.Header.Get("Authorization") != "" {
				t.Error("bad upload")
			}
			return
		}
		if r.Header.Get("Authorization") != "Bearer qa" {
			t.Error("missing token")
		}
		io.WriteString(w, `{"State":"published"}`)
	}))
	defer ts.Close()
	t.Setenv("BEAR_RELEASE_TOKEN", "qa")
	t.Setenv("BEAR_RELEASE_URL", ts.URL)
	if call("/status", nil).State != "published" {
		t.Fatal("bad response")
	}
	item := pub.Item{Notes: pub.Notes{Version: "1.2.3"}, Platform: "android", Size: 3}
	item.Name = item.Filename()
	dir := t.TempDir()
	check(os.WriteFile(filepath.Join(dir, item.Name), []byte("pkg"), 0600))
	upload(pub.Upload{Item: item, URL: ts.URL}, dir)
}
