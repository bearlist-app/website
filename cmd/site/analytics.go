package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"log"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"
)

// Analytics never holds up the release database or a download. Only bounded
// classifications enter the queue, never requests, addresses or raw headers.
var beijing = time.FixedZone("UTC+8", 8*3600)

const visitorCookie = "bear_visit"
const consentCookie = "bear_metrics"
const dayLayout = "2006-01-02"

func siteDay(t time.Time) string { return t.In(beijing).Format(dayLayout) }

type analytics struct {
	db    *sql.DB
	key   []byte
	queue chan metric
	lost  atomic.Uint64
}
type metric struct {
	day, kind, name, version, visitor string
	device, os, browser, source       string
	at                                int64
}

func newAnalytics(dir string) (*analytics, error) {
	db, err := sql.Open("sqlite", filepath.Join(dir, "analytics.db"))
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	_, err = db.Exec(`pragma busy_timeout=1500;pragma journal_mode=WAL;
 create table if not exists counts(day text,kind text,name text,version text,n integer,primary key(day,kind,name,version)) without rowid;
 create table if not exists audience(day text,visitor text,page text,n integer,first integer,last integer,primary key(day,visitor,page)) without rowid;
 create table if not exists config(id integer primary key,secret text);
 insert or ignore into config values(1,hex(randomblob(32)))`)
	a := &analytics{db: db, queue: make(chan metric, 8192)}
	if err == nil {
		err = db.QueryRow("select secret from config where id=1").Scan(&a.key)
	}
	if err != nil {
		db.Close()
		return nil, err
	}
	return a, nil
}
func (a *analytics) put(m metric) {
	select {
	case a.queue <- m:
	default:
		a.lost.Add(1)
	}
}
func (a *analytics) flush() error {
	n := len(a.queue)
	if n == 0 {
		return nil
	}
	tx, err := a.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	totals := map[metric]int{}
	type sample struct {
		views       int
		first, last int64
	}
	people := map[metric]sample{}
	for i := 0; i < n; i++ {
		m := <-a.queue
		if m.visitor != "" {
			k := metric{day: m.day, visitor: m.visitor, name: m.name}
			if m.kind == "file" {
				k.name = "file"
			}
			p := people[k]
			if p.views == 0 || m.at < p.first {
				p.first = m.at
			}
			if m.at > p.last {
				p.last = m.at
			}
			p.views++
			people[k] = p
			if m.kind == "consent" {
				continue
			}
		}
		if m.kind == "page" {
			for kind, name := range map[string]string{"device": m.device, "os": m.os, "browser": m.browser, "source": m.source} {
				totals[metric{day: m.day, kind: kind, name: name}]++
			}
		}
		totals[metric{day: m.day, kind: m.kind, name: m.name, version: m.version}]++
	}
	for m, count := range totals {
		_, err = tx.Exec("insert into counts values(?,?,?,?,?) on conflict do update set n=n+excluded.n", m.day, m.kind, m.name, m.version, count)
		if err != nil {
			break
		}
	}
	if err == nil {
		for k, p := range people {
			_, err = tx.Exec(`insert into audience values(?,?,?,?,?,?) on conflict do update set n=n+excluded.n,
 first=min(first,excluded.first),last=max(last,excluded.last)`, k.day, k.visitor, k.name, p.views, p.first, p.last)
			if err != nil {
				break
			}
		}
	}
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		a.lost.Add(uint64(n))
	}
	return err
}
func (a *analytics) prune(t time.Time) error {
	cutoff := siteDay(t.AddDate(0, 0, -89))
	for _, q := range []string{"delete from counts where day<?", "delete from audience where day<?"} {
		if _, e := a.db.Exec(q, cutoff); e != nil {
			return e
		}
	}
	return nil
}
func (a *analytics) run() {
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	var cleaned string
	for now := range tick.C {
		if siteDay(now) != cleaned && a.prune(now) == nil {
			cleaned = siteDay(now)
		}
		if err := a.flush(); err != nil {
			log.Print("官网统计写入失败")
		}
	}
}
func skipMetrics(r *http.Request) bool {
	if r.Header.Get("DNT") == "1" || r.Header.Get("Sec-GPC") == "1" {
		return true
	}
	ua := strings.ToLower(r.UserAgent())
	if ua == "" || r.Header.Get("Purpose") != "" || r.Header.Get("Sec-Purpose") != "" {
		return true
	}
	for _, marker := range []string{"bot", "crawler", "spider", "slurp", "preview", "headless", "curl/", "wget/", "go-http-client", "python-requests", "lighthouse", "monitoring", "uptimerobot"} {
		if strings.Contains(ua, marker) {
			return true
		}
	}
	return false
}
func (a *analytics) mac(s string) string {
	h := hmac.New(sha256.New, a.key)
	h.Write([]byte(s))
	return hex.EncodeToString(h.Sum(nil)[:16])
}
func (a *analytics) visitor(r *http.Request, now time.Time) string {
	c, e := r.Cookie(visitorCookie)
	if e != nil || len(c.Value) != 92 {
		return ""
	}
	raw, tag, _ := strings.Cut(c.Value, ".")
	if len(raw) != 59 || !hmac.Equal([]byte(tag), []byte(a.mac(raw))) {
		return ""
	}
	start, e := time.ParseInLocation(dayLayout, raw[:10], beijing)
	if e != nil || now.Before(start) || !now.Before(start.AddDate(0, 0, 30)) {
		return ""
	}
	return a.mac("visitor:" + raw)
}
func publicPage(p string) bool { return p == "home" || p == "download" || p == "history" || p == "apk" }

