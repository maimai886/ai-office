package secrets

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestLoad不存在回空結構(t *testing.T) {
	s, err := Load(t.TempDir())
	if err != nil || s == nil || s.Telegram.Token != "" {
		t.Fatalf("s=%v err=%v", s, err)
	}
}

func TestSave後Load一致且權限正確(t *testing.T) {
	dir := t.TempDir()
	in := &Secrets{Telegram: Telegram{Token: "123:abc", ChatID: 5, UserID: 6, BotName: "bot"}}
	if err := Save(dir, in); err != nil {
		t.Fatal(err)
	}
	out, err := Load(dir)
	if err != nil || out.Telegram != in.Telegram {
		t.Fatalf("out=%v err=%v", out, err)
	}
	if runtime.GOOS != "windows" {
		fi, _ := os.Stat(filepath.Join(dir, "secrets.json"))
		if fi.Mode().Perm() != 0o600 {
			t.Fatalf("權限 %v", fi.Mode().Perm())
		}
	}
}

func TestSave建立gitignore並保留內容(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, ".gitignore"), []byte("data/"), 0o644)
	if err := Save(dir, &Secrets{}); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(dir, ".gitignore"))
	if string(b) != "data/\nsecrets.json\n" {
		t.Fatalf("內容 %q", b)
	}
}

func TestSave已有那行不重複(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, ".gitignore"), []byte("a\n  secrets.json  \n"), 0o644)
	Save(dir, &Secrets{})
	Save(dir, &Secrets{})
	b, _ := os.ReadFile(filepath.Join(dir, ".gitignore"))
	if strings.Count(string(b), "secrets.json") != 1 {
		t.Fatalf("內容 %q", b)
	}
}

func TestMask(t *testing.T) {
	if Mask("123:abcdwxyz") != "****wxyz" {
		t.Fatal(Mask("123:abcdwxyz"))
	}
	if Mask("ab") != "****" || Mask("") != "" {
		t.Fatal("短字串")
	}
}
