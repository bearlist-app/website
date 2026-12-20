package main

import (
	"bearlist/website/internal/pub"
	"net/http"
	"net/http/cookiejar"
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestAdminDraftOnly(t *testing.T) {
	a, url := fixture(t)
	a.set("", "storage", Storage{Bucket: "demo-12345678", Region: "ap-guangzhou", Prefix: "releases/", Mode: "env"})
	jar, _ := cookiejar.New(nil)
	c := &http.Client{Jar: jar}
	post := func(action string, body any, want int) {
		t.Helper()
		r, err := c.Post(url+"/api/admin/"+action, "application/json", strings.NewReader(enc(body)))
		if err != nil {
			t.Fatal(err)
		}
		defer r.Body.Close()
		if r.StatusCode != want {
			t.Fatalf("%s: %d", action, r.StatusCode)
		}
	}
	for _, act := range []string{"release-prepare", "release-upload", "release-commit"} {
		post(act, nil, 401)
	}
	post("login", map[string]string{"Password": a.password}, 200)
	i := pub.Item{Platform: "android", Build: 123, Notes: pub.Notes{Title: "新版", Version: "1.2.3", Features: []string{"任务"}, Changes: []string{" "}}, Size: 3, Hash: pub.Hash([]byte("abc"))}
	i.Name = i.Filename()
	post("release-prepare", []pub.Item{i}, 400)
	i.Changes = []string{"优化日历"}
	ios := pub.Item{Platform: "ios", Build: 123, Notes: pub.Notes{Title: "新版", Version: "1.2.4", Features: []string{"任务"}, Changes: []string{"优化日历"}, Store: "https://apps.apple.com/app/id123456789"}}
	post("release-prepare", []pub.Item{i, ios}, 400)
	post("release-prepare", []pub.Item{i}, 200)
	j := a.state().Jobs[0]
	part := pub.Chunk{ID: j.ID, File: j.Files[0].ID, Data: []byte("abc")}
	post("release-upload", part, 200)
	post("release-commit", map[string]any{"ID": j.ID, "Draft": false}, 400)
	post("release-commit", map[string]any{"ID": j.ID, "Draft": true}, 400) // malformed APK
	if len(a.catalog()) > 0 || len(a.tokens()) > 0 || a.state().Jobs[0].State != "failed" {
		t.Fatal("invalid upload side effects")
	}
}
func TestAdminUploadBrowser(t *testing.T) {
	script := os.Getenv("QA_ADMIN_BROWSER")
	if script == "" {
		t.Skip("QA_ADMIN_BROWSER required")
	}
	a, url := fixture(t)
	a.set("", "storage", Storage{Bucket: "demo-12345678", Region: "ap-guangzhou", Prefix: "releases/", Mode: "env"})
	t.Setenv("TEST_URL", url)
	t.Setenv("TEST_PASSWORD", a.password)
	out, err := exec.Command("node", script).CombinedOutput()
	if err != nil {
		t.Fatalf("%v %s", err, out)
	}
	t.Log(string(out))
	jobs := a.state().Jobs
	if len(jobs) != 1 || len(jobs[0].Files) != 3 || jobs[0].State != "draft" || len(a.catalog()) > 0 {
		t.Fatal("expected a private three-platform draft")
	}
	publish := func() error {
		r, _ := http.NewRequest("POST", "/", strings.NewReader(enc(map[string]string{"ID": jobs[0].ID})))
		_, err := a.moderate("publish", r)
		return err
	}
	original := jobs[0].Files[2].Item.Hash
	jobs[0].Files[2].Item.Hash = "bad"
	a.set("", "task:"+jobs[0].ID, jobs[0])
	if publish() == nil || len(a.catalog()) != 0 || a.state().Jobs[0].State != "draft" {
		t.Fatal("partial publication")
	}
	jobs[0].Files[2].Item.Hash = original
	a.set("", "task:"+jobs[0].ID, jobs[0])
	if publish() != nil || len(a.catalog()) != 3 || a.state().Jobs[0].State != "published" {
		t.Fatal("batch not published")
	}
	for _, record := range a.catalog() {
		if record.Version != jobs[0].Files[0].Item.Version || (record.Platform == "linux-amd64") != (record.Changes[0] == "优化 Linux 托盘") {
			t.Fatal("wrong version or platform notes")
		}
	}
}
