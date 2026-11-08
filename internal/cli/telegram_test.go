package cli

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/maimai886/ai-office/internal/board"
	"github.com/maimai886/ai-office/internal/chat"
	"github.com/maimai886/ai-office/internal/company"
	"github.com/maimai886/ai-office/internal/secrets"
)

const tgTok = "123:SECRETTOKEN"

// fakeTelegram 是 cli 測試用的假 Telegram：getMe 回 office_bot，getUpdates 先回一則 /start，之後等到請求取消。
type fakeTelegram struct {
	mu      sync.Mutex
	sent    []string
	polls   int
	badAuth bool
}

func (f *fakeTelegram) start(t *testing.T) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if f.badAuth {
			w.WriteHeader(401)
			w.Write([]byte(`{"ok":false,"description":"Unauthorized"}`))
			return
		}
		var body map[string]any
		json.NewDecoder(r.Body).Decode(&body)
		switch {
		case strings.HasSuffix(r.URL.Path, "/getMe"):
			w.Write([]byte(`{"ok":true,"result":{"id":1,"username":"office_bot"}}`))
		case strings.HasSuffix(r.URL.Path, "/sendMessage"):
			f.mu.Lock()
			f.sent = append(f.sent, body["text"].(string))
			n := len(f.sent)
			f.mu.Unlock()
			fmt.Fprintf(w, `{"ok":true,"result":{"message_id":%d}}`, n)
		case strings.HasSuffix(r.URL.Path, "/getUpdates"):
			f.mu.Lock()
			f.polls++
			first := f.polls == 1
			f.mu.Unlock()
			if first {
				w.Write([]byte(`{"ok":true,"result":[{"update_id":1,"message":{"message_id":1,"from":{"id":42},"chat":{"id":7,"type":"private"},"text":"/start"}}]}`))
				return
			}
			if body["timeout"].(float64) == 0 {
				w.Write([]byte(`{"ok":true,"result":[]}`))
				return
			}
			<-r.Context().Done()
		}
	}))
	t.Cleanup(srv.Close)
	old := telegramBase
	telegramBase = srv.URL
	t.Cleanup(func() { telegramBase = old })
}

func (f *fakeTelegram) texts() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.sent...)
}

func TestTelegramSetupStatusTestUnbind(t *testing.T) {
	dir := newCompany(t)
	f := &fakeTelegram{}
	f.start(t)
	o, e, code := run(t, "", "telegram", "setup", "--token", tgTok)
	if code != 0 || !strings.Contains(o, "請用手機傳 /start 給 @office_bot") || !strings.Contains(o, "已綁定") {
		t.Fatalf("%s %s", o, e)
	}
	if strings.Contains(o+e, "SECRETTOKEN") {
		t.Fatal("不能印出完整 token")
	}
	s, _ := secrets.Load(dir)
	if s.Telegram.Token != tgTok || s.Telegram.ChatID != 7 || s.Telegram.UserID != 42 || s.Telegram.BotName != "office_bot" {
		t.Fatalf("%+v", s.Telegram)
	}

	o, _, code = run(t, "", "telegram", "status")
	for _, want := range []string{"已綁定", "@office_bot", secrets.Mask(tgTok), "important", "09:00"} {
		if code != 0 || !strings.Contains(o, want) {
			t.Fatalf("status 缺 %q：%s", want, o)
		}
	}
	if strings.Contains(o, "SECRETTOKEN") {
		t.Fatal(o)
	}

	if o, e, code := run(t, "", "telegram", "test"); code != 0 || !strings.Contains(o, "已送出") {
		t.Fatalf("%s %s", o, e)
	}
	if got := f.texts(); got[len(got)-1] != "AI 辦公室測試訊息" {
		t.Fatalf("%v", got)
	}

	if o, _, code := run(t, "", "telegram", "unbind"); code != 0 || !strings.Contains(o, "已解除綁定") {
		t.Fatal(o)
	}
	s, _ = secrets.Load(dir)
	if s.Telegram.Token != tgTok || s.Telegram.ChatID != 0 || s.Telegram.UserID != 0 {
		t.Fatalf("%+v", s.Telegram)
	}
	if o, _, _ := run(t, "", "telegram", "status"); !strings.Contains(o, "未綁定") {
		t.Fatal(o)
	}
	if _, e, code := run(t, "", "telegram", "test"); code == 0 || !strings.Contains(e, "setup") {
		t.Fatalf("未綁定要提示 setup：%s", e)
	}
}

