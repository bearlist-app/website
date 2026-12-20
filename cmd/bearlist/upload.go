package main

import (
	"bearlist/website/internal/pub"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Send only to the configured website. Refuse any external file upload URL.
func uploadBatch(job pub.Job, dir string) error {
	files := job.Files
	size := pub.ChunkSize
	if job.SmallChunks {
		size = pub.SmallChunk
	}
	var wg sync.WaitGroup
	errs := make([]error, len(files))
	for _, f := range files {
		if f.URL == "" && f.Item.Platform == "ios" {
			continue
		}
		if f.URL != "" || f.Item.Name != f.Item.Filename() || !pub.Target.MatchString(f.Item.Platform) || filepath.Base(f.Item.Name) != f.Item.Name || f.Item.Size <= 0 {
			return errors.New("上传地址或文件名不正确")
		}
		st, e := os.Stat(filepath.Join(dir, f.Item.Name))
		if e != nil || st.Size() != f.Item.Size {
			return errors.New("上传前文件大小不符")
		}
	}
	for i, f := range files {
		if f.Item.Platform == "ios" {
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			// Separate connections prevent a stalled stream from blocking other platforms.
			c := client
			transport := http.DefaultTransport.(*http.Transport).Clone()
			// Keep the cloned TLS ALPN list and supported HTTP versions in sync.
			// Each platform already has its own connection pool.
			defer transport.CloseIdleConnections()
			c.Transport = transport
			errs[i] = uploadFile(job.ID, f, dir, c, time.Sleep, size)
		}()
	}
	wg.Wait()
	return errors.Join(errs...)
}

func uploadFile(task string, f pub.Upload, dir string, c http.Client, sleep func(time.Duration), size int) error {
	base := strings.TrimRight(os.Getenv("BEAR_RELEASE_URL"), "/")
	token := os.Getenv("BEAR_RELEASE_TOKEN")
	if !safe(base) || token == "" || f.URL != "" {
		return errors.New("仅允许通过官网上传")
	}
	file, e := os.Open(filepath.Join(dir, f.Item.Name))
	if e != nil {
		return e
	}
	defer file.Close()
	c.Timeout = 75 * time.Second
	buf := make([]byte, size)
	fmt.Println(f.Item.Platform, "开始向官网上传", f.Item.Size)
	for offset := int64(0); offset < f.Item.Size; {
		n := min(int64(len(buf)), f.Item.Size-offset)
		if _, e = io.ReadFull(file, buf[:n]); e != nil {
			return e
		}
		raw, e := json.Marshal(pub.Chunk{ID: task, File: f.ID, Offset: offset, Data: buf[:n]})
		if e != nil {
			return e
		}
		for attempt := 0; ; attempt++ {
			req, e := http.NewRequest("POST", base+"/upload", bytes.NewReader(raw))
			if e != nil {
				return errors.New("官网发布地址无效")
			}
			req.Header.Set("Authorization", "Bearer "+token)
			req.Header.Set("Content-Type", "application/json")
			res, e := c.Do(req)
			reason := "网络传输失败"
			if e == nil {
				var ack struct{ Next int64 }
				decodeErr := json.NewDecoder(io.LimitReader(res.Body, 1024)).Decode(&ack)
				res.Body.Close()
				if res.StatusCode == 200 && decodeErr == nil && ack.Next == offset+n {
					break
				}
				reason = fmt.Sprintf("官网 HTTP %d 或确认偏移异常", res.StatusCode)
				if res.StatusCode < 500 && res.StatusCode != 408 && res.StatusCode != 429 {
					return errors.New(reason)
				}
			}
			if os.IsTimeout(e) {
				reason = "官网请求超时"
			}
			if attempt >= 2 {
				return fmt.Errorf("%s 分片 %d 上传失败，%s", f.Item.Platform, offset, reason)
			}
			fmt.Println(f.Item.Platform, "重试分片", offset, reason)
			sleep(time.Duration(attempt+1) * time.Second)
		}
		offset += n
		if offset == n || offset%(1<<20) == 0 {
			fmt.Println(f.Item.Platform, "官网已确认字节", offset)
		}
	}
	fmt.Println(f.Item.Platform, "官网已接收")
	return nil
}
