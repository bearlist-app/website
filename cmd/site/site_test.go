package main

import (
	"bearlist/website/internal/pub"
	"bytes"
	"encoding/json"
	"fmt"
	"github.com/avast/apkverifier"
	"hash/crc64"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestSamples(t *testing.T) {
	dir := os.Getenv("QA_DIR")
	if dir == "" {
		t.Skip("QA_DIR required")
	}
	p := filepath.Join(dir, "BearList-2.2.0-android.apk")
	x, e := apkverifier.Verify(p, nil)
	if e != nil {
		t.Fatal(e)
	}
	h := pub.Hash(x.SignerCerts[0][0].Raw)
	t.Log("APK signer", h)
	t.Setenv("SITE_APK_SHA256", h)
	if e = verifyAPK(p, pub.Item{Notes: pub.Notes{Version: "2.2.0"}, Build: 20200}); e != nil {
		t.Fatal(e)
	}
}
func fixture(t *testing.T) (*App, string) {
	var mu sync.Mutex
	data := map[string][]byte{}
	bucket := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if strings.Contains(r.Header.Get("Authorization"), "q-ak=AKIDdenied") || (r.Header.Get("Authorization") == "" && !strings.Contains(r.URL.RawQuery, "q-sign")) {
			http.Error(w, "unsigned", 403)
			return
		}
		k := r.URL.Path
		t.Log(r.Method, k)
		switch r.Method {
		case "PUT":
			data[k], _ = io.ReadAll(r.Body)
			w.Header().Set("x-cos-hash-crc64ecma", fmt.Sprint(crc64.Checksum(data[k], crc64.MakeTable(crc64.ECMA))))
		case "GET", "HEAD":
			b, ok := data[k]
			if !ok {
				http.NotFound(w, r)
				return
			}
			// Simulate the response overrides on a signed object download.
			for _, h := range []string{"content-type", "content-disposition"} {
				if value := r.URL.Query().Get("response-" + h); value != "" {
					w.Header().Set(h, value)
				}
			}
			w.Header().Set("Content-Length", fmt.Sprint(len(b)))
			w.Write(b)
		case "DELETE":
			delete(data, k)
			w.WriteHeader(204)
		}
	}))
	qaEndpoint = bucket.URL
	t.Cleanup(func() { bucket.Close(); qaEndpoint = "" })
	t.Setenv("COS_SECRET_ID", "qa")
	t.Setenv("COS_SECRET_KEY", random())
	t.Setenv("SITE_BACKUP_KEY", random())
	a := open(t.TempDir(), "http://127.0.0.1", random())
	t.Cleanup(func() { a.db.Close() })
	ts := httptest.NewServer(a.routes())
	t.Cleanup(ts.Close)
	a.base = ts.URL
	return a, ts.URL
}
func TestFlow(t *testing.T) {
	a, url := fixture(t)
	jar, _ := cookiejar.New(nil)
	c := &http.Client{Jar: jar}
	post := func(act string, v any, status int) string {
		r, e := c.Post(url+"/api/admin/"+act, "application/json", strings.NewReader(enc(v)))
		if e != nil {
			t.Fatal(e)
		}
		defer r.Body.Close()
		b, _ := io.ReadAll(r.Body)
		if r.StatusCode != status {
			t.Fatalf("%s %d %s", act, r.StatusCode, b)
		}
		return string(b)
	}
	post("state", nil, 401)
	post("login", map[string]string{"Password": "bad"}, 400)
	post("login", map[string]string{"Password": a.password}, 200)
	post("backup", nil, 400)
	s := Storage{Bucket: "demo-12345678", Region: "ap-guangzhou", Prefix: "releases/", Mode: "env"}
	post("enable", Storage{Bucket: s.Bucket, Region: s.Region, Prefix: "backups/", Mode: "env"}, 400)
	post("test", s, 200)
	post("enable", s, 200)
	var key string
	json.Unmarshal([]byte(post("token", Token{Name: "CI", Scope: "*", Expires: time.Now().Unix() + 3600, Publish: true}, 200)), &key)
	post("plan", Plan{On: true, Time: "02:00", Days: 30, Weekday: -1}, 200)
	if os.Getenv("QA_DIR") != "" {
		dir := os.Getenv("QA_DIR")
		apk := filepath.Join(dir, "BearList-2.2.0-android.apk")
		x, e := apkverifier.Verify(apk, nil)
		if e != nil {
			t.Fatal(e)
		}
		t.Setenv("SITE_APK_SHA256", pub.Hash(x.SignerCerts[0][0].Raw))
		t.Setenv("BEAR_RELEASE_TOKEN", key)
		t.Setenv("BEAR_RELEASE_URL", url+"/api/releases")
		run := func(args ...string) error {
			cmd := exec.Command(os.Getenv("QA_CLI"), append([]string{"release", "publish", "--manifest", filepath.Join(dir, "clients.json"), "--notes", os.Getenv("QA_NOTES"), "--target", "windows-amd64,android"}, args...)...)
			b, e := cmd.CombinedOutput()
			t.Log(string(b))
			return e
		}
		if run("--draft") != nil || len(a.catalog()) != 0 {
			t.Fatal("draft")
		}
		j := a.state().Jobs[0]
		post("publish", map[string]string{"ID": j.ID}, 200)
		if run() != nil || len(a.catalog()) != 2 {
			t.Fatal("idempotency")
		}
		for _, p := range []string{"android", "desktop"} {
			req, _ := http.NewRequest("GET", url+"/api/catalog", nil)
			req.Header.Set("User-Agent", p)
			r, e := c.Do(req)
			if e != nil {
				t.Fatal(e)
			}
			var records []Record
			json.NewDecoder(r.Body).Decode(&records)
			r.Body.Close()
			if len(records) != 1 || pub.Mobile(records[0].Platform) != (p == "android") {
				t.Fatal(records)
			}
			f := records[0]
			if f.Key != "" || f.Storage.Bucket != "" {
				t.Fatal("private fields")
			}
			paths := []string{"/downloads/" + f.ID}
			if p == "desktop" {
				paths = append(paths, "/updates/"+f.Name)
			}
			for _, path := range paths {
				r, e = c.Get(url + path)
				if e != nil {
					t.Fatal(e)
				}
				b, _ := io.ReadAll(r.Body)
				r.Body.Close()
				if pub.Hash(b) != f.Hash {
					t.Fatal("download", r.StatusCode, len(b))
				}
			}
		}
		for _, rec := range a.catalog() {
			if rec.Platform == "windows-amd64" {
				r, e := c.Get(url + "/updates/windows-amd64.json")
				if e != nil {
					t.Fatal(e)
				}
				b, _ := io.ReadAll(r.Body)
				r.Body.Close()
				if string(b) != enc(rec.Signed) {
					t.Fatal("manifest")
				}
				post("withdraw", map[string]string{"ID": rec.ID, "Reason": "测试撤回"}, 200)
				for _, p := range []string{"/updates/windows-amd64.json", "/updates/" + rec.Name, "/downloads/" + rec.ID} {
					r, e := c.Get(url + p)
					if e != nil {
						t.Fatal(e)
					}
					r.Body.Close()
					if r.StatusCode != 404 {
						t.Fatal(p)
					}
				}
				if run() == nil {
					t.Fatal("withdrawn task replay")
				}
			}
		}
		post("revoke", map[string]string{"ID": pub.Hash([]byte(key))[:12]}, 200)
		if run() == nil {
			t.Fatal("revocation")
		}
	}
	post("backup", nil, 200)
	b := a.state().Backups[0]
	if b.Error != "" {
		t.Fatal(b)
	}
	a.set("test", "catalog", []Record{})
	post("restore", map[string]string{"ID": b.ID, "Confirm": "恢复"}, 200)
	post("state", nil, 401)
	if len(a.tokens()) > 0 || os.Getenv("QA_DIR") != "" && len(a.catalog()) != 2 {
		t.Fatal("restore")
	}
	t.Setenv("SITE_BACKUP_KEY", random())
	if b.load(filepath.Join(a.dir, "bad")) == nil {
		t.Fatal("wrong key")
	}
}
func TestSchedule(t *testing.T) {
	a, _ := fixture(t)
	p := Plan{On: true, Time: "02:00", Days: 30, Weekday: -1}
	a.set("", "plan", p, "storage", Storage{Bucket: "demo-12345678", Region: "ap-guangzhou", Prefix: "releases/", Mode: "env"})
	a.tick()
	a.tick()
	s := a.state()
	if len(s.Backups) != 1 || s.Backups[0].Error != "" {
		t.Fatal(s.Backups)
	}
	if p.due(time.Date(2026, 12, 20, 1, 1, 0, 0, cn)) != time.Date(2026, 12, 19, 2, 0, 0, 0, cn).Unix() {
		t.Fatal("time")
	}
	raw, _ := s.Storage.read(backups+s.Backups[0].ID, 1<<20)
	if len(raw) == 0 || bytes.Contains(raw, []byte("SQLite")) {
		t.Fatal("backup")
	}
}
func TestVisual(t *testing.T) {
	if os.Getenv("QA_BROWSER") == "" {
		t.Skip("interactive QA")
	}
	a, url := fixture(t)
	s := Storage{Bucket: "demo-12345678", Region: "ap-guangzhou", Prefix: "releases/", Mode: "env"}
	key := random()
	a.set("", "storage", s, "tokens", []Token{{ID: pub.Hash([]byte(key)), Name: "QA", Scope: "*", Expires: time.Now().Unix() + 3600, Publish: true}})
	dir := os.Getenv("QA_DIR")
	x, e := apkverifier.Verify(filepath.Join(dir, "BearList-2.2.0-android.apk"), nil)
	must(e)
	t.Setenv("SITE_APK_SHA256", pub.Hash(x.SignerCerts[0][0].Raw))
	t.Setenv("BEAR_RELEASE_TOKEN", key)
	t.Setenv("BEAR_RELEASE_URL", url+"/api/releases")
	cmd := exec.Command(os.Getenv("QA_CLI"), "release", "publish", "--manifest", filepath.Join(dir, "clients.json"), "--notes", os.Getenv("QA_NOTES"), "--target", "windows-amd64,android")
	if b, e := cmd.CombinedOutput(); e != nil {
		t.Fatal(string(b))
	}
	if file := os.Getenv("QA_LINUX"); file != "" {
		cmd = exec.Command(os.Getenv("QA_CLI"), "release", "publish", "--package", file, "--build", "20200", "--target", "linux-amd64", "--notes", os.Getenv("QA_NOTES"))
		if b, e := cmd.CombinedOutput(); e != nil {
			t.Fatal(string(b))
		}
	}
	t.Setenv("TEST_URL", url)
	t.Setenv("TEST_PASSWORD", a.password)
	cmd = exec.Command("node", os.Getenv("QA_BROWSER"))
	out, e := cmd.CombinedOutput()
	t.Log(string(out))
	if e != nil {
		t.Fatal(e)
	}
}

