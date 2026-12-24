package main

import (
	"os"
	"os/exec"
	"strings"
	"testing"

	"bearlist/website/internal/pub"
)

func TestWindowsDownloadBrowser(t *testing.T) {
	script := os.Getenv("QA_WINDOWS_BROWSER")
	if script == "" {
		t.Skip("set QA_WINDOWS_BROWSER for browser QA")
	}
	a, base, storage, row := cdnFixture(t)
	var rows []Record
	for _, platform := range []string{"windows-amd64", "windows-amd64-msix", "darwin-arm64", "linux-amd64", "android"} {
		r := row
		r.Version, r.Build = "2.2.13", 20213
		r.ID, r.Platform = random(), platform
		r.Name = r.Filename()
		r.Key = storage.Prefix + platform + "/" + r.ID + "/" + r.Name
		body := "\x00sample-" + platform // Binary content, like a real installer.
		r.Size, r.Hash = int64(len(body)), pub.Hash([]byte(body))
		if err := storage.put(r.Key, strings.NewReader(body)); err != nil {
			t.Fatal(err)
		}
		rows = append(rows, r)
	}
	a.set("", "catalog", rows)
	t.Setenv("TEST_URL", base)
	t.Setenv("TEST_MSI", rows[0].ID)
	t.Setenv("TEST_MSIX", rows[1].ID)
	if out, err := exec.Command("node", script).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	} else {
		t.Log(string(out))
	}
}
