package runner

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/maimai886/ai-office/internal/board"
	"github.com/maimai886/ai-office/internal/chat"
	"github.com/maimai886/ai-office/internal/roster"
)

func chatOut(text string) string { return "===OFFICE-CHAT===\n" + text + "\n===END===\n" }

// boss 讓老闆說一句話，回傳這則訊息。
func (e *env) boss(t *testing.T, text string) chat.Message {
	t.Helper()
	before := e.allChat(t)
	e.r.Say("boss", text, "", "", chat.KindChat)
	after := e.allChat(t)
	if len(after) != len(before)+1 {
		t.Fatalf("老闆的話沒寫進聊天室: %+v", after)
	}
	return after[len(after)-1]
}

func chatReplies(tasks []*board.Task) []*board.Task {
	var out []*board.Task
	for _, t := range tasks {
		if t.Kind == board.KindChatReply {
			out = append(out, t)
		}
	}
	return out
}

func systemTexts(msgs []chat.Message, sub string) int {
	n := 0
	for _, m := range msgs {
		if m.Kind == chat.KindSystem && strings.Contains(m.Text, sub) {
			n++
		}
	}
	return n
}

func TestChatMentionDispatch(t *testing.T) {
	e := setup(t)
	roster.Hire(e.c.Dir, "designer")
	e.tick(t) // 第一次 Tick 建立游標
	msg := e.boss(t, "@engineer 進度？")
	e.script(msg.ID, chatOut("快好了，@designer 幫看顏色"))

	tasks := e.tick(t)
	cr := chatReplies(tasks)
	if len(cr) != 1 || cr[0].Role != "engineer" || cr[0].ChatMsg != msg.ID || cr[0].Project != "" || cr[0].CreatedBy != "boss" || !strings.HasPrefix(cr[0].Title, "回覆聊天：") {
		t.Fatalf("應該開工程師的聊天回覆任務: %+v", cr)
	}
	if cr[0].Status != board.Done {
		t.Fatalf("聊天回覆應該完成: %s", status(tasks))
	}
	var reply chat.Message
	for _, m := range e.allChat(t) {
		if m.From == "engineer" && m.Kind == chat.KindChat {
			reply = m
		}
	}
	if reply.ReplyTo != msg.ID || !strings.Contains(reply.Text, "@designer 幫看顏色") {
		t.Fatalf("聊天室要有工程師回覆: %+v", e.allChat(t))
	}
	e.script(reply.ID, chatOut("用品牌藍"))
	tasks = e.tick(t)
	cr = chatReplies(tasks)
	if len(cr) != 2 || cr[1].Role != "designer" || cr[1].ChatMsg != reply.ID || cr[1].CreatedBy != "engineer" {
		t.Fatalf("下一次 Tick 應該開設計師的聊天回覆: %+v", cr)
	}
}

func TestChatThreadMax(t *testing.T) {
	e := setup(t)
	roster.Hire(e.c.Dir, "designer")
	e.c.Cfg.Chat.ThreadMax = 2
	e.c.SaveConfig()
	e.tick(t)
	msg := e.boss(t, "@engineer 按鈕顏色？")
	e.script(msg.ID, chatOut("@designer 你看呢"))
	e.tick(t) // 工程師回覆，第 1 次
	var engMsg chat.Message
	for _, m := range e.allChat(t) {
		if m.From == "engineer" {
			engMsg = m
		}
	}
	e.script(engMsg.ID, chatOut("@engineer @reviewer 用藍色"))
	e.tick(t) // 設計師回覆，第 2 次
	tasks := e.tick(t)
	if n := len(chatReplies(tasks)); n != 2 {
		t.Fatalf("同一串最多 2 次，得到 %d: %s", n, status(tasks))
	}
	e.tick(t)
	if n := systemTexts(e.allChat(t), "這串對話已達 2 次上限，等老闆開口"); n != 1 {
		t.Fatalf("上限系統訊息應該只出現一次，得到 %d", n)
	}
}

func TestChatDailyMax(t *testing.T) {
	e := setup(t)
	roster.Hire(e.c.Dir, "designer")
	e.c.Cfg.Chat.DailyMax = 1
	e.c.SaveConfig()
	e.tick(t)
	a := e.boss(t, "@engineer 第一件")
	e.script(a.ID, chatOut("好"))
	e.tick(t)
	e.boss(t, "@designer 第二件")
	tasks := e.tick(t)
	if n := len(chatReplies(tasks)); n != 1 {
		t.Fatalf("今天只能 1 次，得到 %d", n)
	}
	if systemTexts(e.allChat(t), "今天聊天次數已達 1 次上限") != 1 {
		t.Fatalf("要有今天上限的系統訊息: %+v", e.allChat(t))
	}
}

func TestChatRestartNoDuplicate(t *testing.T) {
	e := setup(t)
	e.tick(t)
	msg := e.boss(t, "@engineer 在嗎")
	e.script(msg.ID, chatOut("在"))
	e.tick(t)
	e.r = New(e.c)
	e.r.Timeout = 5 * time.Second
	tasks := e.tick(t)
	tasks = e.tick(t)
	if n := len(chatReplies(tasks)); n != 1 {
		t.Fatalf("重啟後不能重複開任務，得到 %d", n)
	}
}

