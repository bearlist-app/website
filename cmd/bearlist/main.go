package main

import (
	"bearlist/website/internal/release"
	"bearlist/website/internal/pub"
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"gopkg.in/yaml.v3"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

var client = http.Client{Timeout: 12 * time.Minute, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func check(e error) {
	if e != nil {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(1)
	}
}
func read(p string) []byte { b, e := os.ReadFile(p); check(e); return b }
func require(ok bool, s string) {
	if !ok {
		check(errors.New(s))
	}
}
func safe(s string) bool {
	u, e := url.Parse(s)
	return e == nil && u.Host != "" && u.User == nil && (u.Scheme == "https" || u.Scheme == "http" && (u.Hostname() == "127.0.0.1" || u.Hostname() == "localhost"))
}
func call(path string, in any) pub.Job {
	base := strings.TrimRight(os.Getenv("BEAR_RELEASE_URL"), "/")
	token := os.Getenv("BEAR_RELEASE_TOKEN")
	require(safe(base) && token != "", "请设置 HTTPS 的 BEAR_RELEASE_URL 和 BEAR_RELEASE_TOKEN")
	b, e := json.Marshal(in)
	check(e)
	req, e := http.NewRequest("POST", base+path, bytes.NewReader(b))
	check(e)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	r, e := client.Do(req)
	check(e)
	defer r.Body.Close()
	raw, e := io.ReadAll(io.LimitReader(r.Body, 2<<20))
	check(e)
	require(r.StatusCode == 200, fmt.Sprintf("官网返回 %d %s", r.StatusCode, raw))
	var job pub.Job
	check(json.Unmarshal(raw, &job))
	return job
}
func upload(f pub.Upload, dir string) {
	if f.URL == "" {
		return
	}
	require(safe(f.URL) && f.Item.Name == f.Item.Filename() && pub.Target.MatchString(f.Item.Platform) && filepath.Base(f.Item.Name) == f.Item.Name, "上传地址或文件名不正确")
	file, e := os.Open(filepath.Join(dir, f.Item.Name))
	check(e)
	defer file.Close()
	req, e := http.NewRequest("PUT", f.URL, file)
	require(e == nil, "无效上传链接")
	req.ContentLength = f.Item.Size
	r, e := client.Do(req)
	require(e == nil, "上传失败，请重试")
	defer r.Body.Close()
	require(r.StatusCode/100 == 2, fmt.Sprintf("上传失败 HTTP %d", r.StatusCode))
}
func main() {
	if len(os.Args) < 3 || os.Args[1] != "release" {
		fmt.Println("bearlist release publish --manifest clients.json --notes notes.yaml --target windows-amd64 [--dry-run] 或 bearlist release status <任务号>")
		return
	}
	if os.Args[2] == "status" && len(os.Args) == 4 {
		j := call("/status", map[string]string{"ID": os.Args[3]})
		fmt.Println(j.ID, j.State, j.Error, j.Links)
		return
	}
	require(os.Args[2] == "publish", "未知命令")
	fs := flag.NewFlagSet("publish", flag.ExitOnError)
	manifest := fs.String("manifest", "", "本次构建的 clients.json")
	legacy := fs.String("package", "", "旧版桌面安装包，旁边需有平台签名清单")
	build := fs.Int("build", 0, "旧版构建号")
	notes := fs.String("notes", "", "版本说明 YAML")
	target := fs.String("target", "", "平台，多个以逗号分隔")
	dry := fs.Bool("dry-run", false, "只执行本地检查")
	draft := fs.Bool("draft", false, "仅上传草稿")
	check(fs.Parse(os.Args[3:]))
	var m struct {
		Version     string
		BuildNumber int
		Files       []struct{ Name, SHA256 string }
	}
	require(fs.NArg() == 0, "多余参数")
	var dir string
	if *legacy != "" {
		require(*manifest == "" && !pub.Mobile(*target) && pub.Target.MatchString(*target) && *build > 0, "旧包需要单一桌面平台及 --build")
		dir = filepath.Dir(*legacy)
		var sig release.Manifest
		check(json.Unmarshal(read(filepath.Join(dir, *target+".json")), &sig))
		require(sig.Filename() == filepath.Base(*legacy), "安装包与签名清单不匹配")
		m.Version = sig.Version
		m.BuildNumber = *build
		m.Files = append(m.Files, struct{ Name, SHA256 string }{sig.Filename(), sig.SHA256})
	} else {
		check(json.Unmarshal(read(*manifest), &m))
		dir = filepath.Dir(*manifest)
	}
	var n map[string]pub.Notes
	check(yaml.Unmarshal(read(*notes), &n))

	var items []pub.Item
	for _, p := range strings.Split(*target, ",") {
		require(pub.Target.MatchString(p), "平台无效")
		i := pub.Item{Notes: n[p], Build: m.BuildNumber, Platform: p}
		require(i.Version == m.Version, "说明版本与构建版本不一致")
		if p != "ios" {
			i.Name = i.Filename()
			require(i.Name != "" && filepath.Base(i.Name) == i.Name, "版本号错误")
			path := filepath.Join(dir, i.Name)
			sum, e := release.Hash(path)
			check(e)
			for _, f := range m.Files {
				if f.Name == i.Name {
					i.Hash = f.SHA256
				}
			}
			require(sum == i.Hash, "构建清单缺少此包或摘要不匹配")
			st, e := os.Stat(path)
			check(e)
			i.Size = st.Size()
			if p != "android" {
				check(json.Unmarshal(read(filepath.Join(dir, p+".json")), &i.Signed))
			}
		}
		check(i.Validate())
		items = append(items, i)
		fmt.Println(p, i.Version, i.Name, i.Hash)
	}
	if *dry {
		return
	}
	j := call("/prepare", items)
	fmt.Println("任务", j.ID)
	if j.State == "uploading" {
		for _, f := range j.Files {
			matched := false
			for _, i := range items {
				if f.Item.Name == i.Name && i.Hash == f.Item.Hash {
					matched = true
				}
			}
			require(matched, "官网返回文件不匹配")
			upload(f, dir)
		}
		j = call("/commit", map[string]any{"ID": j.ID, "Draft": *draft})
	}
	fmt.Println(j.State, strings.Join(j.Links, "\n"))
	require(j.State == "published" || *draft && j.State == "draft", "发布未完成 "+j.Error)
}
