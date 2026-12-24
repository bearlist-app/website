package main

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestAPKLanding(t *testing.T) {
	a, _, _, old := cdnFixture(t)
	current := old
	current.ID = random()
	current.Version = "2.2.9"
	current.Name = current.Filename()
	current.Key = "releases/android/" + current.ID + "/" + current.Name
	desktop := old
	desktop.ID, desktop.Platform = random(), "windows-amd64"
	a.set("", "catalog", []Record{desktop, current, old})
	routes := a.routes()
	get := func(path, ua string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest("GET", path, nil)
		req.Header.Set("User-Agent", ua)
		w := httptest.NewRecorder()
		routes.ServeHTTP(w, req)
		return w
	}
	const pinned = "/api/catalog?device=downloads&apk="
	const wx = "Android Mobile microMessenger/8.0"
	w := get(pinned+old.ID, wx)
	var rows []Record
	if err := json.Unmarshal(w.Body.Bytes(), &rows); err != nil || len(rows) != 1 || rows[0].ID != old.ID || rows[0].Key != "" || rows[0].Storage != (Storage{}) {
		t.Fatal("QR must resolve only the original published APK without storage details")
	}
	for _, id := range []string{"", "unknown", desktop.ID} {
		if strings.TrimSpace(get(pinned+id, wx).Body.String()) != "[]" {
			t.Fatalf("invalid id %q resolved to a package", id)
		}
	}
	link := "/downloads/" + old.ID
	w = get(link+"?platform=android", wx)
	if w.Code != 302 || w.Header().Get("Location") != "/download?apk="+old.ID || !strings.Contains(w.Header().Get("Cache-Control"), "no-store") {
		t.Fatal("WeChat must be redirected to the download page")
	}
	if !strings.Contains(get(link, "Android Mobile Chrome").Header().Get("Location"), "q-sign") {
		t.Fatal("browser did not receive a signed URL")
	}
	old.Reason = "withdrawn"
	a.set("", "catalog", []Record{current, old})
	if strings.TrimSpace(get(pinned+old.ID, wx).Body.String()) != "[]" || get(link, wx).Code != 404 {
		t.Fatal("withdrawn code must not serve a different version")
	}
}

func TestAPKBrowser(t *testing.T) {
	script := os.Getenv("QA_APK_BROWSER")
	if script == "" {
		t.Skip("set QA_APK_BROWSER for browser QA")
	}
	a, base, storage, row := cdnFixture(t)
	row.Size = 11 << 20
	row.Changes = []string{"优化手机设置页，显示当前安装版本。", "在不同设备间同步 AI 模型配置。"}
	a.set("", "catalog", []Record{row})
	if err := storage.put(row.Key, strings.NewReader("test-apk")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TEST_URL", base)
	t.Setenv("TEST_APK", row.ID)
	if out, err := exec.Command("node", script).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	} else {
		t.Log(string(out))
	}
}
