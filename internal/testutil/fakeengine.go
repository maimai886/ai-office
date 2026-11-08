// Package testutil 放測試共用的小工具。
package testutil

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"
	"testing"
)

var (
	once     sync.Once
	bin      string
	buildErr error
)

// FakeEngine 回傳編好的假引擎執行檔路徑，每個測試程序只編一次。
func FakeEngine(t *testing.T) string {
	t.Helper()
	once.Do(func() {
		dir, err := os.MkdirTemp("", "fakeengine")
		if err != nil {
			buildErr = err
			return
		}
		name := "fakeengine"
		if runtime.GOOS == "windows" {
			name += ".exe"
		}
		bin = filepath.Join(dir, name)
		_, file, _, _ := runtime.Caller(0)
		src := filepath.Join(filepath.Dir(file), "..", "..", "testdata", "fakeengine")
		out, err := exec.Command("go", "build", "-o", bin, src).CombinedOutput()
		if err != nil {
			buildErr = &buildFail{string(out)}
		}
	})
	if buildErr != nil {
		t.Fatal(buildErr)
	}
	return bin
}

type buildFail struct{ out string }

func (b *buildFail) Error() string { return "編譯假引擎失敗：" + b.out }