func TestDesktopDraft(t *testing.T) {
	dir := os.Getenv("QA_PC_DIR")
	if dir == "" {
		t.Skip("QA_PC_DIR required")
	}
	a, url := fixture(t)
	key := random()
	a.set("", "storage", Storage{Bucket: "demo-12345678", Region: "ap-guangzhou", Prefix: "releases/", Mode: "env"}, "tokens", []Token{{ID: pub.Hash([]byte(key)), Name: "QA", Scope: "*", Expires: time.Now().Unix() + 3600}})
	t.Setenv("BEAR_RELEASE_TOKEN", key)
	t.Setenv("BEAR_RELEASE_URL", url+"/api/releases")
	var id string
	for range 2 {
		cmd := exec.Command(os.Getenv("QA_CLI"), "release", "publish", "--manifest", filepath.Join(dir, "clients.json"), "--notes", filepath.Join(dir, "notes.yaml"), "--target", "windows-amd64,darwin-arm64,linux-amd64", "--draft")
		if id != "" {
			cmd.Args = append(cmd.Args, "--resume", id)
		}
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("CLI: %v %s", err, out)
		}
		jobs := a.state().Jobs
		if len(jobs) != 1 || jobs[0].State != "draft" || len(jobs[0].Files) != 3 || len(a.catalog()) != 0 {
			t.Fatal("expected one private desktop draft")
		}
		if id != "" && id != jobs[0].ID {
			t.Fatal("duplicate draft")
		}
		id = jobs[0].ID
		if files, err := os.ReadDir(filepath.Join(a.dir, "uploads")); err != nil || len(files) != 0 {
			t.Fatal("staged files not cleared", err)
		}
		status := exec.Command(os.Getenv("QA_CLI"), "release", "status", id)
		if out, err := status.CombinedOutput(); err != nil || !strings.HasPrefix(string(out), id+" draft ") {
			t.Fatalf("status: %v %s", err, out)
		}
	}
}
