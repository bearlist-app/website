package main

import (
	"bearlist/website/internal/pub"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestUploadRetry(t *testing.T) {
	for _, code := range []int{503, 429, 403} {
		var calls atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			b, _ := io.ReadAll(r.Body)
			if !strings.Contains(string(b), "YWJj") || r.Method != "POST" || r.Header.Get("Authorization") != "Bearer qa" {
				t.Error("unexpected upload")
			}
			if calls.Add(1) == 1 {
				w.WriteHeader(code)
				return
			}
			io.WriteString(w, "{\"next\":3}")
		}))
		defer srv.Close()
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "client"), []byte("abc"), 0600); err != nil {
			t.Fatal(err)
		}
		f := pub.Upload{Item: pub.Item{Platform: "windows-amd64", Name: "client", Size: 3}, ID: "file"}
		t.Setenv("BEAR_RELEASE_URL", srv.URL)
		t.Setenv("BEAR_RELEASE_TOKEN", "qa")
		err := uploadFile("task", f, dir, client, func(time.Duration) {}, pub.SmallChunk)
		if code == 403 {
			if err == nil || strings.Contains(err.Error(), "private") || calls.Load() != 1 {
				t.Fatal("unsafe error or retry")
			}
		} else if err != nil || calls.Load() != 2 {
			t.Fatal(err, calls.Load())
		}
	}
}

func TestRejectExternalUpload(t *testing.T) {
	var calls atomic.Int32
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { calls.Add(1) }))
	defer target.Close()
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL, http.StatusTemporaryRedirect)
	}))
	defer site.Close()
	t.Setenv("BEAR_RELEASE_URL", site.URL)
	t.Setenv("BEAR_RELEASE_TOKEN", "qa")
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "client"), []byte("abc"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, addr := range []string{target.URL, ""} {
		f := pub.Upload{ID: "file", URL: addr, Item: pub.Item{Platform: "windows-amd64", Name: "client", Size: 3}}
		if err := uploadFile("task", f, dir, client, func(time.Duration) {}, pub.SmallChunk); err == nil || calls.Load() != 0 {
			t.Fatal("external upload was not blocked")
		}
	}
}
