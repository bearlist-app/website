package main

import (
	"bearlist/website/internal/pub"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTransport(t *testing.T) {
	for _, s := range []string{"http://example.org", "ftp://example.org", "https://user@example.org", "http://127.0.0.1.example.org"} {
		if safe(s) {
			t.Fatal(s)
		}
	}
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/upload" {
			b, _ := io.ReadAll(r.Body)
			if !strings.Contains(string(b), "cGtn") || r.Header.Get("Authorization") != "Bearer qa" {
				t.Error("bad upload")
			}
			io.WriteString(w, "{\"next\":3}")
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
	if err := uploadBatch(pub.Job{ID: "job", Files: []pub.Upload{{Item: item, ID: "file"}}}, dir); err != nil {
		t.Fatal(err)
	}
}

func TestResumeMatchesBatch(t *testing.T){
 item:=pub.Item{Platform:"linux-amd64",Name:"pkg",Hash:"abc",Notes:pub.Notes{Version:"2.2.1",Changes:[]string{"优化"}}}
 job:=pub.Job{Files:[]pub.Upload{{Item:item}}}
 if !matchesBatch(job,[]pub.Item{item})||matchesBatch(job,nil){t.Fatal("batch size")}
 item.Changes=[]string{"different"}
 if matchesBatch(job,[]pub.Item{item}){t.Fatal("different notes")}
}
