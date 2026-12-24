// Command msix-manifest creates the detached release metadata for a website MSIX.
// Run only on a trusted Windows release machine with the Windows SDK installed.
package main

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"flag"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"

	"bearlist/website/internal/pub"
	"bearlist/website/internal/release"
)

func check(err error) {
	if err != nil {
		log.Fatal(err)
	}
}
func main() {
	dir := flag.String("dir", ".", "安装包目录")
	version := flag.String("version", "", "官网版本号")
	key := flag.String("key", "", "现有更新签名种子文件路径")
	unsigned := flag.Bool("unsigned", false, "独立的 Windows 11 未签名 MSIX，仍需官网发布清单签名")
	flag.Parse()
	m := release.Manifest{Platform: release.WindowsMSIX, Version: *version, UnsignedMSIX: *unsigned}
	if runtime.GOOS != "windows" || m.Filename() == "" || *key == "" {
		log.Fatal("请在 Windows 上提供版本号、目录和更新签名种子文件路径")
	}
	file, err := filepath.Abs(filepath.Join(*dir, m.Filename()))
	check(err)
	m.SHA256, err = release.Hash(file)
	check(err)
	f, err := os.Open(file)
	check(err)
	st, err := f.Stat()
	check(err)
	check(release.CheckMSIX(f, st.Size(), *version, *unsigned))
	check(f.Close())
	if !*unsigned {
		verify := exec.Command("signtool.exe", "verify", "/pa", "/all", file)
		verify.Stdout, verify.Stderr = os.Stdout, os.Stderr
		check(verify.Run())
	}
	hash, err := release.Hash(file)
	check(err)
	if hash != m.SHA256 {
		log.Fatal("签名验证期间文件已更改")
	}
	seed, err := os.ReadFile(*key)
	check(err)
	if len(seed) != ed25519.SeedSize {
		log.Fatal("更新签名种子格式错误")
	}
	check(m.Sign(ed25519.NewKeyFromSeed(seed)))
	pk, err := base64.StdEncoding.DecodeString(pub.Key)
	check(err)
	if !m.Verify(pk, m.Platform) {
		log.Fatal("与官网发布公钥不匹配")
	}
	raw, err := json.MarshalIndent(m, "", "  ")
	check(err)
	check(os.WriteFile(filepath.Join(*dir, m.Platform+".json"), raw, 0644))
}
