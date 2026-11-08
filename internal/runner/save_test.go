package runner

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/maimai886/ai-office/internal/board"
	"github.com/maimai886/ai-office/internal/config"
	"github.com/maimai886/ai-office/internal/events"
)

func TestSave失敗記成事件(t *testing.T) {
	if runtime.GOOS == "windows" || os.Getuid() == 0 {
		t.Skip("要靠唯讀資料夾讓存檔失敗")
	}
	e := setup(t)
	task := &board.Task{Title: "x", Project: "shop", Role: "engineer"}
	e.add(t, task)
	os.Chmod(e.c.Board(), 0o555)
	defer os.Chmod(e.c.Board(), 0o755)
	e.r.save(task)
	found := false
	for _, ev := range events.Recent(e.c.Log(), 20) {
		if ev.Kind == "save-error" && ev.Task == task.ID && strings.Contains(ev.Text, "無法存任務") {
			found = true
		}
	}
	if !found {
		t.Errorf("存檔失敗應記成 save-error 事件: %+v", events.Recent(e.c.Log(), 20))
	}
}

// 排程器裡每一次存任務都要經過會記錯誤的 save，不直接呼叫 board.Save。
func Test排程器不直接呼叫boardSave(t *testing.T) {
	files, _ := filepath.Glob("*.go")
	n := 0
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		data, _ := os.ReadFile(f)
		for i, line := range strings.Split(string(data), "\n") {
			if strings.Contains(line, "board.Save(") {
				n++
				if f != "save.go" {
					t.Errorf("%s:%d 直接呼叫 board.Save，存檔失敗會沒人知道", f, i+1)
				}
			}
		}
	}
	if n != 1 {
		t.Errorf("board.Save 應只在 save.go 出現一次，實際 %d 次", n)
	}
}

func TestTick跳過還在跑的待派任務(t *testing.T) {
	e := setup(t)
	e.script("default", done("好"))
	e.add(t, &board.Task{Title: "x", Project: "shop", Role: "engineer"})
	// 模擬上次開工時存成「進行中」失敗，任務檔還是待派，但其實已經在跑
	e.r.running["T0001"] = &RunInfo{TaskID: "T0001", Project: "別的專案"}
	checked := 0
	e.r.Available = func(config.Engine) bool { checked++; return true }
	e.r.Tick(context.Background())
	e.r.Wait()
	if checked != 0 {
		t.Errorf("還在跑的任務不該再派一次，Available 被呼叫 %d 次", checked)
	}
	if calls := e.calls(t, "T0001"); len(calls) != 0 {
		t.Errorf("不該又啟動 AI: %+v", calls)
	}
}

// Tick 讀任務清單時要已經拿著鎖，不然 finish 剛存的結果會被舊清單蓋掉。
func TestTick讀清單時已拿著鎖(t *testing.T) {
	e := setup(t)
	held := false
	tickLoadedHook = func(r *Runner) {
		if r.mu.TryLock() {
			r.mu.Unlock()
		} else {
			held = true
		}
	}
	defer func() { tickLoadedHook = nil }()
	e.r.Tick(context.Background())
	if !held {
		t.Error("讀任務清單時應該已經拿著鎖")
	}
}
