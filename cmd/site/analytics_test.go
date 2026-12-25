package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func enableAnalytics(t *testing.T, a *App) {
	t.Helper()
	st, err := newAnalytics(a.dir)
	if err != nil {
		t.Fatal(err)
	}
	a.stats = st
	t.Cleanup(func() { st.db.Close() })
}
func TestMetricsConsentAndRedirects(t *testing.T) {
	a, _, s, rec := cdnFixture(t)
	enableAnalytics(t, a)
	routes := a.routes()
	const ua = "Mozilla/5.0 (Android; Mobile) Chrome/120 PrivateDevice"
	var visitor *http.Cookie
	req := func(method, path, body string, headers ...string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Accept", "text/html")
		r.Header.Set("User-Agent", ua)
		r.Header.Set("Origin", a.base)
		if visitor != nil {
			r.AddCookie(visitor)
		}
		for i := 0; i < len(headers); i += 2 {
			r.Header.Set(headers[i], headers[i+1])
		}
		w := httptest.NewRecorder()
		routes.ServeHTTP(w, r)
		return w
	}
	if w := req("GET", "/?secret=private", "", "Referer", "https://www.baidu.com/search?q=private"); w.Code != 200 || len(w.Result().Cookies()) != 0 {
		t.Fatal("anonymous visit set cookies or page missing", w.Code)
	}
	consent := "{\"Allow\":true,\"Page\":\"home\"}"
	if req("POST", "/api/metrics-choice", consent, "Origin", "https://other.test").Code != 400 {
		t.Fatal("accepted foreign origin")
	}
	if req("POST", "/api/metrics-choice", consent, "DNT", "1").Code != 400 {
		t.Fatal("DNT")
	}
	w := req("POST", "/api/metrics-choice", consent)
	if w.Code != 200 {
		t.Fatal(w.Code)
	}
	visitor = w.Result().Cookies()[0]
	if !visitor.HttpOnly || visitor.Name != visitorCookie || visitor.MaxAge > 30*86400 {
		t.Fatal("consent cookie")
	}
	req("GET", "/download", "")
	req("GET", "/download", "")
	req("GET", "/download?apk=dummy", "")
	req("GET", "/admin", "")
	req("GET", "/api/catalog", "")
	req("HEAD", "/history", "")
	req("GET", "/history", "", "Sec-Purpose", "prefetch")
	req("GET", "/history", "", "User-Agent", "ExampleBot")
	req("GET", "/history", "", "Sec-GPC", "1")
	link := "/downloads/" + rec.ID
	req("GET", "/downloads/missing", "")
	req("GET", "/updates/"+rec.Name, "")
	req("GET", link, "", "Range", "bytes=200-")
	req("GET", link, "", "User-Agent", ua+" MicroMessenger")
	req("GET", link, "", "User-Agent", "iPhone Mobile")
	req("HEAD", link, "")
	if req("GET", link, "").Code != 302 {
		t.Fatal("signed download")
	}
	a.set("", "storage", storageSettings{Storage: s, CDNDomain: "dl.example.com"})
	if w := req("GET", link, ""); !strings.HasPrefix(w.Header().Get("Location"), "https://dl.example.com/") {
		t.Fatal("cdn")
	}
	if err := a.stats.flush(); err != nil {
		t.Fatal(err)
	}
	today := siteDay(time.Now())
	body := enc(map[string]string{"From": today, "To": today})
	if req("POST", "/api/admin/analytics", body).Code != 401 {
		t.Fatal("anonymous analytics report")
	}
	report, err := a.stats.report(today, today, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if report.Visitors != 1 || report.Views != 4 || report.Active != 1 || report.Landing != 1 || report.Converted != 1 || report.Daily[today] != 1 || report.Pages["download"] != 1 {
		t.Fatalf("audience %+v", report)
	}
	counts := map[string]int{}
	for _, row := range report.Counts {
		counts[row.Kind] += row.N
		counts[row.Name] += row.N
		if row.Kind == "file" && (row.Version != "2.2.8" || row.Name != "android") {
			t.Fatal(row)
		}
	}
	if counts["page"] != 4 || counts["file"] != 2 || counts["搜索引擎"] != 1 || counts["扫码入口"] != 1 || counts["device"] != 4 || counts["微信"] > 0 {
		t.Fatal(counts)
	}
	for _, bad := range []string{"private", "PrivateDevice", "baidu.com", visitor.Value, rec.ID} {
		if strings.Contains(enc(report), bad) {
			t.Fatal("raw values exposed")
		}
	}
	if w := req("POST", "/api/metrics-choice", strings.Replace(consent, "true", "false", 1)); w.Result().Cookies()[0].MaxAge != -1 {
		t.Fatal("no revocation")
	}
	visitor.Value = "x" + visitor.Value[1:]
	req("GET", "/history", "")
	if err := a.stats.flush(); err != nil {
		t.Fatal(err)
	}
	if out, e := a.stats.report(today, today, time.Now()); e != nil || out.Visitors != 1 || out.Views != 4 {
		t.Fatal(out, e)
	}
}
func TestMetricsRange(t *testing.T) {
	a, _ := fixture(t)
	enableAnalytics(t, a)
	now := time.Date(2026, 12, 24, 16, 1, 0, 0, time.UTC)
	d, y := siteDay(now), siteDay(now.Add(-2*time.Minute))
	if d != "2026-12-25" || y != "2026-12-24" {
		t.Fatal("timezone")
	}
	for _, v := range []metric{
		{day: y, visitor: "same", kind: "page", name: "download", at: now.Add(-2 * time.Minute).UnixMilli()},
		{day: d, visitor: "same", kind: "page", name: "home", at: now.UnixMilli()},
		{day: d, visitor: "other", kind: "file", name: "android", at: 1},
		{day: d, visitor: "other", kind: "page", name: "apk", at: 2},
	} {
		a.stats.put(v)
	}
	if e := a.stats.flush(); e != nil {
		t.Fatal(e)
	}
	both, e := a.stats.report(y, d, now)
	if e != nil || both.Visitors != 2 || both.Converted != 0 || both.Returning != 0 || both.Daily[d] != 2 || both.Daily[y] != 1 {
		t.Fatal(both, e)
	}
	one, e := a.stats.report(d, d, now)
	if e != nil || one.Returning != 1 || one.Landing != 1 {
		t.Fatal(one, e)
	}
	if e = a.stats.prune(now.AddDate(0, 0, 90)); e != nil {
		t.Fatal(e)
	}
	empty, e := a.stats.report(y, d, now)
	if e != nil || empty.Visitors != 0 || len(empty.Counts) != 0 {
		t.Fatal(empty, e)
	}
	a.stats.queue = make(chan metric, 1)
	a.stats.put(metric{})
	a.stats.put(metric{})
	if a.stats.lost.Load() != 1 {
		t.Fatal("overload")
	}
}
