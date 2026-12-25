package main

import (
	"bearlist/website/internal/pub"
	"crypto/rand"
	"crypto/subtle"
	"database/sql"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	_ "modernc.org/sqlite"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

//go:embed dist
var assets embed.FS
var bad = errors.New("参数错误")

func random() string { var b [24]byte; rand.Read(b[:]); return hex.EncodeToString(b[:]) }
func must(e error) {
	if e != nil {
		panic(e)
	}
}
func enc(v any) string { b, e := json.Marshal(v); must(e); return string(b) }
func decode(r *http.Request, v any) error {
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if d.Decode(v) != nil {
		return bad
	}
	return nil
}

type App struct {
	stats                    *analytics
	db                       *sql.DB
	dir, base, password      string
	sessionMu, write, backup sync.Mutex
	sessions                 map[string]time.Time
	failures                 int
	until                    time.Time
}
type Token struct {
	ID, Name, Scope string
	Publish         bool
	Expires         int64
}
type Log struct {
	At    int64
	Event string
}
type Admin struct {
	Storage      storageSettings
	SecretIdHint string
	Enabled      bool
	Plan         Plan
	Tokens       []Token
	History      []Record
	Jobs         []Task
	Logs         []Log
	Backups      []Snapshot
	URL          string
}

func (a *App) get(k string, v any) bool {
	var s string
	e := a.db.QueryRow("select v from kv where k=?", k).Scan(&s)
	if e == sql.ErrNoRows {
		return false
	}
	must(e)
	must(json.Unmarshal([]byte(s), v))
	return true
}
func (a *App) set(event string, pairs ...any) {
	tx, e := a.db.Begin()
	must(e)
	defer tx.Rollback()
	for i := 0; i < len(pairs); i += 2 {
		_, e = tx.Exec("insert or replace into kv values(?,?)", pairs[i], enc(pairs[i+1]))
		must(e)
	}
	if event != "" {
		_, e = tx.Exec("insert into logs values(?,?)", time.Now().Unix(), event)
		must(e)
	}
	must(tx.Commit())
}
func (a *App) storageSettings() (s storageSettings) {
	a.get("storage", &s)
	s.Storage = a.access(s.Storage)
	return s
}
func (a *App) storage() Storage    { return a.storageSettings().Storage }
func (a *App) tokens() (t []Token) { a.get("tokens", &t); return }
func (a *App) state() Admin {
	s := Admin{Storage: a.storageSettings(), Plan: a.plan(), History: a.catalog(), Tokens: a.tokens(), URL: a.base + "/api/releases"}
	s.Enabled = s.Storage.Bucket != ""
	if s.Storage.Mode == "managed" {
		if k, err := s.Storage.keys(); err == nil && len(k.SecretID) >= 8 {
			s.SecretIdHint = "••••" + k.SecretID[len(k.SecretID)-4:]
		}
	}
	if !s.Enabled {
		s.Storage.Storage = Storage{Region: "ap-guangzhou", Mode: "managed", Prefix: "releases/"}
	}
	a.get("backups", &s.Backups)
	for i := range s.Tokens {
		s.Tokens[i].ID = s.Tokens[i].ID[:12]
	}
	rows, e := a.db.Query("select v from kv where k like 'task:%' order by rowid desc limit 50")
	must(e)
	for rows.Next() {
		var j Task
		var raw string
		must(rows.Scan(&raw))
		must(json.Unmarshal([]byte(raw), &j))
		j.Owner = ""
		s.Jobs = append(s.Jobs, j)
	}
	rows.Close()
	rows, e = a.db.Query("select * from logs order by rowid desc limit 150")
	must(e)
	defer rows.Close()
	for rows.Next() {
		var l Log
		must(rows.Scan(&l.At, &l.Event))
		s.Logs = append(s.Logs, l)
	}
	return s
}
func (a *App) login(w http.ResponseWriter, r *http.Request) error {
	var p struct{ Password string }
	if decode(r, &p) != nil {
		return bad
	}
	a.sessionMu.Lock()
	defer a.sessionMu.Unlock()
	now := time.Now()
	if now.Before(a.until) {
		return errors.New("请稍后再试")
	}
	if subtle.ConstantTimeCompare([]byte(p.Password), []byte(a.password)) != 1 {
		a.failures++
		if a.failures >= 6 {
			a.until = now.Add(time.Minute)
			a.failures = 0
		}
		return errors.New("管理员密码错误")
	}
	a.failures = 0
	for id, t := range a.sessions {
		if t.Before(now) {
			delete(a.sessions, id)
		}
	}
	id := random()
	a.sessions[id] = now.Add(8 * time.Hour)
	http.SetCookie(w, &http.Cookie{Name: "bear_admin", Value: id, Path: "/api/admin", HttpOnly: true, Secure: strings.HasPrefix(a.base, "https:"), SameSite: http.SameSiteStrictMode})
	return nil
}
func (a *App) authorized(r *http.Request) bool {
	c, e := r.Cookie("bear_admin")
	if e != nil {
		return false
	}
	a.sessionMu.Lock()
	defer a.sessionMu.Unlock()
	ok := time.Now().Before(a.sessions[c.Value])
	if r.PathValue("action") == "logout" {
		delete(a.sessions, c.Value)
	}
	return ok
}

// Separate the administrator's drafts from CLI token hashes.
const adminUploadOwner = "website-admin"

func (a *App) admin(w http.ResponseWriter, r *http.Request) (any, error) {
	act := r.PathValue("action")
	if origin := r.Header.Get("Origin"); origin != "" && origin != a.base {
		return nil, errors.New("请从配置的 SITE_URL 打开后台")
	}
	if act == "login" {
		return true, a.login(w, r)
	}
	if !a.authorized(r) {
		w.WriteHeader(401)
		return nil, nil
	}
	if act == "logout" {
		http.SetCookie(w, &http.Cookie{Name: "bear_admin", Path: "/api/admin", MaxAge: -1, HttpOnly: true})
		return true, nil
	}
	if act == "analytics" {
		return a.analyticsReport(r)
	}
	if act == "state" {
		return a.state(), nil
	}
	if act == "backup" {
		return true, a.runBackup(false)
	}
	if act == "restore" {
		return true, a.restore(r)
	}
	a.write.Lock()
	defer a.write.Unlock()
	if !a.authorized(r) {
		return nil, bad
	}
	switch act {
	case "release-prepare", "release-upload", "release-commit":
		return a.releaseAction(r, strings.TrimPrefix(act, "release-"), Token{ID: adminUploadOwner, Name: "官网后台", Scope: "*", Publish: false})
	case "test", "enable":
		return a.configureStorage(r, act == "enable")
	case "token":
		var t Token
		if decode(r, &t) != nil || len(t.Name) < 1 || len(t.Name) > 60 || t.Expires <= time.Now().Unix() || (t.Scope != "*" && !pub.Target.MatchString(t.Scope)) {
			return nil, bad
		}
		key := random()
		t.ID = pub.Hash([]byte(key))
		a.set("新建令牌 "+t.Name, "tokens", append(a.tokens(), t))
		return key, nil
	case "revoke":
		var x struct{ ID string }
		if decode(r, &x) != nil {
			return nil, bad
		}
		ts := a.tokens()
		for i, t := range ts {
			if t.ID[:12] == x.ID {
				a.set("撤销令牌 "+t.Name, "tokens", append(ts[:i], ts[i+1:]...))
				return true, nil
			}
		}
	case "plan":
		return true, a.savePlan(r)
	case "publish", "reject", "withdraw", "edit":
		return a.moderate(act, r)
	}
	return nil, bad
}

type handler func(http.ResponseWriter, *http.Request) (any, error)

func api(h handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, 1024*1024)
		if r.Method == "POST" && (!strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") || r.Header.Get("Sec-Fetch-Site") == "cross-site") {
			http.Error(w, "请求来源无效", 403)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		v, e := h(w, r)
		if e != nil {
			w.WriteHeader(400)
			json.NewEncoder(w).Encode(e.Error())
			return
		}
		if v != nil {
			json.NewEncoder(w).Encode(v)
		}
	}
}
func (a *App) routes() http.Handler {
	m := http.NewServeMux()
	m.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		if a.db.Ping() != nil {
			w.WriteHeader(503)
		} else {
			fmt.Fprint(w, "ok")
		}
	})
	m.HandleFunc("POST /api/metrics-choice", api(a.consent))
	m.HandleFunc("POST /api/admin/{action}", api(a.admin))
	m.HandleFunc("POST /api/releases/{action}", api(a.release))
	m.HandleFunc("GET /api/catalog", api(a.public))
	m.HandleFunc("GET /downloads/{id}", a.download)
	m.HandleFunc("GET /updates/{name}", a.update)
	sub, e := fs.Sub(assets, "dist")
	must(e)
	for _, p := range []string{"/{$}", "/download", "/history", "/admin"} {
		m.HandleFunc("GET "+p, func(w http.ResponseWriter, r *http.Request) {
			b, err := fs.ReadFile(sub, "index.html")
			if err != nil {
				http.NotFound(w, r)
				return
			}
			if p != "/admin" {
				page := strings.TrimPrefix(r.URL.Path, "/")
				if page == "" {
					page = "home"
				}
				a.view(r, page)
			}
			w.Header().Set("Content-Type", "text/html;charset=utf-8")
			w.Write(b)
		})
	}
	m.Handle("GET /", http.FileServerFS(sub))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; frame-ancestors 'none'; base-uri 'none'; object-src 'none'")
		defer func() {
			if v := recover(); v != nil {
				log.Printf("request failed %T", v)
				http.Error(w, "服务异常", 500)
			}
		}()
		m.ServeHTTP(w, r)
	})
}
func open(dir, base, password string) *App {
	u, e := url.Parse(base)
	if e != nil || u.Host == "" || u.User != nil || u.RequestURI() != "/" || u.Fragment != "" || !(u.Scheme == "https" || u.Scheme == "http" && (u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1")) || len(password) < 14 {
		panic("SITE_URL 须为 HTTPS 根地址或本机 HTTP，SITE_ADMIN_PASSWORD 至少 14 位")
	}
	must(os.MkdirAll(dir, 0700))
	db, e := sql.Open("sqlite", filepath.Join(dir, "website.db"))
	must(e)
	db.SetMaxOpenConns(1)
	_, e = db.Exec("pragma busy_timeout=5000;pragma journal_mode=WAL;create table if not exists kv(k text primary key,v text not null);create table if not exists logs(at integer,event text);pragma user_version=1")
	must(e)
	return &App{db: db, dir: dir, base: base, password: password, sessions: map[string]time.Time{}}
}
func main() {
	if len(os.Args) > 1 && os.Args[1] == "health" {
		r, e := http.Get("http://127.0.0.1:8080/healthz")
		if e != nil || r.StatusCode != 200 {
			os.Exit(1)
		}
		return
	}
	d := os.Getenv("SITE_DATA")
	if d == "" {
		d = "/data"
	}
	if len(os.Args) > 1 {
		offline(d)
		return
	}
	if len(os.Getenv("SITE_BACKUP_KEY")) < 32 || os.Getenv("SITE_BACKUP_KEY") == os.Getenv("SITE_ADMIN_PASSWORD") {
		log.Fatal(keyErr)
	}
	a := open(d, strings.TrimRight(os.Getenv("SITE_URL"), "/"), os.Getenv("SITE_ADMIN_PASSWORD"))
	defer a.db.Close()
	stats, err := newAnalytics(d)
	if err != nil {
		log.Print("官网统计不可用，下载与发布服务继续运行")
	} else {
		a.stats = stats
		defer stats.db.Close()
		go stats.run()
	}
	go a.scheduler()
	addr := os.Getenv("SITE_LISTEN")
	if addr == "" {
		addr = ":8080"
	}
	log.Fatal((&http.Server{Addr: addr, Handler: a.routes(), ReadHeaderTimeout: 8 * time.Second, ReadTimeout: 60 * time.Second, IdleTimeout: 60 * time.Second}).ListenAndServe())
}
