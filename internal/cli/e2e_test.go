package cli

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/maimai886/ai-office/internal/board"
	"github.com/maimai886/ai-office/internal/company"
	"github.com/maimai886/ai-office/internal/config"
	"github.com/maimai886/ai-office/internal/testutil"
)

// 從建公司到成員自動接力完成，全程用假成員，不花 AI 用量。
func TestEndToEnd(t *testing.T) {
	dir := newCompany(t)
	script := testutil.FakeEngine(t)
	co, _ := company.Open(dir)
	co.Cfg.Engines["fake"] = config.Engine{Edit: []string{script}, Readonly: []string{script}, PromptVia: "stdin"}
	co.Cfg.DefaultEngine = "fake"
	co.SaveConfig()
	fake := t.TempDir()
	t.Setenv("FAKE_DIR", fake)

	run(t, "", "project", "add", t.TempDir(), "--name", "shop")
	run(t, "", "project", "add", t.TempDir(), "--name", "wedding")
	hire(t, dir, "engineer", "reviewer", "writer", "editor")
	run(t, "做忘記密碼", "task", "add", "--project", "shop", "--workflow", "code-change", "--title", "忘記密碼", "--body-file", "-")
	run(t, "寫邀請信", "task", "add", "--project", "wedding", "--workflow", "writing", "--title", "邀請信", "--body-file", "-")

	write := func(id, s string) { os.WriteFile(filepath.Join(fake, id), []byte(s), 0o644) }
	write("T0001", "===OFFICE-REPORT===\nresult: done\nsummary: 第一版\n---\n改好了\n===END===")
	write("T0002", "===OFFICE-REPORT===\nresult: done\nsummary: 初稿\n---\n寫好了\n===END===")
	write("default", "===OFFICE-REPORT===\nresult: done\nsummary: 沒問題\nissues: 0\n---\n通過\n===END===")

	TickEvery = 100 * time.Millisecond
	ctx, cancel := context.WithCancel(context.Background())
	baseContext = func() context.Context { return ctx }
	defer func() { baseContext = context.Background; TickEvery = 2 * time.Second }()
	finished := make(chan struct{})
	go func() {
		run(t, "", "run", "--no-web")
		close(finished)
	}()

	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		tasks, _ := board.LoadAll(filepath.Join(dir, "board"))
		shopDone := false
		weddingWaiting := false
		for _, task := range tasks {
			if task.ID == "T0001" && task.Status == board.Done {
				shopDone = true
			}
			if task.Project == "wedding" && task.Role == "editor" && task.Status == board.NeedsBoss {
				weddingWaiting = true
			}
		}
		if shopDone && weddingWaiting {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	o, _, _ := run(t, "", "status")
	cancel()
	<-finished
	if !strings.Contains(o, "wedding") || !strings.Contains(o, "待決策") {
		t.Fatalf("寫信那串應該停在待使用者確認:\n%s", o)
	}
	t1, _ := board.Load(filepath.Join(dir, "board"), "T0001")
	if t1.Status != board.Done || !strings.Contains(t1.Discussion, "流程完成") {
		t.Fatalf("程式那串應該完成: %+v", t1)
	}
	if _, err := os.Stat(filepath.Join(dir, ".office.lock")); err == nil {
		t.Fatal("停止後要拿掉鎖檔")
	}
}

func TestWindowsArgWarnings(t *testing.T) {
	es := map[string]config.Engine{"cursor": {PromptVia: "arg"}, "claude": {PromptVia: "stdin"}}
	w := windowsArgWarnings("windows", es)
	if len(w) != 1 || w[0] != "⚠ cursor 在 Windows 用命令列傳 prompt，超過 8000 字會失敗，建議改用其他 AI" {
		t.Fatalf("%v", w)
	}
	if len(windowsArgWarnings("linux", es)) != 0 {
		t.Fatal("非 Windows 不警告")
	}
}
