package pub

import (
	"strings"
	"testing"
)

func TestReleaseValidation(t *testing.T) {
	i := Item{Platform: "ios", Build: 3, Notes: Notes{Title: "更新", Version: "1.0.0", Features: []string{"清单"}, Changes: []string{"添加任务"}, Store: "https://apps.apple.com/app/id123456789"}}
	if i.Validate() != nil || i.Filename() != "" || !Mobile(i.Platform) {
		t.Fatal(i)
	}
	for _, s := range []string{"http://apps.apple.com/app/id123", "https://apps.apple.com.example.org/id123", "https://example.org"} {
		i.Store = s
		if i.Validate() == nil {
			t.Fatal(s)
		}
	}
	i.Store = ""
	i.Platform = "android"
	i.Name = i.Filename()
	i.Hash = Hash([]byte("a"))
	i.Size = 1
	if i.Validate() != nil || !strings.HasSuffix(i.Name, "-android.apk") {
		t.Fatal(i)
	}
	for _, k := range []string{"", "../a", "windows-amd64", "android-arm64"} {
		i.Platform = k
		if i.Validate() == nil {
			t.Fatal(k)
		}
	}
}
