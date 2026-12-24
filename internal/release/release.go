// Package release defines the signed desktop installer manifest.
package release

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"strconv"
	"strings"
)

const WindowsMSIX = "windows-amd64-msix"

const MaxSize = 256 << 20

type Manifest struct {
	Version, Platform, SHA256 string
	Signature                 []byte
	UnsignedMSIX              bool `json:",omitempty"`
}

var version = regexp.MustCompile("^(0|[1-9][0-9]{0,5})[.](0|[1-9][0-9]{0,5})[.](0|[1-9][0-9]{0,5})$")
var platform = regexp.MustCompile("^(windows|linux|darwin)-(amd64|arm64)$")
var digest = regexp.MustCompile("^[a-f0-9]{64}$")

func (m Manifest) Filename() string {
	if m.UnsignedMSIX && m.Platform != WindowsMSIX {
		return ""
	}
	if m.Platform == WindowsMSIX && version.MatchString(m.Version) {
		return "BearList-" + m.Version + "-windows-amd64.msix"
	}
	if !platform.MatchString(m.Platform) || !version.MatchString(m.Version) {
		return ""
	}
	os, _, _ := strings.Cut(m.Platform, "-")
	ext := map[string]string{"windows": ".msi", "linux": ".deb", "darwin": ".pkg"}[os]
	return "BearList-" + m.Version + "-" + strings.Replace(m.Platform, "darwin", "macos", 1) + ext
}

func (m Manifest) message() []byte {
	message := "BearList-v1\n" + m.Filename() + "\n" + m.SHA256
	if m.UnsignedMSIX {
		message += "\nunsigned-msix"
	}
	return []byte(message)
}

func (m *Manifest) Sign(key ed25519.PrivateKey) error {
	if m.Filename() == "" || !digest.MatchString(m.SHA256) || len(key) != ed25519.PrivateKeySize {
		return errors.New("发布参数无效")
	}
	m.Signature = ed25519.Sign(key, m.message())
	return nil
}

func (m Manifest) Verify(key ed25519.PublicKey, target string) bool {
	return m.Platform == target && m.Filename() != "" && digest.MatchString(m.SHA256) && len(key) == ed25519.PublicKeySize && ed25519.Verify(key, m.message(), m.Signature)
}

func (m Manifest) NewerThan(current string) bool {
	if !version.MatchString(current) || !version.MatchString(m.Version) {
		return false
	}
	parts := strings.Split(current, ".")
	for i, s := range strings.Split(m.Version, ".") {
		a, _ := strconv.Atoi(s)
		b, _ := strconv.Atoi(parts[i])
		if a != b {
			return a > b
		}
	}
	return false
}

func Hash(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, io.LimitReader(f, MaxSize+1))
	if err != nil {
		return "", err
	}
	if n == 0 || n > MaxSize {
		return "", fmt.Errorf("安装包大小超出范围")
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