// Explicit same-origin choice. A decline or withdrawal leaves only a preference.
// A newly consenting visitor joins the sample on the current page without
// incrementing the anonymous page counter a second time.
func (a *App) consent(w http.ResponseWriter, r *http.Request) (any, error) {
	var in struct {
		Allow *bool
		Page  string
	}
	if r.Header.Get("Origin") != a.base || decode(r, &in) != nil || in.Allow == nil || !publicPage(in.Page) {
		return nil, bad
	}
	now := time.Now()
	value, choice, ttl := "", "no", -1
	if *in.Allow {
		if a.stats == nil || skipMetrics(r) {
			return nil, errors.New("暂时无法启用访客统计")
		}
		if a.stats.visitor(r, now) != "" {
			return true, nil
		}
		start := siteDay(now)
		raw := start + "-" + random()
		value = raw + "." + a.stats.mac(raw)
		day, _ := time.ParseInLocation(dayLayout, start, beijing)
		ttl = int(day.AddDate(0, 0, 30).Sub(now).Seconds())
		choice = "yes"
		a.stats.put(metric{day: start, kind: "consent", name: in.Page, visitor: a.stats.mac("visitor:" + raw), at: now.UnixMilli()})
	}
	set := func(name, val string, age int, private bool) {
		http.SetCookie(w, &http.Cookie{Name: name, Value: val, Path: "/", Secure: strings.HasPrefix(a.base, "https:"), SameSite: http.SameSiteLaxMode, HttpOnly: private, MaxAge: age})
	}
	set(visitorCookie, value, ttl, true)
	if ttl < 0 {
		ttl = 30 * 86400
	}
	set(consentCookie, choice, ttl, false)
	return true, nil
}
func groupUA(r *http.Request) (string, string, string) {
	ua := strings.ToLower(r.UserAgent())
	dev, os, browser := "电脑", "其他", "其他"
	switch {
	case strings.Contains(ua, "harmonyos") || strings.Contains(ua, "openharmony"):
		os = "HarmonyOS"
	case strings.Contains(ua, "android"):
		os = "Android"
	case device(r) == "ios":
		os = "iOS"
	case strings.Contains(ua, "windows"):
		os = "Windows"
	case strings.Contains(ua, "macintosh"):
		os = "macOS"
	case strings.Contains(ua, "linux"):
		os = "Linux"
	}
	if strings.Contains(ua, "ipad") || strings.Contains(ua, "tablet") || os == "Android" && !strings.Contains(ua, "mobile") || os == "iOS" && strings.Contains(ua, "macintosh") {
		dev = "平板及其他"
	} else if device(r) != "desktop" {
		dev = "手机"
	}
	for _, entry := range [][2]string{{"micromessenger", "微信"}, {"edg/", "Edge"}, {"edga/", "Edge"}, {"edgios/", "Edge"}, {"firefox/", "Firefox"}, {"fxios/", "Firefox"}, {"chrome/", "Chrome"}, {"crios/", "Chrome"}, {"safari/", "Safari"}} {
		if strings.Contains(ua, entry[0]) {
			browser = entry[1]
			break
		}
	}
	return dev, os, browser
}
func sourceGroup(r *http.Request, base string, apk bool) string {
	if apk {
		return "扫码入口"
	}
	u, e := url.Parse(r.Referer())
	if e != nil || u.Hostname() == "" {
		if r.Header.Get("Sec-Fetch-Site") == "same-origin" {
			return "站内跳转"
		}
		return "直接访问或未知"
	}
	host := strings.ToLower(u.Hostname())
	local, _ := url.Parse(base)
	if host == strings.ToLower(local.Hostname()) {
		return "站内跳转"
	}
	for _, d := range []string{"baidu.com", "bing.com", "google.com", "google.com.hk", "sogou.com", "so.com", "duckduckgo.com", "yandex.com"} {
		if host == d || strings.HasSuffix(host, "."+d) {
			return "搜索引擎"
		}
	}
	return "外部链接"
}
func (a *App) view(r *http.Request, page string) {
	if a.stats == nil || r.Method != "GET" || skipMetrics(r) || !strings.Contains(r.Header.Get("Accept"), "text/html") {
		return
	}
	if dest := r.Header.Get("Sec-Fetch-Dest"); dest != "" && dest != "document" {
		return
	}
	if page == "download" && r.URL.Query().Has("apk") {
		page = "apk"
	}
	now := time.Now()
	day := siteDay(now)
	dev, os, browser := groupUA(r)
	a.stats.put(metric{day: day, kind: "page", name: page, at: now.UnixMilli(), visitor: a.stats.visitor(r, now), device: dev, os: os, browser: browser, source: sourceGroup(r, a.base, page == "apk")})
}
func (a *App) downloadRedirect(w http.ResponseWriter, r *http.Request, v Record, target string) {
	http.Redirect(w, r, target, http.StatusFound)
	if a.stats == nil || r.Method != "GET" || skipMetrics(r) || r.Header.Get("Range") != "" || r.Header.Get("Sec-Fetch-Dest") == "image" {
		return
	}
	now := time.Now()
	a.stats.put(metric{day: siteDay(now), kind: "file", name: v.Platform, version: v.Version, visitor: a.stats.visitor(r, now), at: now.UnixMilli()})
}

