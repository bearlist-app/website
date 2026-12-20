package main

import (
	"bearlist/website/internal/pub"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

func (a *App) stageFile(id string) string {
	return filepath.Join(a.dir, "uploads", pub.Hash([]byte(id))+".part")
}

func (a *App) clearStaged(files []pub.Upload) {
	for _, f := range files {
		_ = os.Remove(a.stageFile(f.ID))
	}
}

func (a *App) expireUploads() {
	a.write.Lock()
	defer a.write.Unlock()
	paths, _ := filepath.Glob(filepath.Join(a.dir, "uploads", "*.part"))
	for _, path := range paths {
		if st, err := os.Stat(path); err == nil && time.Since(st.ModTime()) > time.Hour {
			_ = os.Remove(path)
		}
	}
}

// The release handler has authenticated the token and holds the task write lock.
// Accept sequential chunks. A retry can safely overwrite its own offset.
func (a *App) receiveChunk(r *http.Request, token Token) (any, error) {
	var part pub.Chunk
	var job Task
	if decode(r, &part) != nil || len(part.Data) == 0 || len(part.Data) > pub.ChunkSize ||
		!a.get("task:"+part.ID, &job) || job.Owner != token.ID || job.State != "uploading" ||
		job.UploadMode != pub.UploadMode || time.Now().Unix()-job.Created > 3600 {
		return nil, bad
	}
	for _, f := range job.Files {
		if part.File != f.ID || f.Item.Platform == "ios" {
			continue
		}
		if token.Scope != "*" && token.Scope != f.Item.Platform {
			return nil, bad
		}
		validSize := func(size int64) bool {
			return part.Offset%size == 0 && int64(len(part.Data)) == min(size, f.Item.Size-part.Offset)
		}
		if part.Offset < 0 || part.Offset >= f.Item.Size || !(validSize(pub.ChunkSize) || job.SmallChunks && validSize(pub.SmallChunk)) {
			return nil, bad
		}
		path := a.stageFile(f.ID)
		if os.MkdirAll(filepath.Dir(path), 0700) != nil {
			return nil, errors.New("官网暂存目录不可用")
		}
		file, e := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0600)
		if e != nil {
			return nil, errors.New("官网暂存文件不可写")
		}
		defer file.Close()
		st, e := file.Stat()
		if e != nil || st.Size() < part.Offset {
			return nil, errors.New("分片顺序不正确")
		}
		if _, e = file.WriteAt(part.Data, part.Offset); e != nil || file.Sync() != nil {
			return nil, errors.New("官网写入分片失败")
		}
		return map[string]int64{"next": part.Offset + int64(len(part.Data))}, nil
	}
	return nil, bad
}