// 新使用者照手冊先 office chat 再 office run，第一次啟動前寫的訊息也要處理。
func TestChatFirstRunHandlesEarlierMessages(t *testing.T) {
	e := setup(t)
	msg := e.boss(t, "@engineer 第一次 run 之前寫的話")
	e.script(msg.ID, chatOut("收到"))
	tasks := e.tick(t)
	if n := len(chatReplies(tasks)); n != 1 {
		t.Fatalf("第一次啟動要處理之前寫的訊息，得到 %d", n)
	}
	e.r = New(e.c)
	e.r.Timeout = 5 * time.Second
	if n := len(chatReplies(e.tick(t))); n != 1 {
		t.Fatalf("重啟後不能再處理一次，得到 %d", n)
	}
}

func TestChatCorruptCursorReseeds(t *testing.T) {
	e := setup(t)
	e.tick(t)
	e.boss(t, "@engineer 舊的")
	os.WriteFile(filepath.Join(e.c.Log(), "chat-seen.txt"), []byte("壞掉\n"), 0o644)
	e.r = New(e.c)
	tasks := e.tick(t)
	if n := len(chatReplies(tasks)); n != 0 {
		t.Fatalf("游標壞掉時重設、不處理舊訊息，得到 %d", n)
	}
	msg := e.boss(t, "@engineer 新的")
	e.script(msg.ID, chatOut("好"))
	if n := len(chatReplies(e.tick(t))); n != 1 {
		t.Fatalf("重設後的新訊息要處理，得到 %d", n)
	}
}

func TestQuestionNotAnswered(t *testing.T) {
	e := setup(t)
	roster.Hire(e.c.Dir, "designer")
	e.add(t, &board.Task{Title: "登入頁", Project: "shop", Role: "engineer"})
	e.script("T0001", asking("designer", "按鈕顏色？"))
	e.script("T0002", "===OFFICE-REPORT===\nresult: blocked\nsummary: 不知道\n---\n不知道\n===END===\n")
	e.tick(t)
	tasks := e.tick(t)
	if tasks[0].Status != board.NeedsBoss || !strings.Contains(tasks[0].Discussion, "designer 沒能回答") || len(tasks[0].After) != 0 {
		t.Fatalf("沒答出來原任務要待決策: %s %+v", status(tasks), tasks[0])
	}
}

// askThenBreak 讓工程師發問，再用 breakQ 弄壞問題任務，回傳之後兩次 Tick 的結果。
func askThenBreak(t *testing.T, breakQ func(e *env, q *board.Task)) (*env, []*board.Task) {
	e := setup(t)
	roster.Hire(e.c.Dir, "designer")
	e.add(t, &board.Task{Title: "登入頁", Project: "shop", Role: "engineer"})
	e.script("T0001", asking("designer", "按鈕顏色？"))
	tasks := e.tick(t)
	if tasks[0].Status != board.Waiting || len(tasks) != 2 {
		t.Fatalf("應該先等回答: %s", status(tasks))
	}
	breakQ(e, tasks[1])
	e.tick(t)
	return e, e.tick(t)
}

func checkAskerNeedsBoss(t *testing.T, e *env, tasks []*board.Task) {
	t.Helper()
	if tasks[0].Status != board.NeedsBoss || !strings.Contains(tasks[0].Discussion, "designer 沒能回答") || len(tasks[0].After) != 0 {
		t.Fatalf("問題任務結束沒答案，發問的人要待決策: %s %+v", status(tasks), tasks[0])
	}
	if n := strings.Count(tasks[0].Discussion, "沒能回答"); n != 1 {
		t.Fatalf("沒能回答只能記一次，得到 %d", n)
	}
	if n := systemTexts(e.allChat(t), "沒能回答"); n != 1 {
		t.Fatalf("系統訊息只能一次，得到 %d", n)
	}
}

func TestQuestionEngineUnavailable(t *testing.T) {
	e, tasks := askThenBreak(t, func(e *env, q *board.Task) {
		e.c.Cfg.Engines["ghost"] = e.c.Cfg.Engines["fake"]
		g := e.c.Cfg.Engines["ghost"]
		g.Edit, g.Readonly = []string{"no-such-ai-tool-xyz"}, []string{"no-such-ai-tool-xyz"}
		e.c.Cfg.Engines["ghost"] = g
		e.c.SaveConfig()
		q.Engine = "ghost"
		board.Save(e.c.Board(), q)
	})
	if tasks[1].Status != board.Blocked {
		t.Fatalf("問題任務應該受阻: %s", status(tasks))
	}
	checkAskerNeedsBoss(t, e, tasks)
}

func TestQuestionCancelled(t *testing.T) {
	e, tasks := askThenBreak(t, func(e *env, q *board.Task) {
		q.Status = board.Failed
		board.Save(e.c.Board(), q)
	})
	checkAskerNeedsBoss(t, e, tasks)
}

// 聊天回覆在空資料夾裡跑，公司資料夾裡的 secrets.json 不給唯讀的 AI 看到。
func TestChatReplyRunsInEmptyWorkDir(t *testing.T) {
	e := setup(t)
	e.tick(t)
	msg := e.boss(t, "@engineer 在嗎")
	e.script(msg.ID, chatOut("在"))
	e.script(msg.ID+".touch", "here.txt")
	e.tick(t)
	work := filepath.Join(e.c.Log(), "chat-work")
	if _, err := os.Stat(filepath.Join(work, "here.txt")); err != nil {
		t.Errorf("聊天回覆應該在 %s 執行: %v", work, err)
	}
	if _, err := os.Stat(filepath.Join(e.c.Dir, "here.txt")); err == nil {
		t.Error("聊天回覆不該在公司資料夾執行")
	}
}