type counter struct {
	Day, Kind, Name, Version string
	N                        int
}
type report struct {
	Counts                                                 []counter
	Daily                                                  map[string]int
	Pages                                                  map[string]int
	Visitors, Views, Active, Returning, Landing, Converted int
	Lost                                                   uint64
}

func (a *App) analyticsReport(r *http.Request) (any, error) {
	var in struct{ From, To string }
	if decode(r, &in) != nil {
		return nil, bad
	}
	now := time.Now()
	for _, s := range []string{in.From, in.To} {
		if _, e := time.Parse(dayLayout, s); e != nil || s < siteDay(now.AddDate(0, 0, -89)) || s > siteDay(now) {
			return nil, bad
		}
	}
	if in.From > in.To {
		return nil, bad
	}
	if a.stats == nil {
		return nil, errors.New("统计服务不可用，请检查官网数据目录")
	}
	out, err := a.stats.report(in.From, in.To, now)
	if err != nil {
		return nil, errors.New("统计数据读取失败，请刷新重试")
	}
	return out, nil
}
func (a *analytics) report(from, to string, now time.Time) (report, error) {
	out := report{Counts: []counter{}, Daily: map[string]int{}, Pages: map[string]int{}, Lost: a.lost.Load()}
	tx, err := a.db.Begin()
	if err != nil {
		return out, err
	}
	defer tx.Rollback()
	rows, err := tx.Query("select day,kind,name,version,n from counts where day between ? and ?", from, to)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var c counter
		if err = rows.Scan(&c.Day, &c.Kind, &c.Name, &c.Version, &c.N); err != nil {
			return out, err
		}
		out.Counts = append(out.Counts, c)
	}
	if err = rows.Err(); err != nil {
		return out, err
	}
	// No individual identifiers cross the administrator API.
	for _, group := range []struct {
		field string
		dest  map[string]int
	}{{"day", out.Daily}, {"page", out.Pages}} {
		rows, err = tx.Query("select "+group.field+",count(distinct visitor) from audience where day between ? and ? and page!='file' group by "+group.field, from, to)
		if err != nil {
			return out, err
		}
		for rows.Next() {
			var s string
			var n int
			if err = rows.Scan(&s, &n); err != nil {
				rows.Close()
				return out, err
			}
			group.dest[s] = n
		}
		if err = rows.Err(); err != nil {
			return out, err
		}
	}
	err = tx.QueryRow(`with grouped as (
 select visitor,min(day) filter(where page!='file') as since,
 sum(n) filter(where day>=? and page!='file') as views,
 min(first) filter(where day>=? and page in ('download','apk')) as landing,
 max(last) filter(where day>=? and page='file') as requested
 from audience where day<=? group by visitor)
 select count(*),coalesce(sum(views),0),count(*) filter(where since<?),
 count(landing),count(*) filter(where requested>=landing)
 from grouped where views>0`, from, from, from, to, from).Scan(&out.Visitors, &out.Views, &out.Returning, &out.Landing, &out.Converted)
	if err != nil {
		return out, err
	}
	err = tx.QueryRow("select count(distinct visitor) from audience where day>=? and page!='file' and last>=?", siteDay(now.Add(-5*time.Minute)), now.UnixMilli()-300000).Scan(&out.Active)
	return out, err
}
