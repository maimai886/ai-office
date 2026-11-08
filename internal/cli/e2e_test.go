package cli

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/maimai886/ai-office/internal/board"
	"github.com/maimai886/ai-office/internal/chat"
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

// e2eCollab 準備一間用假成員的公司，引擎帶 session_args 和 resume_args，回傳公司資料夾和劇本資料夾。
func e2eCollab(t *testing.T, roles ...string) (*company.Company, string) {
	dir := newCompany(t)
	script := testutil.FakeEngine(t)
	co, _ := company.Open(dir)
	co.Cfg.Engines["fake"] = config.Engine{
		Edit: []string{script}, Readonly: []string{script}, PromptVia: "stdin",
		SessionArgs: []string{"--session-id", "{session}"}, ResumeArgs: []string{"--resume", "{session}"},
	}
	co.Cfg.DefaultEngine = "fake"
	co.SaveConfig()
	fake := t.TempDir()
	t.Setenv("FAKE_DIR", fake)
	run(t, "", "project", "add", t.TempDir(), "--name", "shop")
	hire(t, dir, roles...)
	return co, fake
}

// startRun 在背景跑 office run，回傳停止函式。
func startRun(t *testing.T) (stop func()) {
	TickEvery = 100 * time.Millisecond
	ctx, cancel := context.WithCancel(context.Background())
	baseContext = func() context.Context { return ctx }
	finished := make(chan struct{})
	go func() {
		run(t, "", "run", "--no-web")
		close(finished)
	}()
	return func() {
		cancel()
		<-finished
		baseContext = context.Background
		TickEvery = 2 * time.Second
	}
}

func waitFor(t *testing.T, what string, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		if ok() {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatalf("等不到：%s", what)
}

func fakeCalls(fake, key string) []string {
	data, _ := os.ReadFile(filepath.Join(fake, "calls.log"))
	var out []string
	for _, line := range strings.Split(string(data), "\n") {
		if strings.Contains(line, `"key":"`+key+`"`) {
			out = append(out, line)
		}
	}
	return out
}

// 情境 1：工程師發問，設計師回答，工程師接續完成，審查員通過。
func TestE2EAskAndResume(t *testing.T) {
	co, fake := e2eCollab(t, "engineer", "designer", "reviewer")
	write := func(id, s string) { os.WriteFile(filepath.Join(fake, id), []byte(s), 0o644) }
	write("T0001.1", "===OFFICE-REPORT===\nresult: asking\nsummary: 要問人\n===ASK===\nto: designer\n按鈕要什麼顏色？\n===END===\n")
	write("T0002", "===OFFICE-REPORT===\nresult: done\nsummary: 用品牌藍\n---\n用品牌藍\n===END===\n")
	write("T0001.2", "===OFFICE-REPORT===\nresult: done\nsummary: 做完了\n---\n用品牌藍做完了\n===END===\n")
	write("default", "===OFFICE-REPORT===\nresult: done\nsummary: 沒問題\nissues: 0\n---\n通過\n===END===\n")
	run(t, "做登入頁", "task", "add", "--project", "shop", "--role", "engineer", "--then", "reviewer", "--title", "登入頁", "--body-file", "-")

	stop := startRun(t)
	defer stop()
	waitFor(t, "審查員完成", func() bool {
		tasks, _ := board.LoadAll(co.Board())
		for _, task := range tasks {
			if task.Role == "reviewer" && task.Status == board.Done {
				return true
			}
		}
		return false
	})
	stop()

	calls := fakeCalls(fake, "T0001")
	if len(calls) != 2 {
		t.Fatalf("工程師應該被叫兩次: %v", calls)
	}
	m := regexp.MustCompile(`"--session-id","([^"]+)"`).FindStringSubmatch(calls[0])
	if m == nil || !strings.Contains(calls[1], `"--resume","`+m[1]+`"`) {
		t.Fatalf("第二次要用 --resume 接續第一次的 session：\n%s\n%s", calls[0], calls[1])
	}
	o, _, _ := run(t, "", "chat", "--tail", "20")
	if !strings.Contains(o, "按鈕要什麼顏色") || !strings.Contains(o, "用品牌藍") {
		t.Fatalf("聊天室要有問和答:\n%s", o)
	}
	t1, _ := board.Load(co.Board(), "T0001")
	if t1.Status != board.Done {
		t.Fatalf("工程師的任務應該完成: %+v", t1)
	}
}

// 情境 2：老闆 @ 工程師，工程師回覆 @ 設計師，同一串到上限就被擋下。
func TestE2EChatMentionCap(t *testing.T) {
	co, fake := e2eCollab(t, "engineer", "designer")
	co.Cfg.Chat.ThreadMax = 2
	co.SaveConfig()
	// 游標從頭讀，這樣啟動前送的訊息也會處理。
	os.MkdirAll(co.Log(), 0o755)
	os.WriteFile(filepath.Join(co.Log(), "chat-seen.txt"), []byte("00010101-0000\n"), 0o644)
	// 每個聊天回覆都同時 @ 兩邊，自己會被略過，所以只剩對方被叫到。
	os.WriteFile(filepath.Join(fake, "default"), []byte("===OFFICE-CHAT===\n@engineer @designer 我看過了\n===END===\n"), 0o644)
	run(t, "", "chat", "@engineer 按鈕顏色用哪個？")

	stop := startRun(t)
	defer stop()
	waitFor(t, "上限系統訊息", func() bool {
		msgs, _ := chat.Recent(co.Chat(), 50)
		for _, m := range msgs {
			if m.Kind == chat.KindSystem && strings.Contains(m.Text, "這串對話已達 2 次上限") {
				return true
			}
		}
		return false
	})
	time.Sleep(500 * time.Millisecond)
	stop()

	tasks, _ := board.LoadAll(co.Board())
	var who []string
	for _, task := range tasks {
		if task.Kind == board.KindChatReply {
			who = append(who, task.Role)
		}
	}
	if len(who) != 2 || who[0] != "engineer" || who[1] != "designer" {
		t.Fatalf("應該只有工程師和設計師各回一次: %v", who)
	}
	o, _, _ := run(t, "", "chat", "--tail", "20")
	if !strings.Contains(o, "老闆：@engineer") || !strings.Contains(o, "· ") {
		t.Fatalf("聊天室輸出不對:\n%s", o)
	}
}
