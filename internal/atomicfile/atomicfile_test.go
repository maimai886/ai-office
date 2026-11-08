package atomicfile

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// fakeRename 讓改名前 fails 次失敗，回傳呼叫次數與等待次數。
func fakeRename(t *testing.T, fails int) (calls, waits *int) {
	t.Helper()
	oldRename, oldSleep := rename, sleep
	c, w := 0, 0
	rename = func(a, b string) error {
		c++
		if c <= fails {
			return errors.New("Access is denied.")
		}
		return os.Rename(a, b)
	}
	sleep = func(time.Duration) { w++ }
	t.Cleanup(func() { rename, sleep = oldRename, oldSleep })
	return &c, &w
}

func TestWrite改名失敗會重試到成功(t *testing.T) {
	calls, waits := fakeRename(t, 3)
	p := filepath.Join(t.TempDir(), "a.md")
	if err := Write(p, []byte("內容"), 0o644); err != nil {
		t.Fatal(err)
	}
	if *calls != 4 || *waits != 3 {
		t.Errorf("calls=%d waits=%d", *calls, *waits)
	}
	if b, _ := os.ReadFile(p); string(b) != "內容" {
		t.Errorf("內容錯: %q", b)
	}
}

func TestWrite一直失敗最多十次並清掉暫存檔(t *testing.T) {
	calls, _ := fakeRename(t, 100)
	dir := t.TempDir()
	if err := Write(filepath.Join(dir, "a.md"), []byte("x"), 0o644); err == nil {
		t.Fatal("應回傳錯誤")
	}
	if *calls != 10 {
		t.Errorf("calls=%d", *calls)
	}
	if left, _ := os.ReadDir(dir); len(left) != 0 {
		t.Errorf("暫存檔沒清掉: %v", left)
	}
}

func TestWrite權限照指定(t *testing.T) {
	p := filepath.Join(t.TempDir(), "a.md")
	if err := Write(p, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	fi, _ := os.Stat(p)
	if fi.Mode().Perm() != 0o644 && os.PathSeparator == '/' {
		t.Errorf("權限 %v", fi.Mode().Perm())
	}
}

func TestRename重試(t *testing.T) {
	calls, _ := fakeRename(t, 2)
	dir := t.TempDir()
	a, b := filepath.Join(dir, "a"), filepath.Join(dir, "b")
	os.WriteFile(a, []byte("x"), 0o644)
	if err := Rename(a, b); err != nil || *calls != 3 {
		t.Errorf("err=%v calls=%d", err, *calls)
	}
}
