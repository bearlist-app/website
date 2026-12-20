package main

import (
	"io"
	"net/http"
	"net/http/cookiejar"
	"os"
	"strings"
	"testing"
)

func TestManagedCredentials(t *testing.T) {
	a, url := fixture(t)
	t.Setenv("COS_SECRET_ID", "")
	t.Setenv("COS_SECRET_KEY", "")
	jar, _ := cookiejar.New(nil)
	c := http.Client{Jar: jar}
	s := Storage{Bucket: "demo-12345678", Region: "ap-shanghai", Prefix: "releases/", Mode: "managed"}
	one := cosKeys{"AKIDfirst1234", random()}
	two := cosKeys{"AKIDsecond5678", random()}
	sensitive := []string{one.SecretID, one.SecretKey, two.SecretID, two.SecretKey}
	check := func(data string) {
		t.Helper()
		for _, v := range sensitive {
			if strings.Contains(data, v) {
				t.Fatal("credential in public state, logs or plain database")
			}
		}
	}
	post := func(path string, data any, want int) string {
		t.Helper()
		resp, e := c.Post(url+"/api/admin/"+path, "application/json", strings.NewReader(enc(data)))
		if e != nil {
			t.Fatal(e)
		}
		defer resp.Body.Close()
		buf, e := io.ReadAll(resp.Body)
		check(string(buf))
		if e != nil || resp.StatusCode != want {
			t.Fatalf("%s: %d wanted %d", path, resp.StatusCode, want)
		}
		return string(buf)
	}
	post("test", storageInput{s, one}, 401)
	post("login", map[string]string{"Password": a.password}, 200)
	post("test", s, 400)
	post("test", storageInput{s, one}, 200)
	if a.storage().Bucket != "" || a.get(credentialSlot, new(string)) {
		t.Fatal("test persisted credentials")
	}
	post("enable", storageInput{s, one}, 200)
	first := a.storage()
	if first.sealed == "" || first.Mode != "managed" {
		t.Fatal("no encrypted record")
	}
	state := post("state", nil, 200)
	if !strings.Contains(state, "••••1234") || strings.Contains(state, first.sealed) {
		t.Fatal("masking failed")
	}
	post("plan", Plan{On: true, Time: "02:00", Weekday: -1, Days: 15}, 200)
	post("backup", nil, 200)
	snapshot := a.state().Backups[0]
	post("test", s, 200)
	post("enable", storageInput{s, cosKeys{SecretID: two.SecretID}}, 400)
	post("enable", storageInput{s, cosKeys{"AKIDdenied", random()}}, 400)
	post("test", storageInput{s, two}, 200)
	if a.storage() != first {
		t.Fatal("test or failure changed active keys")
	}
	post("enable", storageInput{s, two}, 200)
	if a.storage().sealed == first.sealed {
		t.Fatal("rotation not persisted")
	}
	for _, op := range []string{"GET", "PUT"} {
		signed, err := a.access(s).sign(op, "releases/test")
		if err != nil || !strings.Contains(signed, two.SecretID) {
			t.Fatal("new credentials not in use")
		}
	}
	if !strings.Contains(post("state", nil, 200), "••••5678") {
		t.Fatal("rotation not reflected")
	}
	var all string
	must(a.db.QueryRow("select group_concat(v) from kv").Scan(&all))
	check(all)
	must(a.db.QueryRow("select group_concat(event) from logs").Scan(&all))
	check(all)
	reopened := open(a.dir, a.base, a.password)
	defer reopened.db.Close()
	if got, err := reopened.storage().keys(); err != nil || got != two {
		t.Fatal("could not reopen credentials")
	}
	post("restore", map[string]string{"ID": snapshot.ID, "Confirm": "恢复"}, 200)
	if got, err := a.storage().keys(); err != nil || got != two {
		t.Fatal("restore reverted credentials")
	}
	master := os.Getenv("SITE_BACKUP_KEY")
	t.Setenv("SITE_BACKUP_KEY", random())
	if _, err := a.storage().client(); err == nil {
		t.Fatal("wrong master key accepted")
	}
	t.Setenv("SITE_BACKUP_KEY", master)
	a.set("", credentialSlot, "damaged")
	if _, err := a.storage().client(); err == nil {
		t.Fatal("damaged credential accepted")
	}
}