func TestTelegramSetup互動輸入與token無效(t *testing.T) {
	dir := newCompany(t)
	f := &fakeTelegram{badAuth: true}
	f.start(t)
	o, e, code := run(t, tgTok+"\n", "telegram", "setup")
	if code == 0 || !strings.Contains(o, "BotFather") || !strings.Contains(e, "token") || strings.Contains(o+e, "SECRETTOKEN") {
		t.Fatalf("%s %s", o, e)
	}
	if s, _ := secrets.Load(dir); s.Telegram.Token != "" {
		t.Fatal("token 無效不能存")
	}
	if o, _, _ := run(t, "", "telegram", "status"); !strings.Contains(o, "尚未設定") {
		t.Fatal(o)
	}
}

func TestTaskAction與StatusText(t *testing.T) {
	dir := newCompany(t)
	co, _ := company.Open(dir)
	b := filepath.Join(dir, "board")
	hire(t, dir, "writer")
	board.Save(b, &board.Task{ID: "T0003", Title: "問題", Role: "writer", Status: board.NeedsBoss, Round: 1, Report: "要用哪個日期？"})
	out, err := TaskAction(co, "reply", "t0003", "用 12 月 1 日")
	if err != nil || !strings.Contains(out, "T0003") {
		t.Fatalf("%q %v", out, err)
	}
	if t3, _ := board.Load(b, "T0003"); t3.Status != board.Todo {
		t.Fatal(t3.Status)
	}
	if _, err := TaskAction(co, "approve", "T0003", ""); err == nil {
		t.Fatal("不是待確認不能 approve")
	}
	if _, err := TaskAction(co, "reply", "T0003", " "); err == nil {
		t.Fatal("回覆不能空白")
	}
	if _, err := TaskAction(co, "fly", "T0003", ""); err == nil {
		t.Fatal("未知動作要回錯誤")
	}
	if out, err := TaskAction(co, "cancel", "T0003", ""); err != nil || !strings.Contains(out, "已取消 T0003") {
		t.Fatalf("%q %v", out, err)
	}
	o, _, _ := run(t, "", "status")
	if StatusText(co) != o {
		t.Fatalf("StatusText 要和 office status 一樣：\n%s\n---\n%s", StatusText(co), o)
	}
}

func TestLogText截斷(t *testing.T) {
	dir := newCompany(t)
	co, _ := company.Open(dir)
	for i := 0; i < 30; i++ {
		seedRun(t, dir, fmt.Sprintf("T%04d", i+1), "engineer", "", "done", time.Now())
	}
	full := LogText(co, "", 100000)
	o, _, _ := run(t, "", "log")
	if full != strings.TrimRight(o, "\n") {
		t.Fatalf("LogText 要和 office log 一樣：\n%s\n---\n%s", full, o)
	}
	cut := LogText(co, "", 200)
	if len([]rune(cut)) > 260 || !strings.Contains(cut, "電腦") {
		t.Fatalf("要截斷並提示用電腦看：%d %s", len([]rune(cut)), cut)
	}
	if s := LogText(co, "T9999", 3500); !strings.Contains(s, "T9999") {
		t.Fatal(s)
	}
}

func TestScheduleText(t *testing.T) {
	scheduleSetup(t)
	co, _ := company.Find()
	if s := ScheduleText(co); !strings.Contains(s, "還沒有定時任務") {
		t.Fatal(s)
	}
	addSchedule(t)
	o, _, _ := run(t, "", "schedule", "list")
	if ScheduleText(co) != strings.TrimRight(o, "\n") {
		t.Fatalf("%q vs %q", ScheduleText(co), o)
	}
}

func TestRun啟動Telegram機器人(t *testing.T) {
	dir := newCompany(t)
	f := &fakeTelegram{}
	f.start(t)
	f.polls = 1 // 跳過 /start，讓長輪詢一直等
	s := &secrets.Secrets{}
	s.Telegram = secrets.Telegram{Token: tgTok, ChatID: 7, UserID: 42, BotName: "office_bot"}
	secrets.Save(dir, s)
	board.Save(filepath.Join(dir, "board"), &board.Task{ID: "T0001", Title: "信", Project: "shop", Role: "editor", Status: board.NeedsBoss, Round: 1, Report: "請確認"})
	stop := startRun(t)
	waitFor(t, "推播等老闆", func() bool {
		for _, x := range f.texts() {
			if strings.Contains(x, "【等你決定】T0001") {
				return true
			}
		}
		return false
	})
	stop()
	msgs, _ := chat.Recent(filepath.Join(dir, "chat"), 10)
	for _, m := range msgs {
		if strings.Contains(m.Text, "token 失效") {
			t.Fatal(m.Text)
		}
	}
}
