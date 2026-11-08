package engine

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/maimai886/ai-office/internal/board"
	"github.com/maimai886/ai-office/internal/chat"
	"github.com/maimai886/ai-office/internal/config"
	"github.com/maimai886/ai-office/internal/roster"
	"github.com/maimai886/ai-office/internal/testutil"
)

func TestBuildPrompt(t *testing.T) {
	role := &roster.Role{Name: "reviewer", Title: "審查員", Checks: true, Body: "你是審查員。"}
	task := &board.Task{ID: "T0002", Title: "審查", Project: "shop", Role: "reviewer", Brief: "看改動", Round: 1}
	prev := &board.Task{ID: "T0001", Role: "engineer", Report: "改了 a.go"}
	p := BuildPrompt(role, "用繁體中文回報。", task, []*board.Task{prev}, nil)
	for _, want := range []string{"你是審查員。", "用繁體中文回報。", "看改動", "T0001", "改了 a.go", "===OFFICE-REPORT===", "issues:"} {
		if !strings.Contains(p, want) {
			t.Errorf("提示缺少 %q", want)
		}
	}
	p2 := BuildPrompt(&roster.Role{Name: "writer", Body: "你是寫手。"}, "", task, nil, nil)
	if strings.Contains(p2, "issues:") {
		t.Error("不是檢查型角色不用寫 issues")
	}
}

func TestRunStdinAndArg(t *testing.T) {
	fake := t.TempDir()
	t.Setenv("FAKE_DIR", fake)
	os.WriteFile(filepath.Join(fake, "echo"), nil, 0o644)
	bin := testutil.FakeEngine(t)
	dir := t.TempDir()
	var log bytes.Buffer
	e := config.Engine{Edit: []string{bin}, PromptVia: "stdin"}
	out, err := Run(context.Background(), e, false, "# 聊天 20261108-0001\n你好", dir, &log, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "你好") || !strings.Contains(out, filepath.Base(dir)) {
		t.Fatalf("輸出不對: %q", out)
	}
	if !strings.Contains(log.String(), "$ ") || !strings.Contains(log.String(), "你好") {
		t.Fatal("指令標頭與輸出應該寫進 log")
	}
	e2 := config.Engine{Readonly: []string{bin, "說：{prompt}"}, PromptVia: "arg"}
	out, err = Run(context.Background(), e2, true, "嗨", dir, &log, nil)
	if err != nil || !strings.Contains(out, "提示：說：嗨\n") {
		t.Fatalf("%q %v", out, err)
	}
	calls, _ := os.ReadFile(filepath.Join(fake, "calls.log"))
	if !strings.Contains(string(calls), `"prompt":"說：嗨"`) {
		t.Fatalf("假引擎沒收到參數 prompt: %s", calls)
	}
}

func TestRunTimeoutKillsGroup(t *testing.T) {
	fake := t.TempDir()
	t.Setenv("FAKE_DIR", fake)
	dir := t.TempDir()
	marker := filepath.Join(dir, "child-alive")
	os.WriteFile(filepath.Join(fake, "20261108-0001.spawn"), []byte(marker), 0o644)
	e := config.Engine{Edit: []string{testutil.FakeEngine(t)}, PromptVia: "stdin"}
	ctx, cancel := context.WithTimeout(context.Background(), 800*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err := Run(ctx, e, false, "# 聊天 20261108-0001", dir, nil, nil)
	if err == nil || time.Since(start) > 3*time.Second {
		t.Fatalf("應該很快因為逾時結束: %v %v", err, time.Since(start))
	}
	time.Sleep(2500 * time.Millisecond)
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("子程式應該一起被停掉")
	}
}

func TestAvailable(t *testing.T) {
	if !Available(config.Engine{Edit: []string{testutil.FakeEngine(t)}}) || Available(config.Engine{Edit: []string{"no-such-ai-tool-xyz"}}) {
		t.Fatal("Available 判斷錯")
	}
}

