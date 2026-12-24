package main

import (
	"bearlist/website/internal/pub"
	"bearlist/website/internal/release"
	"encoding/xml"
	"errors"
	"fmt"
	"github.com/avast/apkparser"
	"github.com/avast/apkverifier"
	"io"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

type Record struct {
	pub.Item
	UnsignedMSIX bool `json:",omitempty"`
	ID, Reason   string
	At           int64
	Storage      Storage
	Key          string
}
type Task struct {
	pub.Job
	Owner           string
	Storage         Storage
	Created         int64
	RejectedAt      int64
	RejectionReason string
}

func (a *App) catalog() (rs []Record) { a.get("catalog", &rs); return }
func (a *App) auth(r *http.Request) (Token, bool) {
	key, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if ok {
		for _, t := range a.tokens() {
			if pub.Hash([]byte(key)) == t.ID && t.Expires > time.Now().Unix() {
				return t, true
			}
		}
	}
	return Token{}, false
}
func (a *App) release(w http.ResponseWriter, r *http.Request) (any, error) {
	t, ok := a.auth(r)
	if !ok {
		return nil, errors.New("发布令牌无效或已过期")
	}
	a.write.Lock()
	defer a.write.Unlock()
	if _, ok = a.auth(r); !ok {
		return nil, bad
	}
	return a.releaseAction(r, r.PathValue("action"), t)
}

// Both callers authenticate before dispatch and hold the write lock.
func (a *App) releaseAction(r *http.Request, action string, t Token) (any, error) {
	s := a.storage()
	if s.Bucket == "" {
		return nil, storageErr
	}
	var task Task
	switch action {
	case "upload":
		return a.receiveChunk(r, t)
	case "prepare":
		var list []pub.Item
		if decode(r, &list) != nil || len(list) == 0 || len(list) > 8 {
			return nil, bad
		}
		seen := map[string]bool{}
		for _, i := range list {
			if i.Version != list[0].Version {
				return nil, errors.New("同一批次的所有平台必须使用相同版本号")
			}
			if e := i.Validate(); e != nil {
				return nil, e
			}
			if t.Scope != "*" && t.Scope != i.Platform || seen[i.Platform] {
				return nil, errors.New("平台重复或未授权")
			}
			if t.ID == adminUploadOwner {
				for _, old := range a.catalog() {
					if old.Platform == i.Platform && old.Version == i.Version {
						return nil, errors.New("该平台版本已发布，请递增版本号")
					}
				}
			}
			seen[i.Platform] = true
		}
		id := pub.Hash([]byte(t.ID + enc(list)))
		a.get("task:"+id, &task)
		if task.State == "rejected" {
			return nil, errors.New("这批草稿已被拒绝，请修改安装包或更新说明后重新提交")
		}
		if task.State == "published" || task.State == "draft" {
			for _, r := range a.catalog() {
				for _, f := range task.Files {
					if r.Platform == f.Item.Platform && r.Version == f.Item.Version && r.Reason != "" {
						return nil, errors.New("版本已撤回，请递增版本号")
					}
				}
			}
			return task.Job, nil
		}
		a.clearStaged(task.Files)
		task = Task{Owner: t.ID, Storage: s, Created: time.Now().Unix(), Job: pub.Job{ID: id, State: "uploading", UploadMode: pub.UploadMode, SmallChunks: true}}
		for _, i := range list {
			if i.Version != list[0].Version {
				return nil, errors.New("同一批次的所有平台必须使用相同版本号")
			}
			task.Files = append(task.Files, pub.Upload{ID: random(), Item: i})
		}
		a.set("准备上传 "+t.Name, "task:"+id, task)
		return task.Job, nil
	case "status", "commit":
		var q struct {
			ID    string
			Draft bool
		}
		if decode(r, &q) != nil || !a.get("task:"+q.ID, &task) || task.Owner != t.ID {
			return nil, bad
		}
		if action == "status" || task.State != "uploading" {
			return task.Job, nil
		}
		if !q.Draft && !t.Publish {
			return nil, errors.New("令牌只能提交草稿，请用 --draft")
		}
		task.Storage = a.access(task.Storage)
		if task.Storage != s || time.Now().Unix()-task.Created > 3600 {
			return nil, errors.New("存储已变更或任务过期，请重新提交")
		}
		if e := a.finish(&task, q.Draft, t.Name); e != nil {
			task.State = "failed"
			task.Error = e.Error()
			a.set("发布失败 "+t.Name, "task:"+q.ID, task)
			return nil, e
		}
		return task.Job, nil
	}
	return nil, bad
}

type manifestFields map[string]string

func (m manifestFields) Flush() error { return nil }
func (m manifestFields) EncodeToken(t xml.Token) error {
	if el, ok := t.(xml.StartElement); ok && el.Name.Local == "manifest" {
		for _, at := range el.Attr {
			m[at.Name.Local] = at.Value
		}
	}
	return nil
}
func verifyAPK(path string, i pub.Item) error {
	x, e := apkverifier.Verify(path, nil)
	if e != nil || len(x.SignerCerts) != 1 || len(x.SignerCerts[0]) == 0 {
		return errors.New("APK 签名校验失败")
	}
	fp := pub.Hash(x.SignerCerts[0][0].Raw)
	if !strings.EqualFold(fp, os.Getenv("SITE_APK_SHA256")) {
		return errors.New("请核对 SITE_APK_SHA256 发行证书指纹")
	}
	m := manifestFields{}
	ze, _, me := apkparser.ParseApk(path, m)
	if ze != nil || me != nil || m["package"] != "ltd.enas.bearlist" || m["versionName"] != i.Version || m["versionCode"] != strconv.Itoa(i.Build) {
		return errors.New("APK 标识、版本或构建号不匹配")
	}
	return nil
}
func (a *App) storeFile(s Storage, f pub.Upload) (string, error) {
	i := f.Item
	if i.Platform == "ios" {
		return "", nil
	}
	tmp, e := os.Open(a.stageFile(f.ID))
	if e != nil {
		return "", errors.New("安装包尚未上传到官网")
	}
	defer tmp.Close()
	st, e := tmp.Stat()
	if e != nil || st.Size() != i.Size {
		return "", errors.New("上传不完整")
	}
	h, e := release.Hash(tmp.Name())
	if e != nil || h != i.Hash {
		return "", errors.New("安装包 SHA-256 不匹配")
	}
	if i.Platform == release.WindowsMSIX {
		if i.Signed == nil {
			return "", errors.New("MSIX 缺少官网发布清单")
		}
		if err := release.CheckMSIX(tmp, i.Size, i.Version, i.Signed.UnsignedMSIX); err != nil {
			return "", err
		}
	}
	if i.Platform == "android" {
		if e = verifyAPK(tmp.Name(), i); e != nil {
			return "", e
		}
	}
	key := s.Prefix + i.Platform + "/" + f.ID + "/" + i.Name
	if _, e = tmp.Seek(0, 0); e != nil {
		return "", bad
	}
	if e = s.put(key, tmp); e != nil {
		return "", e
	}
	if !s.matches(key, i.Hash, i.Size) {
		s.del(key)
		return "", errors.New("正式文件回读校验失败")
	}
	return key, nil
}
func (a *App) finish(t *Task, draft bool, actor string) error {
	// Failed batches never become visible. Delete only objects created by this attempt.
	defer a.clearStaged(t.Files)
	var created []string
	committed := false
	defer func() {
		if !committed {
			for _, key := range created {
				t.Storage.del(key)
			}
		}
	}()
	for _, f := range t.Files {
		key, e := a.storeFile(t.Storage, f)
		if e != nil {
			return e
		}
		if key != "" {
			created = append(created, key)
		}
	}
	if draft {
		t.State = "draft"
		a.set("上传草稿 "+actor, "task:"+t.ID, t)
		committed = true
		return nil
	}
	e := a.publish(t, actor)
	committed = e == nil
	return e
}
func (a *App) publish(t *Task, actor string) error {
	rs := a.catalog()
	for _, f := range t.Files {
		i := f.Item
		id := f.ID
		found := false
		for _, old := range rs {
			if old.Platform == i.Platform && old.Version == i.Version {
				if old.Reason != "" || enc(old.Item) != enc(i) {
					return errors.New("同平台同版本已存在，不能覆盖，请递增版本号")
				}
				id = old.ID
				found = true
				break
			}
		}
		if !found {
			key := ""
			if i.Platform != "ios" {
				key = t.Storage.Prefix + i.Platform + "/" + id + "/" + i.Name
			}
			rs = append(rs, Record{Item: i, ID: id, At: time.Now().Unix(), Key: key, Storage: t.Storage})
		}
		t.Links = append(t.Links, a.base+"/history?id="+id)
		if i.Platform != "ios" {
			t.Links = append(t.Links, a.base+"/downloads/"+id)
		}
	}
	sort.SliceStable(rs, func(i, j int) bool { return (release.Manifest{Version: rs[i].Version}).NewerThan(rs[j].Version) })
	t.State = "published"
	a.set("发布 "+actor+" "+t.Files[0].Item.Version, "catalog", rs, "task:"+t.ID, t)
	return nil
}
func (a *App) moderate(act string, r *http.Request) (any, error) {
	var p struct {
		ID, Reason string
		Notes      pub.Notes
	}
	if decode(r, &p) != nil {
		return nil, bad
	}
	if act == "publish" || act == "reject" {
		var t Task
		if !a.get("task:"+p.ID, &t) || t.State != "draft" || len(t.Files) == 0 {
			return nil, errors.New("草稿不存在或已处理，请刷新后查看")
		}
		if act == "reject" {
			reason := strings.TrimSpace(p.Reason)
			if reason == "" || utf8.RuneCountInString(reason) > 500 {
				return nil, errors.New("拒绝原因需填写 1 到 500 个字符")
			}
			// Keep the reason out of pub.Job, which is also returned to CLI callers.
			t.State, t.RejectionReason, t.RejectedAt = "rejected", reason, time.Now().Unix()
			a.set("管理员拒绝草稿 v"+t.Files[0].Item.Version+" · "+t.ID, "task:"+t.ID, t)
			return true, nil
		}
		for _, f := range t.Files {
			if f.Item.Version != t.Files[0].Item.Version {
				return nil, errors.New("不同版本不能一起发布")
			}
			if f.Item.Platform != "ios" {
				key := t.Storage.Prefix + f.Item.Platform + "/" + f.ID + "/" + f.Item.Name
				if !a.access(t.Storage).matches(key, f.Item.Hash, f.Item.Size) {
					return nil, errors.New("草稿中的安装包缺失或已损坏")
				}
			}
		}
		return true, a.publish(&t, "管理员")
	}
	rs := a.catalog()
	for j, rec := range rs {
		if rec.ID != p.ID {
			continue
		}
		if act == "withdraw" && strings.TrimSpace(p.Reason) != "" {
			rs[j].Reason = p.Reason
		} else if act == "edit" && rec.Version == p.Notes.Version && rec.Store == p.Notes.Store {
			rs[j].Notes = p.Notes
			if e := rs[j].Validate(); e != nil {
				return nil, e
			}
		} else {
			return nil, bad
		}
		a.set(act+" "+rec.Platform+" "+rec.Version, "catalog", rs)
		return true, nil
	}
	return nil, bad
}
func device(r *http.Request) string {
	ua := strings.ToLower(r.UserAgent())
	if strings.Contains(ua, "harmonyos") || strings.Contains(ua, "openharmony") {
		return "mobile"
	}
	if strings.Contains(ua, "android") {
		return "android"
	}
	if strings.Contains(ua, "iphone") || strings.Contains(ua, "ipad") || strings.Contains(ua, "ipod") || strings.Contains(ua, "macintosh") && strings.Contains(ua, "mobile") {
		return "ios"
	}
	if r.Header.Get("Sec-CH-UA-Mobile") == "?1" || strings.Contains(ua, "mobile") {
		return "mobile"
	}
	return "desktop"
}
func (a *App) public(w http.ResponseWriter, r *http.Request) (any, error) {
	d := device(r)
	query := r.URL.Query()
	q := query.Get("device")
	if d == "desktop" && (pub.Mobile(q) || q == "mobile") {
		d = q
	}
	out := []Record{}
	// Desktop may also show phone downloads. Mobile clients never need desktop installers.
	latest := q == "downloads"
	// A scanned code identifies a published APK, even after a newer release.
	pinned := latest && query.Has("apk")
	seen := map[string]bool{}
	for _, v := range a.catalog() {
		if latest {
			if d != "desktop" && !pub.Mobile(v.Platform) {
				continue
			}
			if pinned && (v.Platform != "android" || v.ID != query.Get("apk")) {
				continue
			}
			if v.Reason != "" || seen[v.Platform] || v.Platform == "ios" || v.Key == "" {
				continue
			}
			seen[v.Platform] = true
		}
		if latest || (d == "desktop" && !pub.Mobile(v.Platform)) || d == v.Platform || d == "mobile" && pub.Mobile(v.Platform) {
			v.Key = ""
			v.Storage = Storage{}
			v.UnsignedMSIX = v.Platform == release.WindowsMSIX && v.Signed != nil && v.Signed.UnsignedMSIX
			v.Signed = nil
			out = append(out, v)
		}
	}
	return out, nil
}
func (a *App) download(w http.ResponseWriter, r *http.Request) {
	d := device(r)
	for _, v := range a.catalog() {
		if v.ID == r.PathValue("id") && v.Reason == "" && v.Key != "" {
			w.Header().Set("Cache-Control", "private, no-store")
			// Also handle old direct links shared in WeChat.
			if v.Platform == "android" && strings.Contains(strings.ToLower(r.UserAgent()), "micromessenger") {
				http.Redirect(w, r, "/download?apk="+url.QueryEscape(v.ID), http.StatusFound)
				return
			}
			if d != "desktop" && d != v.Platform && r.URL.Query().Get("platform") != v.Platform {
				http.Redirect(w, r, "/history", 302)
				return
			}
			if link := a.storageSettings().cdnURL(v); link != "" {
				http.Redirect(w, r, link, http.StatusFound)
				return
			}
			u, e := a.access(v.Storage).sign("GET", v.Key)
			if e != nil {
				http.Error(w, "存储不可用", 503)
				return
			}
			http.Redirect(w, r, u, 302)
			return
		}
	}
	http.NotFound(w, r)
}
func (a *App) update(w http.ResponseWriter, r *http.Request) {
	n := r.PathValue("name")
	for _, v := range a.catalog() {
		// MSIX is for direct installation only. Keep all legacy update routes MSI-only on Windows.
		if v.Signed == nil || v.Reason != "" || v.Platform == release.WindowsMSIX {
			continue
		}
		if n == v.Platform+".json" {
			w.Header().Set("Content-Type", "application/json")
			// Keep the signed JSON and direct installer route unchanged for older clients.
			if link := a.storageSettings().cdnURL(v); link != "" {
				w.Header().Set("X-BearList-Update-URL", link)
			}
			fmt.Fprint(w, enc(v.Signed))
			return
		}
		if n == v.Name {
			body, e := a.access(v.Storage).get(v.Key)
			if e != nil {
				http.Error(w, "文件不可用", 503)
				return
			}
			defer body.Close()
			w.Header().Set("Content-Length", strconv.FormatInt(v.Size, 10))
			w.Header().Set("Content-Type", "application/octet-stream")
			io.Copy(w, body)
			return
		}
	}
	http.NotFound(w, r)
}
