package main

import (
	"bearlist/website/internal/pub"
	"bearlist/website/internal/release"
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
"reflect"
"regexp"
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
	var r *http.Response
	for attempt:=0; ;attempt++ {
	req, e := http.NewRequest("POST", base+path, bytes.NewReader(b))
	check(e)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	r, e = client.Do(req)
	if (path!="/status"&&path!="/commit") || attempt>=3 || (e==nil && r.StatusCode<500) {check(e);break}
	if r!=nil {r.Body.Close()}
	fmt.Fprintln(os.Stderr,"官网请求中断，重试",path,attempt+1)
	time.Sleep(time.Duration(attempt+1)*time.Second)
	}
	defer r.Body.Close()
	raw, e := io.ReadAll(io.LimitReader(r.Body, 2<<20))
	check(e)
	require(r.StatusCode == 200, fmt.Sprintf("官网返回 %d %s", r.StatusCode, raw))
	var job pub.Job
	check(json.Unmarshal(raw, &job))
	return job
}
func matchesBatch(j pub.Job,items []pub.Item)bool{
 if len(items)==0||len(j.Files)!=len(items){return false}
 for k,f:=range j.Files { if !reflect.DeepEqual(f.Item,items[k]) {return false} }
 return true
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
	resume:=fs.String("resume","","官网已接收全部文件的草稿任务号")
	check(fs.Parse(os.Args[3:]))
    if *resume!="" { require(*draft && regexp.MustCompile("^[a-f0-9]{64}$").MatchString(*resume),"仅可续交已上传的草稿任务") }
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
	var j pub.Job
    if *resume!="" {
       j=call("/status",map[string]string{"ID":*resume})
       require(j.ID==*resume && (j.State=="draft"||j.State=="uploading"),"任务不能续交")
    }else{
       j=call("/prepare",items)
    }
    fmt.Println("任务",j.ID)
    require(matchesBatch(j,items),"官网任务与本地安装包或说明不一致")
    if j.State=="uploading"{
        require(j.UploadMode==pub.UploadMode,"请先升级官网以支持官网接收安装包")
        if *resume==""{check(uploadBatch(j,dir))}else{fmt.Println("已核对原任务与全部平台，续交草稿")}
		j = call("/commit", map[string]any{"ID": j.ID, "Draft": *draft})
	}
	fmt.Println(j.State, strings.Join(j.Links, "\n"))
	require(j.State == "published" || *draft && j.State == "draft", "发布未完成 "+j.Error)
}