func TestBuildPromptAsk(t *testing.T) {
	role := &roster.Role{Name: "engineer", Title: "工程師", Body: "你是工程師。"}
	task := &board.Task{ID: "T0001", Title: "登入頁", Project: "shop", Role: "engineer", Brief: "做登入頁", Round: 1}
	p := BuildPrompt(role, "", task, nil, []string{"designer（設計師）"})
	for _, want := range []string{"asking", "===ASK===", "to: ", "designer（設計師）", "一次只問一題"} {
		if !strings.Contains(p, want) {
			t.Errorf("提示缺少 %q", want)
		}
	}
	q := BuildQuestionPrompt(role, "", &board.Task{ID: "T0002", Title: "回答", Role: "designer", Brief: "按鈕什麼顏色？", Round: 1}, nil, "engineer", "登入頁")
	if !strings.Contains(q, "同事 engineer 在做 登入頁 時問你下面的問題，請直接回答，不要改任何檔案") || !strings.Contains(q, "按鈕什麼顏色？") {
		t.Errorf("問題提示不對: %s", q)
	}
	task.AskTo = "designer"
	r := BuildResumePrompt(role, task, "用品牌藍", nil)
	if !strings.HasPrefix(r, "# 這次的任務 T0001：登入頁（接續）") || !strings.Contains(r, "designer 回答如下") || !strings.Contains(r, "用品牌藍") || !strings.Contains(r, "===OFFICE-REPORT===") || strings.Contains(r, "做登入頁") {
		t.Errorf("接續提示不對: %s", r)
	}
}

func TestBuildChatPrompt(t *testing.T) {
	role := &roster.Role{Name: "engineer", Title: "工程師", Body: "你是工程師。"}
	thread := []chat.Message{{ID: "20261108-0001", From: "boss", Text: "@engineer 進度？"}}
	recent := []chat.Message{{ID: "20261107-0003", From: "writer", Text: "昨天的事"}}
	p := BuildChatPrompt(role, "規則一", thread, recent, []string{"designer（設計師）"})
	for _, want := range []string{"# 聊天 20261108-0001", "你是工程師。", "規則一", "@engineer 進度？", "昨天的事", "只回一段話", "===OFFICE-CHAT===", "===END===", "designer（設計師）"} {
		if !strings.Contains(p, want) {
			t.Errorf("聊天提示缺少 %q", want)
		}
	}
}

func TestRunExtraArgs(t *testing.T) {
	fake := t.TempDir()
	t.Setenv("FAKE_DIR", fake)
	dir := t.TempDir()
	e := config.Engine{Edit: []string{testutil.FakeEngine(t), "-p"}, PromptVia: "stdin"}
	if _, err := Run(context.Background(), e, false, "# 聊天 20261108-0001", dir, nil, []string{"--resume", "abc"}); err != nil {
		t.Fatal(err)
	}
	calls, _ := os.ReadFile(filepath.Join(fake, "calls.log"))
	if !strings.Contains(string(calls), `"args":["-p","--resume","abc"]`) {
		t.Fatalf("附加參數沒帶上: %s", calls)
	}
}

func TestBatchArgvBlocked(t *testing.T) {
	cases := []struct {
		goos, path string
		blocked    bool
	}{
		{"windows", `C:\Users\me\AppData\Roaming\npm\cursor-agent.cmd`, true},
		{"windows", `C:\tools\gemini.BAT`, true},
		{"windows", `C:\tools\Gemini.Cmd`, true},
		{"windows", `C:\tools\claude.exe`, false},
		{"linux", "/usr/local/bin/x.cmd", false},
		{"darwin", "/opt/x.bat", false},
	}
	for _, c := range cases {
		err := batchArgvBlocked(c.goos, c.path)
		if (err != nil) != c.blocked {
			t.Errorf("%s %s: err=%v", c.goos, c.path, err)
		}
		if err != nil && !strings.Contains(err.Error(), "標準輸入") {
			t.Errorf("錯誤訊息要說怎麼改: %v", err)
		}
	}
}
