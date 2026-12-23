package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	cos "github.com/tencentyun/cos-go-sdk-v5"
	"io"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path"
	"regexp"
	"strings"
	"time"
)

type Storage struct {
	Bucket, Region, Prefix, Mode string
	sealed                       string // Deliberately excluded from JSON and API responses.
}

// Only the current settings carry the CDN. Jobs, releases and backups keep
// their original storage location even when the download domain changes.
type storageSettings struct {
	Storage
	CDNDomain string
}

var cdnHost = regexp.MustCompile(`^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]([a-z0-9-]{0,61}[a-z0-9])?$`)

func normalizeCDN(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil
	}
	host := strings.TrimSuffix(strings.TrimPrefix(strings.ToLower(raw), "https://"), "/")
	if len(host) > 253 || !cdnHost.MatchString(host) || strings.HasSuffix(host, ".localhost") ||
		strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".internal") {
		return "", errors.New("请填写有效的 HTTPS 加速域名，如 dl.example.com，不含端口、路径或参数")
	}
	return host, nil
}

// The CDN authenticates to its origin. Never forward a COS signature, session
// token or credential to the configured host, or fetch that host server-side.
func (s storageSettings) cdnURL(v Record) string {
	if s.CDNDomain == "" || v.Reason != "" || v.Key == "" || !s.valid() ||
		v.Storage.Bucket != s.Bucket || v.Storage.Region != s.Region || v.Storage.Prefix != s.Prefix ||
		!strings.HasPrefix(v.Key, s.Prefix) || path.Clean(v.Key) != v.Key {
		return ""
	}
	host, err := normalizeCDN(s.CDNDomain)
	if err != nil || host == "" {
		return ""
	}
	return (&url.URL{Scheme: "https", Host: host, Path: "/" + v.Key}).String()
}

const backups = "backups/website/"

var storageErr = errors.New("请先在后台验证并启用腾讯云 COS，检查存储桶、地域及凭据权限")
var qaEndpoint string // set only by test fixtures
func (s Storage) valid() bool {
	return regexp.MustCompile("^[a-z0-9-]{1,50}-[0-9]{5,15}$").MatchString(s.Bucket) &&
		regexp.MustCompile("^[a-z0-9-]{2,40}$").MatchString(s.Region) &&
		regexp.MustCompile("^([a-zA-Z0-9_-]+/)+$").MatchString(s.Prefix) && !strings.HasPrefix(s.Prefix, "backups/")
}
func (s Storage) client() (*cos.Client, error) {
	if !s.valid() {
		return nil, storageErr
	}
	u, _ := url.Parse("https://" + s.Bucket + ".cos." + s.Region + ".myqcloud.com")
	if qaEndpoint != "" {
		u, _ = url.Parse(qaEndpoint)
	}
	var t http.RoundTripper
	switch s.Mode {
	case "managed":
		k, err := s.keys()
		if err != nil {
			return nil, err
		}
		t = &cos.AuthorizationTransport{SecretID: k.SecretID, SecretKey: k.SecretKey}
	case "role":
		t = &cos.CVMCredentialTransport{}
	case "env":
		id, k := os.Getenv("COS_SECRET_ID"), os.Getenv("COS_SECRET_KEY")
		if id == "" || k == "" {
			return nil, storageErr
		}
		t = &cos.AuthorizationTransport{SecretID: id, SecretKey: k, SessionToken: os.Getenv("COS_SESSION_TOKEN")}
	default:
		return nil, storageErr
	}
	return cos.NewClient(&cos.BaseURL{BucketURL: u}, &http.Client{Transport: t, Timeout: 4 * time.Minute, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}), nil
}
func (s Storage) sign(method, key string) (string, error) {
	c, e := s.client()
	if e != nil {
		return "", e
	}
	ttl := 10 * time.Minute
	if method == "GET" {
		ttl = 2 * time.Minute
	}
	var options any
	// APK files are ZIP containers. Preserve the Android type and filename even when
	// object storage or the browser would otherwise identify the bytes as a ZIP.
	if method == "GET" && strings.HasSuffix(key, ".apk") {
		options = &cos.ObjectGetOptions{
			ResponseContentType:        "application/vnd.android.package-archive",
			ResponseContentDisposition: mime.FormatMediaType("attachment", map[string]string{"filename": path.Base(key)}),
		}
	}
	u, e := c.Object.GetPresignedURL2(context.Background(), method, key, ttl, options)
	if e != nil {
		return "", storageErr
	}
	return u.String(), nil
}
func (s Storage) put(k string, r io.Reader) error {
	c, e := s.client()
	if e != nil {
		return e
	}
	_, e = c.Object.Put(context.Background(), k, r, nil)
	if e != nil {
		return storageErr
	}
	return nil
}
func (s Storage) get(k string) (io.ReadCloser, error) {
	c, e := s.client()
	if e != nil {
		return nil, e
	}
	res, e := c.Object.Get(context.Background(), k, nil)
	if e != nil {
		return nil, storageErr
	}
	return res.Body, nil
}
func (s Storage) del(k string) error {
	c, e := s.client()
	if e != nil {
		return e
	}
	_, e = c.Object.Delete(context.Background(), k)
	if e != nil {
		return storageErr
	}
	return nil
}
func (s Storage) read(k string, max int64) ([]byte, error) {
	r, e := s.get(k)
	if e != nil {
		return nil, e
	}
	defer r.Close()
	b, e := io.ReadAll(io.LimitReader(r, max+1))
	if e != nil || int64(len(b)) > max {
		return nil, storageErr
	}
	return b, nil
}
func (s Storage) matches(key, digest string, size int64) bool {
	r, e := s.get(key)
	if e != nil {
		return false
	}
	defer r.Close()
	h := sha256.New()
	n, e := io.Copy(h, io.LimitReader(r, size+1))
	return e == nil && n == size && hex.EncodeToString(h.Sum(nil)) == digest
}
func (s Storage) test(prefix string) error {
	k := prefix + "probe/" + random()
	b := []byte(random())
	if _, err := s.client(); err != nil {
		return err
	}
	if e := s.put(k, bytes.NewReader(b)); e != nil {
		return errors.New("COS 写入测试失败，请核对密钥、存储桶、地域、网络和写入权限")
	}
	got, e := s.read(k, 256)
	if s.del(k) != nil {
		return errors.New("COS 删除测试失败，请检查目录删除权限并清理 probe/ 测试文件")
	}
	if e != nil || !bytes.Equal(got, b) {
		return errors.New("COS 读取测试失败，请检查目录读取权限")
	}
	return nil
}
