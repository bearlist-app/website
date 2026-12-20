package main

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"strings"
)

type cosKeys struct {
	SecretID  string `json:"SecretId"`
	SecretKey string
}

type storageInput struct {
	Storage
	cosKeys
}

const credentialSlot = "cos-credentials-v1"

var credentialErr = errors.New("无法读取已保存的 COS 密钥，请核对服务端加密密钥或重新填写两项凭证")

func keyCipher() (cipher.AEAD, error) {
	root := os.Getenv("SITE_BACKUP_KEY")
	if len(root) < 32 {
		return nil, keyErr
	}
	key, err := hkdf.Key(sha256.New, []byte(root), nil, "bearlist/website/"+credentialSlot, 32)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCMWithRandomNonce(block)
}

func (k cosKeys) seal() (string, error) {
	c, err := keyCipher()
	if err != nil {
		return "", err
	}
	raw := c.Seal(nil, nil, []byte(enc(k)), []byte(credentialSlot))
	return base64.StdEncoding.EncodeToString(raw), nil
}

func (s Storage) keys() (cosKeys, error) {
	var k cosKeys
	c, err := keyCipher()
	if err != nil {
		return k, err
	}
	b, err := base64.StdEncoding.DecodeString(s.sealed)
	if err != nil {
		return k, credentialErr
	}
	raw, err := c.Open(nil, nil, b, []byte(credentialSlot))
	if err != nil || json.Unmarshal(raw, &k) != nil || k.SecretID == "" || k.SecretKey == "" {
		return cosKeys{}, credentialErr
	}
	return k, nil
}

// Attach the current encrypted credential at use time, including for old releases
// and snapshots. No secrets or ciphertext are copied into their JSON records.
func (a *App) access(s Storage) Storage {
	if s.Mode == "managed" {
		a.get(credentialSlot, &s.sealed)
	}
	return s
}

func (a *App) configureStorage(r *http.Request, save bool) error {
	var input storageInput
	if decode(r, &input) != nil {
		return bad
	}
	s := input.Storage
	s.Bucket = strings.TrimSpace(s.Bucket)
	s.Region = strings.TrimSpace(s.Region)
	s.Prefix = strings.TrimSpace(s.Prefix)
	if !s.valid() {
		return errors.New("请检查完整存储桶名称、地域和以 / 结尾的存储目录，不能使用 backups/")
	}
	old := a.storage()
	k := input.cosKeys
	k.SecretID = strings.TrimSpace(k.SecretID)
	k.SecretKey = strings.TrimSpace(k.SecretKey)
	switch s.Mode {
	case "managed":
		if k == (cosKeys{}) && old.Mode == "managed" {
			s.sealed = old.sealed
		} else {
			if len(k.SecretID) < 8 || len(k.SecretID) > 128 || len(k.SecretKey) < 8 || len(k.SecretKey) > 256 || strings.ContainsAny(k.SecretID+k.SecretKey, " \r\n\t") {
				return errors.New("请同时填写有效的 SecretId 和 SecretKey，密钥中不能有空格或换行")
			}
			var err error
			s.sealed, err = k.seal()
			if err != nil {
				return err
			}
		}
	case "role", "env":
		if k != (cosKeys{}) {
			return bad
		}
	default:
		return bad
	}
	p := a.plan()
	if save && p.On && (old.Bucket != s.Bucket || old.Region != s.Region || old.Prefix != s.Prefix) {
		return errors.New("更改存储位置前请暂停自动备份，并确认原存储仍可访问")
	}
	if err := s.test(s.Prefix); err != nil {
		return err
	}
	if p.On && old.Bucket == s.Bucket && old.Region == s.Region && old.Prefix == s.Prefix {
		backup := s
		if p.Bucket != "" {
			backup.Bucket = p.Bucket
			backup.Region = p.Region
		}
		if err := backup.test(backups); err != nil {
			return errors.New("备份目录测试失败，请检查 backups/website/ 读写和删除权限")
		}
	}
	if !save {
		return nil
	}
	if !a.authorized(r) {
		return bad
	}
	args := []any{"storage", s}
	if s.Mode == "managed" {
		args = append(args, credentialSlot, s.sealed)
	}
	a.set("启用 COS "+s.Bucket+" · "+s.Mode, args...)
	return nil
}
