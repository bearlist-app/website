package main

import (
	"bearlist/website/internal/pub"
	"net/http"
	"net/http/cookiejar"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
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
	for _, act := range []string{"release-prepare", "release-upload", "release-commit", "reject"} {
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
	post("reject", map[string]string{"ID": j.ID, "Reason": "失败的任务"}, 400)
	submit := func() string {
		post("release-prepare", []pub.Item{ios}, 200)
		id := a.state().Jobs[0].ID
		post("release-commit", map[string]any{"ID": id, "Draft": true}, 200)
		return id
	}
	id := submit()
	for _, reason := range []string{"  ", strings.Repeat("长", 501)} {
		post("reject", map[string]string{"ID": id, "Reason": reason}, 400)
	}
	rejection := map[string]string{"ID": id, "Reason": "  需要核对兼容性  "}
	post("reject", rejection, 200)
	post("reject", rejection, 400)
	post("publish", rejection, 400)
	post("release-prepare", []pub.Item{ios}, 400)
	state := a.state()
	rejected := state.Jobs[0]
	if rejected.State != "rejected" || rejected.RejectionReason != "需要核对兼容性" || rejected.RejectedAt == 0 || len(state.History) > 0 || !strings.Contains(state.Logs[0].Event, id) || strings.Contains(enc(rejected.Job), "需要核对兼容性") {
		t.Fatal("rejection not persisted privately")
	}
	ios.Compatibility = "支持 iOS 17"
	next := submit()
	post("publish", map[string]string{"ID": next}, 200)
	post("reject", map[string]string{"ID": next, "Reason": "已发布"}, 400)
	if next == id || len(a.catalog()) != 1 || a.state().Jobs[1].State != "rejected" {
		t.Fatal("resubmission overwrote rejection")
	}
}
func TestVersionReviewBrowser(t *testing.T) {
	script := os.Getenv("QA_REVIEW_BROWSER")
	if script == "" {
		t.Skip("QA_REVIEW_BROWSER required")
	}
	a, url := fixture(t)
	now := time.Now().Unix()
	var history []Record
	job := Task{Created: now, Job: pub.Job{ID: random(), State: "draft"}}
	for _, platform := range []string{"windows-amd64", "darwin-arm64", "linux-amd64"} {
		item := pub.Item{Platform: platform, Build: 20207, Hash: pub.Hash([]byte(platform)), Notes: pub.Notes{Title: "新建任务默认安排在今天", Version: "2.2.7", Changes: []string{"在收集箱添加任务时，未选择日期的任务默认安排在本地当天。", "保留手动选择的日期和已有任务的排期。"}, Features: []string{"任务清单", "桌面小组件", "多端同步"}}}
		item.Name = item.Filename()
		job.Files = append(job.Files, pub.Upload{ID: random(), Item: item})
		for _, version := range []string{"2.2.6", "2.2.5"} {
			item.Version = version
			item.Build = 20206
			item.Title = "优化设置布局和桌面小组件的位置"
			if version == "2.2.5" {
				item.Build = 20205
				item.Title = "任务列表新增备注预览"
			}
			item.Name = item.Filename()
			history = append(history, Record{Item: item, ID: platform + "-" + version, At: now - 86400})
		}
	}
	a.set("", "storage", Storage{Bucket: "demo-12345678", Mode: "env"}, "catalog", history, "task:"+job.ID, job)
	t.Setenv("TEST_URL", url)
	t.Setenv("TEST_PASSWORD", a.password)
	if out, err := exec.Command("node", script).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	s := a.state()
	if len(s.Jobs) != 1 || s.Jobs[0].State != "rejected" || len(s.Jobs[0].Files) != 3 || enc(s.History) != enc(history) {
		t.Fatal("batch rejection affected history or changed the files")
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
