// Package secrets 讀寫放在 dir 底下的 secrets.json，並確保它不會被 git 追蹤。
package secrets

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

const fileName = "secrets.json"

type Telegram struct {
	Token   string `json:"token"`
	ChatID  int64  `json:"chat_id"`
	UserID  int64  `json:"user_id"`
	BotName string `json:"bot_name"`
	// UserName 是綁定帳號的顯示名稱：有 username 用 username，沒有就用名字
	UserName string `json:"user_name,omitempty"`
}

type Secrets struct {
	Telegram Telegram `json:"telegram"`
}

// Load 讀取 secrets.json，檔案不存在時回傳空結構。
func Load(dir string) (*Secrets, error) {
	b, err := os.ReadFile(filepath.Join(dir, fileName))
	if errors.Is(err, os.ErrNotExist) {
		return &Secrets{}, nil
	}
	if err != nil {
		return nil, err
	}
	s := &Secrets{}
	if err := json.Unmarshal(b, s); err != nil {
		return nil, err
	}
	return s, nil
}

// Save 先寫暫存檔再改名，非 Windows 下權限設為 0600，並確保 .gitignore 有 secrets.json。
func Save(dir string, s *Secrets) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".secrets-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(b); err != nil {
		tmp.Close()
		os.Remove(tmpName)
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmpName)
		return err
	}
	if err := os.Rename(tmpName, filepath.Join(dir, fileName)); err != nil {
		os.Remove(tmpName)
		return err
	}
	if runtime.GOOS != "windows" {
		if err := os.Chmod(filepath.Join(dir, fileName), 0o600); err != nil {
			return err
		}
	}
	return ensureIgnored(dir)
}

func ensureIgnored(dir string) error {
	path := filepath.Join(dir, ".gitignore")
	b, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	for _, line := range strings.Split(string(b), "\n") {
		if strings.TrimSpace(line) == fileName {
			return nil
		}
	}
	add := fileName + "\n"
	if len(b) > 0 && b[len(b)-1] != '\n' {
		add = "\n" + add
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	if _, err := f.WriteString(add); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// Mask 只留末 4 碼，其餘以星號取代。
func Mask(token string) string {
	if token == "" {
		return ""
	}
	r := []rune(token)
	if len(r) <= 4 {
		return "****"
	}
	return "****" + string(r[len(r)-4:])
}
