package main

import (
	"bearlist/website/internal/pub"
	"bytes"
	"compress/gzip"

	"crypto/aes"
	"crypto/cipher"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"time"
)

type Plan struct {
	On             bool
	Time           string
	Days, Weekday  int
	Bucket, Region string
}
type Snapshot struct {
	ID, Hash, Error string
	Size            int
	Auto            bool
	At              int64
	Storage         Storage
}

var cn = time.FixedZone("CST", 8*3600)
var keyErr = errors.New("请先在服务端配置独立的 SITE_BACKUP_KEY（至少 32 字符）")
var verifyErr = errors.New("快照校验失败，请检查密钥、文件和数据库版本")

const maxSnapshot = 512 << 20

func (a *App) plan() Plan {
	p := Plan{Time: "02:00", Days: 30, Weekday: -1}
	a.get("plan", &p)
	return p
}
func (a *App) backupStorage(p Plan) Storage {
	s := a.storage()
	if s.Bucket != "" && p.Bucket != "" {
		s.Bucket = p.Bucket
		s.Region = p.Region
	}
	return s
}
func (a *App) savePlan(r *http.Request) error {
	var p Plan
	if decode(r, &p) != nil || !regexp.MustCompile("^([01][0-9]|2[0-3]):[0-5][0-9]$").MatchString(p.Time) || p.Days < 1 || p.Days > 3650 || p.Weekday < -1 || p.Weekday > 6 {
		return bad
	}
	if (p.Bucket == "") != (p.Region == "") {
		return bad
	}
	if p.On || p.Bucket != "" && p.Bucket != a.plan().Bucket {
		if len(os.Getenv("SITE_BACKUP_KEY")) < 32 {
			return keyErr
		}
		if e := a.backupStorage(p).test(backups); e != nil {
			return e
		}
	}
	a.set("调整自动备份", "plan", p, "scheduled", time.Now().Unix())
	return nil
}
func (p Plan) due(now time.Time) int64 {
	n := now.In(cn)
	t, _ := time.ParseInLocation("2006-01-02 15:04", n.Format("2006-01-02")+" "+p.Time, cn)
	if t.After(n) {
		t = t.AddDate(0, 0, -1)
	}
	if p.Weekday >= 0 {
		t = t.AddDate(0, 0, -(int(t.Weekday())-p.Weekday+7)%7)
	}
	return t.Unix()
}
func (a *App) scheduler() {
	for {
		time.Sleep(30 * time.Second)
		a.tick()
		a.expireUploads()
	}
}
func (a *App) tick() {
	defer func() {
		if recover() != nil {
			log.Print("备份任务异常")
		}
	}()
	p := a.plan()
	if !p.On {
		return
	}
	var last int64
	a.get("scheduled", &last)
	now := time.Now()
	due := p.due(now)
	if last >= due {
		return
	}
	var hist []Snapshot
	a.get("backups", &hist)
	var failed []int64
	for _, b := range hist {
		if b.Auto && b.At >= due {
			if b.Error == "" {
				return
			}
			failed = append(failed, b.At)
		}
	}
	delays := []int64{0, 300, 900, 3600}
	if len(failed) >= 4 || len(failed) > 0 && now.Unix()-failed[0] < delays[len(failed)] {
		return
	}
	if e := a.runBackup(true); e != nil {
		log.Print("自动备份失败，详见管理后台")
	}
}
func crypt() (cipher.AEAD, error) {
	key := os.Getenv("SITE_BACKUP_KEY")
	if len(key) < 32 {
		return nil, keyErr
	}
	sum := sha256.Sum256([]byte(key))
	block, e := aes.NewCipher(sum[:])
	if e != nil {
		return nil, e
	}
	return cipher.NewGCMWithRandomNonce(block)
}
func inspect(path string) error {
	db, e := sql.Open("sqlite", path)
	if e != nil {
		return verifyErr
	}
	defer db.Close()
	var msg string
	var version, count int
	if db.QueryRow("pragma integrity_check").Scan(&msg) != nil || msg != "ok" || db.QueryRow("pragma user_version").Scan(&version) != nil || version != 1 || db.QueryRow("select count(*) from kv").Scan(&count) != nil {
		return verifyErr
	}
	return nil
}
func unpack(data []byte, path string) error {
	c, e := crypt()
	if e != nil {
		return e
	}
	b, e := c.Open(nil, nil, data, []byte("bear-site-1"))
	if e != nil {
		return verifyErr
	}
	gz, e := gzip.NewReader(bytes.NewReader(b))
	if e != nil {
		return verifyErr
	}
	defer gz.Close()
	f, e := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return verifyErr
	}
	n, e := io.Copy(f, io.LimitReader(gz, maxSnapshot+1))
	closeErr := f.Close()
	if e != nil || closeErr != nil || n > maxSnapshot {
		return verifyErr
	}
	return inspect(path)
}
func (a *App) snapshot(b *Snapshot) error {
	c, e := crypt()
	if e != nil {
		return e
	}
	file := filepath.Join(a.dir, "temp-"+random())
	defer os.Remove(file)
	if _, e = a.db.Exec("VACUUM INTO ?", file); e != nil || inspect(file) != nil {
		return verifyErr
	}
	f, e := os.Open(file)
	if e != nil {
		return verifyErr
	}
	defer f.Close()
	buf := new(bytes.Buffer)
	z := gzip.NewWriter(buf)
	n, e := io.Copy(z, io.LimitReader(f, maxSnapshot+1))
	if e != nil || n > maxSnapshot || z.Close() != nil {
		return verifyErr
	}
	encrypted := c.Seal(nil, nil, buf.Bytes(), []byte("bear-site-1"))
	b.Size = len(encrypted)
	b.Hash = pub.Hash(encrypted)
	if e = b.Storage.put(backups+b.ID, bytes.NewReader(encrypted)); e != nil {
		return e
	}
	check := file + "-verify"
	defer os.Remove(check)
	return b.load(check)
}
func (b Snapshot) load(path string) error {
	v, e := b.Storage.read(backups+b.ID, int64(b.Size))
	if e != nil {
		return e
	}
	if pub.Hash(v) != b.Hash {
		return verifyErr
	}
	return unpack(v, path)
}
func (a *App) runBackup(auto bool) error {
	if !a.backup.TryLock() {
		return errors.New("已有备份或恢复运行中")
	}
	defer a.backup.Unlock()
	return a.backupLocked(auto)
}
func (a *App) backupLocked(auto bool) error {
	s := a.backupStorage(a.plan())
	now := time.Now()
	b := Snapshot{At: now.Unix(), Auto: auto, ID: now.UTC().Format("20060102-150405") + "-" + random()[:12] + ".db.gz.enc", Storage: s}
	var old []Snapshot
	a.get("backups", &old)
	e := a.snapshot(&b)
	event := "备份已验证 "
	if e != nil {
		event = "备份失败 "
		b.Error = e.Error()
	}
	keep := []Snapshot{b}
	cutoff := now.AddDate(0, 0, -a.plan().Days).Unix()
	for _, x := range old {
		if e == nil && x.At < cutoff && (x.Error != "" || a.access(x.Storage).del(backups+x.ID) == nil) {
			continue
		}
		keep = append(keep, x)
	}
	a.set(event+b.ID, "backups", keep)
	return e
}
func (a *App) restore(r *http.Request) error {
	var q struct{ ID, Confirm string }
	if decode(r, &q) != nil || q.Confirm != "恢复" {
		return bad
	}
	a.write.Lock()
	defer a.write.Unlock()
	a.backup.Lock()
	defer a.backup.Unlock()
	if !a.authorized(r) {
		return bad
	}
	var hist []Snapshot
	a.get("backups", &hist)
	for _, b := range hist {
		if b.ID != q.ID || b.Error != "" {
			continue
		}
		tmp := filepath.Join(a.dir, "restore-"+random())
		defer os.Remove(tmp)
		b.Storage = a.access(b.Storage)
		if e := b.load(tmp); e != nil {
			return e
		}
		if e := a.backupLocked(false); e != nil {
			return errors.New("无法创建恢复前备份，已中止")
		}
		return a.importDB(tmp, b.ID)
	}
	return bad
}
func (a *App) importDB(tmp, id string) error {
	// Only switch content. Keep current credentials, audit trail, withdrawal decisions and backup index.
	prev := a.catalog()
	src, e := sql.Open("sqlite", tmp)
	if e != nil {
		return verifyErr
	}
	defer src.Close()
	rs := (&App{db: src}).catalog()
	for i, v := range rs {
		if v.Validate() != nil {
			return verifyErr
		}
		for _, old := range prev {
			if old.ID == v.ID && old.Reason != "" {
				rs[i].Reason = old.Reason
			}
		}
		if v.Key != "" && rs[i].Reason == "" {
			if !a.access(v.Storage).matches(v.Key, v.Hash, v.Size) {
				return errors.New("安装包核对失败，未切换数据库")
			}
		}
	}
	tx, e := a.db.Begin()
	if e != nil {
		return e
	}
	defer tx.Rollback()
	if _, e = tx.Exec("delete from kv where k='tokens' or k like 'task:%'"); e != nil {
		return e
	}
	if _, e = tx.Exec("insert or replace into kv values('catalog',?)", enc(rs)); e != nil {
		return e
	}
	if _, e = tx.Exec("insert into logs values(?,?)", time.Now().Unix(), "恢复 "+id); e != nil {
		return e
	}
	if e = tx.Commit(); e != nil {
		return e
	}
	a.sessionMu.Lock()
	clear(a.sessions)
	a.sessionMu.Unlock()
	return nil
}
func offline(dir string) {
	if len(os.Args) != 3 || os.Args[1] != "restore" {
		log.Fatal("site restore <下载到本机的备份.db.gz.enc>")
	}
	must(os.MkdirAll(dir, 0700))
	tmp := filepath.Join(dir, "offline-"+random())
	defer os.Remove(tmp)
	data, e := os.ReadFile(os.Args[2])
	must(e)
	must(unpack(data, tmp))
	db, e := sql.Open("sqlite", tmp)
	must(e)
	_, e = db.Exec("delete from kv where k in ('tokens','plan') or k like 'task:%';pragma wal_checkpoint(truncate)")
	must(e)
	must(db.Close())
	must(os.Link(tmp, filepath.Join(dir, "website.db")))
	fmt.Println("已恢复至空目录，请复核撤回记录、COS 权限并重新启用备份")
}
