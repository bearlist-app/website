package pub

import (
	"bearlist/website/internal/release"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"net/url"
	"regexp"
	"strings"
)

const Key = "8b90QcvK0YFN0MySk86/B01bbq5u13vNlVq2ev9qeg0="

var Target = regexp.MustCompile("^(windows-amd64(-msix)?|darwin-(amd64|arm64)|linux-(amd64|arm64)|android|ios)$")

type Notes struct {
	Version              string
	Title                string
	Changes, Features    []string
	Compatibility, Store string
}
type Item struct {
	Notes
	Platform   string
	Build      int
	Name, Hash string
	Size       int64
	Signed     *release.Manifest
}
type Upload struct {
	ID, URL string
	Item    Item
}

const ChunkSize = 512 << 10
const SmallChunk = 32 << 10
const UploadMode = "website-v1"

type Chunk struct {
	ID, File string
	Offset   int64
	Data     []byte
}

type Job struct {
	UploadMode       string
	SmallChunks      bool
	ID, State, Error string
	Files            []Upload
	Links            []string
}

func Hash(b []byte) string { return fmt.Sprintf("%x", sha256.Sum256(b)) }
func Mobile(p string) bool { return p == "android" || p == "ios" }
func (i Item) Filename() string {
	if i.Platform == "android" {
		return "BearList-" + i.Version + "-android.apk"
	}
	if i.Platform == "ios" {
		return ""
	}
	return (release.Manifest{Version: i.Version, Platform: i.Platform}).Filename()
}
func (i Item) Validate() error {
	if !Target.MatchString(i.Platform) || (release.Manifest{Version: i.Version, Platform: "windows-amd64"}).Filename() == "" || i.Build <= 0 || i.Title == "" || len(i.Changes) == 0 || len(i.Features) == 0 {
		return fmt.Errorf("平台、版本、构建号、标题、更新内容和完整功能清单必填")
	}
	if strings.TrimSpace(i.Title) == "" {
		return fmt.Errorf("请填写版本标题")
	}
	for _, lines := range [][]string{i.Changes, i.Features} {
		for _, line := range lines {
			if strings.TrimSpace(line) == "" {
				return fmt.Errorf("更新内容和完整功能清单不能有空白条目")
			}
		}
	}
	if i.Platform == "ios" {
		u, e := url.Parse(i.Store)
		if e != nil || u.Scheme != "https" || u.Host != "apps.apple.com" || u.User != nil || !strings.Contains(u.Path, "/id") || i.Name != "" || i.Hash != "" || i.Size != 0 || i.Signed != nil {
			return fmt.Errorf("请提供有效的 App Store 链接")
		}
		return nil
	}
	if i.Store != "" || i.Name != i.Filename() || i.Size <= 0 || i.Size > release.MaxSize || !regexp.MustCompile("^[a-f0-9]{64}$").MatchString(i.Hash) {
		return fmt.Errorf("安装包名称、大小或摘要错误")
	}
	if i.Platform == "android" {
		if i.Signed != nil {
			return fmt.Errorf("APK 不使用桌面清单")
		}
		return nil
	}
	pk, _ := base64.StdEncoding.DecodeString(Key)
	if i.Signed == nil || !i.Signed.Verify(pk, i.Platform) || i.Signed.Version != i.Version || i.Signed.SHA256 != i.Hash {
		return fmt.Errorf("桌面签名清单缺失或校验失败，请在构建阶段设置 BEAR_UPDATE_KEY")
	}
	return nil
}
