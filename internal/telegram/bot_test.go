package telegram

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/maimai886/ai-office/internal/board"
	"github.com/maimai886/ai-office/internal/chat"
	"github.com/maimai886/ai-office/internal/config"
	"github.com/maimai886/ai-office/internal/journal"
	"github.com/maimai886/ai-office/internal/schedule"
	"github.com/maimai886/ai-office/internal/secrets"
)

const (
	boss   = int64(42)
	bossCh = int64(7)
)

type sent struct {
	ChatID int64
	Text   string
}

// fakeTG 是假的 Telegram：記錄每次 sendMessage，getUpdates 依序回腳本，腳本用完就等到請求取消。
type fakeTG struct {
	mu       sync.Mutex
	sent     []sent
	offsets  []int64
	timeouts []int64
	script   []func(w http.ResponseWriter)
	nextID   int64
	attempts int
	// sendFail 不是 nil 時 sendMessage 改由它回應，回 false 代表照常成功。
	sendFail func(w http.ResponseWriter) bool
}

func (f *fakeTG) handler(w http.ResponseWriter, r *http.Request) {
	var body map[string]any
	json.NewDecoder(r.Body).Decode(&body)
	switch {
	case strings.HasSuffix(r.URL.Path, "/sendMessage"):
		f.mu.Lock()
		f.attempts++
		if f.sendFail != nil && f.sendFail(w) {
			f.mu.Unlock()
			return
		}
		f.nextID++
		id := f.nextID
		f.sent = append(f.sent, sent{int64(body["chat_id"].(float64)), body["text"].(string)})
		f.mu.Unlock()
		fmt.Fprintf(w, `{"ok":true,"result":{"message_id":%d}}`, id)
	case strings.HasSuffix(r.URL.Path, "/getUpdates"):
		f.mu.Lock()
		f.offsets = append(f.offsets, int64(body["offset"].(float64)))
		timeout := int64(body["timeout"].(float64))
		f.timeouts = append(f.timeouts, timeout)
		var step func(w http.ResponseWriter)
		if len(f.script) > 0 {
			step, f.script = f.script[0], f.script[1:]
		}
		f.mu.Unlock()
		if step != nil {
			step(w)
			return
		}
		if timeout == 0 {
			w.Write([]byte(`{"ok":true,"result":[]}`))
			return
		}
		<-r.Context().Done()
	case strings.HasSuffix(r.URL.Path, "/getMe"):
		w.Write([]byte(`{"ok":true,"result":{"id":1,"username":"office_bot"}}`))
	}
}

func (f *fakeTG) texts() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []string
	for _, s := range f.sent {
		out = append(out, s.Text)
	}
	return out
}

func body(s string) func(w http.ResponseWriter) {
	return func(w http.ResponseWriter) { w.Write([]byte(s)) }
}

func status(code int, s string) func(w http.ResponseWriter) {
	return func(w http.ResponseWriter) { w.WriteHeader(code); w.Write([]byte(s)) }
}

type calls struct {
	mu     sync.Mutex
	task   []string
	chat   []string
	notify []string
}

func (c *calls) add(p *[]string, s string) {
	c.mu.Lock()
	*p = append(*p, s)
	c.mu.Unlock()
}

type rig struct {
	bot  *Bot
	tg   *fakeTG
	dir  string
	got  *calls
	now  time.Time
	cfg  config.Telegram
	lock sync.Mutex
}

func newRig(t *testing.T, bound bool) *rig {
	t.Helper()
	dir := t.TempDir()
	for _, d := range []string{"board", "chat", "log"} {
		os.MkdirAll(filepath.Join(dir, d), 0o755)
	}
	s := &secrets.Secrets{}
	s.Telegram.Token = tok
	if bound {
		s.Telegram.ChatID, s.Telegram.UserID = bossCh, boss
	}
	if err := secrets.Save(dir, s); err != nil {
		t.Fatal(err)
	}
	r := &rig{tg: &fakeTG{}, dir: dir, got: &calls{},
		now: time.Date(2026, 11, 8, 8, 0, 0, 0, time.Local),
		cfg: config.Telegram{Notify: "important"}}
	srv := httptest.NewServer(http.HandlerFunc(r.tg.handler))
	t.Cleanup(srv.Close)
	r.bot = &Bot{
		API: &Client{Token: tok, Base: srv.URL},
		Dir: dir,
		Act: Actions{
			Status:   func() string { return "狀態內容" },
			Log:      func(arg string) string { return "日誌:" + arg },
			Schedule: func() string { return "定時清單" },
			Task: func(action, id, text string) (string, error) {
				r.got.add(&r.got.task, action+"|"+id+"|"+text)
				return id + " 已處理", nil
			},
			Chat: func(text string) error { r.got.add(&r.got.chat, text); return nil },
			SetNotify: func(v string) error {
				r.got.add(&r.got.notify, v)
				r.lock.Lock()
				r.cfg.Notify = v
				r.lock.Unlock()
				return nil
			},
		},
		Now: func() time.Time { r.lock.Lock(); defer r.lock.Unlock(); return r.now },
		Cfg: func() config.Telegram { r.lock.Lock(); defer r.lock.Unlock(); return r.cfg },
	}
	return r
}

func (r *rig) setNow(t time.Time) { r.lock.Lock(); r.now = t; r.lock.Unlock() }

func msg(from int64, text string) *Msg {
	return &Msg{MessageID: 100, From: User{ID: from}, Chat: Chat{ID: bossCh}, Text: text}
}

func saveTask(t *testing.T, dir, id, st string) {
	t.Helper()
	task := &board.Task{ID: id, Title: "改首頁", Project: "shop", Role: "engineer", Status: st, Round: 1, Report: "要用 A 還是 B？"}
	if err := board.Save(filepath.Join(dir, "board"), task); err != nil {
		t.Fatal(err)
	}
}

func TestBind記下ChatID與UserID(t *testing.T) {
	r := newRig(t, false)
	r.tg.script = []func(http.ResponseWriter){
		body(`{"ok":true,"result":[]}`),
		body(`{"ok":true,"result":[{"update_id":4,"message":{"message_id":1,"from":{"id":42},"chat":{"id":-100,"type":"group"},"text":"/start"}}]}`),
		body(`{"ok":true,"result":[{"update_id":5,"message":{"message_id":2,"from":{"id":42,"first_name":"阿明"},"chat":{"id":7,"type":"private"},"text":"/start"}}]}`),
		body(`{"ok":true,"result":[]}`),
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := r.bot.Bind(ctx); err != nil {
		t.Fatal(err)
	}
	s, _ := secrets.Load(r.dir)
	if s.Telegram.ChatID != 7 || s.Telegram.UserID != 42 || s.Telegram.Token != tok || s.Telegram.UserName != "阿明" {
		t.Fatalf("secrets=%+v", s.Telegram)
	}
	if got := r.tg.texts(); len(got) != 1 || !strings.Contains(got[0], "已綁定") || r.tg.sent[0].ChatID != 7 {
		t.Fatalf("sent=%v", got)
	}
	r.tg.mu.Lock()
	last := r.tg.offsets[len(r.tg.offsets)-1]
	r.tg.mu.Unlock()
	if last != 6 {
		t.Fatalf("綁定後要確認收過的訊息，最後 offset=%d", last)
	}
}

func TestBind逾時回錯誤(t *testing.T) {
	r := newRig(t, false)
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	if err := r.bot.Bind(ctx); err == nil {
		t.Fatal("逾時要回錯誤")
	}
}

func TestHandle陌生人不回應(t *testing.T) {
	r := newRig(t, true)
	if err := r.bot.Handle(context.Background(), msg(99, "/status")); err != nil {
		t.Fatal(err)
	}
	r.bot.Handle(context.Background(), msg(99, "你好"))
	if len(r.tg.texts()) != 0 || len(r.got.chat) != 0 {
		t.Fatalf("陌生人不該有回應：%v %v", r.tg.texts(), r.got.chat)
	}
}

func TestHandle指令(t *testing.T) {
	r := newRig(t, true)
	ctx := context.Background()
	cases := []struct{ in, want string }{
		{"/status", "狀態內容"},
		{"/STATUS@office_bot", "狀態內容"},
		{"/log T0011", "日誌:T0011"},
		{"/log", "日誌:"},
		{"/schedule", "定時清單"},
		{"/approve t0011", "T0011 已處理"},
		{"/help", "/approve"},
		{"/start", "/status"},
		{"/approve", "用法"},
		{"/xyz", "/help"},
	}
	for _, c := range cases {
		before := len(r.tg.texts())
		if err := r.bot.Handle(ctx, msg(boss, c.in)); err != nil {
			t.Fatalf("%s: %v", c.in, err)
		}
		got := r.tg.texts()
		if len(got) != before+1 || !strings.Contains(got[len(got)-1], c.want) {
			t.Fatalf("%s → %v，要含 %q", c.in, got[before:], c.want)
		}
	}
	if len(r.got.task) != 1 || r.got.task[0] != "approve|T0011|" {
		t.Fatalf("task=%v", r.got.task)
	}
	r.bot.Handle(ctx, msg(boss, "/cancel T0012"))
	r.bot.Handle(ctx, msg(boss, "/retry T0013"))
	if r.got.task[1] != "cancel|T0012|" || r.got.task[2] != "retry|T0013|" {
		t.Fatalf("task=%v", r.got.task)
	}
	for _, c := range []string{"/mute", "/unmute", "/verbose"} {
		r.bot.Handle(ctx, msg(boss, c))
	}
	if strings.Join(r.got.notify, ",") != "mute,important,all" {
		t.Fatalf("notify=%v", r.got.notify)
	}
	for _, s := range r.tg.sent {
		if s.ChatID != bossCh {
			t.Fatalf("回覆要送到綁定的聊天 %d，得到 %d", bossCh, s.ChatID)
		}
	}
}

func TestHandle一般文字送聊天室(t *testing.T) {
	r := newRig(t, true)
	if err := r.bot.Handle(context.Background(), msg(boss, "@pm 幫我看一下")); err != nil {
		t.Fatal(err)
	}
	if len(r.got.chat) != 1 || r.got.chat[0] != "@pm 幫我看一下" {
		t.Fatalf("chat=%v", r.got.chat)
	}
	if got := r.tg.texts(); len(got) != 1 || !strings.Contains(got[0], "已送到聊天室") {
		t.Fatalf("sent=%v", got)
	}
}

func TestNeedsBoss推一次重啟也不重推離開再進來再推(t *testing.T) {
	r := newRig(t, true)
	ctx := context.Background()
	saveTask(t, r.dir, "T0011", board.NeedsBoss)
	if err := r.bot.pushOnce(ctx); err != nil {
		t.Fatal(err)
	}
	r.bot.pushOnce(ctx)
	got := r.tg.texts()
	if len(got) != 1 || !strings.Contains(got[0], "【等你決定】T0011 shop") || !strings.Contains(got[0], "要用 A 還是 B？") || !strings.Contains(got[0], "直接回覆這則訊息就是回覆任務") {
		t.Fatalf("sent=%v", got)
	}
	restarted := &Bot{API: r.bot.API, Dir: r.bot.Dir, Act: r.bot.Act, Now: r.bot.Now, Cfg: r.bot.Cfg}
	restarted.pushOnce(ctx)
	if len(r.tg.texts()) != 1 {
		t.Fatal("重啟後不該重推")
	}
	saveTask(t, r.dir, "T0011", board.Todo)
	r.bot.pushOnce(ctx)
	saveTask(t, r.dir, "T0011", board.NeedsBoss)
	r.bot.pushOnce(ctx)
	if len(r.tg.texts()) != 2 {
		t.Fatalf("重新進入等老闆要再推：%v", r.tg.texts())
	}
}

func TestRun推播等老闆(t *testing.T) {
	r := newRig(t, true)
	r.bot.Every = 10 * time.Millisecond
	saveTask(t, r.dir, "T0011", board.NeedsBoss)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- r.bot.Run(ctx) }()
	deadline := time.Now().Add(3 * time.Second)
	for len(r.tg.texts()) == 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	time.Sleep(50 * time.Millisecond)
	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if got := r.tg.texts(); len(got) != 1 || !strings.Contains(got[0], "T0011") {
		t.Fatalf("sent=%v", got)
	}
}

func TestReply推播等於回覆任務(t *testing.T) {
	r := newRig(t, true)
	ctx := context.Background()
	saveTask(t, r.dir, "T0011", board.NeedsBoss)
	r.bot.pushOnce(ctx)
	r.tg.mu.Lock()
	pushedID := r.tg.nextID
	r.tg.mu.Unlock()
	m := msg(boss, "用 A")
	m.ReplyTo = &Msg{MessageID: pushedID}
	if err := r.bot.Handle(ctx, m); err != nil {
		t.Fatal(err)
	}
	if len(r.got.task) != 1 || r.got.task[0] != "reply|T0011|用 A" {
		t.Fatalf("task=%v", r.got.task)
	}
	if got := r.tg.texts(); !strings.Contains(got[len(got)-1], "T0011 已處理") || len(r.got.chat) != 0 {
		t.Fatalf("sent=%v chat=%v", got, r.got.chat)
	}
	// 回覆不在對照表的訊息就當一般文字
	m.ReplyTo = &Msg{MessageID: 9999}
	r.bot.Handle(ctx, m)
	if len(r.got.chat) != 1 {
		t.Fatalf("chat=%v", r.got.chat)
	}
}

func appendChat(t *testing.T, dir string, m chat.Message) {
	t.Helper()
	if _, err := chat.Append(filepath.Join(dir, "chat"), m, time.Now()); err != nil {
		t.Fatal(err)
	}
}

func TestNotify各模式(t *testing.T) {
	r := newRig(t, true)
	ctx := context.Background()
	appendChat(t, r.dir, chat.Message{From: "system", Text: "舊的：工程師完成：舊任務", Kind: chat.KindSystem})
	r.bot.pushOnce(ctx)
	if len(r.tg.texts()) != 0 {
		t.Fatalf("不推歷史訊息：%v", r.tg.texts())
	}
	appendChat(t, r.dir, chat.Message{From: "system", Text: "工程師完成：改首頁，交給 qa", Kind: chat.KindSystem})
	appendChat(t, r.dir, chat.Message{From: "pm", Text: "大家早", Kind: chat.KindChat})
	appendChat(t, r.dir, chat.Message{From: "system", Text: "工程師開始：改首頁", Kind: chat.KindSystem})
	r.bot.pushOnce(ctx)
	if got := r.tg.texts(); len(got) != 1 || !strings.Contains(got[0], "工程師完成：改首頁") {
		t.Fatalf("important：%v", got)
	}

	r.cfg.Notify = "all"
	appendChat(t, r.dir, chat.Message{From: "pm", Text: "大家午安", Kind: chat.KindChat})
	appendChat(t, r.dir, chat.Message{From: "boss", Text: "老闆自己說的", Kind: chat.KindChat})
	r.bot.pushOnce(ctx)
	if got := r.tg.texts(); len(got) != 2 || !strings.Contains(got[1], "大家午安") {
		t.Fatalf("all：%v", got)
	}

	r.cfg.Notify = "mute"
	appendChat(t, r.dir, chat.Message{From: "system", Text: "qa 失敗：測不過", Kind: chat.KindSystem})
	saveTask(t, r.dir, "T0011", board.NeedsBoss)
	r.bot.pushOnce(ctx)
	got := r.tg.texts()
	if len(got) != 3 || !strings.Contains(got[2], "【等你決定】T0011") {
		t.Fatalf("mute 只推等老闆：%v", got)
	}
}

func TestDaily每天推一次(t *testing.T) {
	r := newRig(t, true)
	ctx := context.Background()
	r.cfg.Daily = "09:00"
	saveTask(t, r.dir, "T0011", board.NeedsBoss)
	saveTask(t, r.dir, "T0012", board.Doing)
	saveTask(t, r.dir, "T0009", board.Done)
	at := time.Date(2026, 11, 7, 14, 0, 0, 0, time.Local)
	p := journal.NewPath(filepath.Join(r.dir, "log", "runs"), "T0009", "engineer", at)
	w, err := journal.Begin(p, journal.Entry{Task: "T0009", Role: "engineer", Start: at.Format(journal.TimeLayout)}, "x")
	if err != nil {
		t.Fatal(err)
	}
	w.Close()
	if err := journal.Finish(p, at.Add(time.Minute), board.Done, nil); err != nil {
		t.Fatal(err)
	}
	sl := []*schedule.Schedule{{ID: "S001", Cron: "30 10 * * *", Title: "看報表", Role: "pm"}}
	if err := schedule.Save(filepath.Join(r.dir, "schedules.json"), sl); err != nil {
		t.Fatal(err)
	}
	r.bot.pushOnce(ctx) // 先把等老闆推掉
	n := len(r.tg.texts())
	r.setNow(time.Date(2026, 11, 8, 8, 59, 0, 0, time.Local))
	r.bot.pushOnce(ctx)
	if len(r.tg.texts()) != n {
		t.Fatal("還沒到點不該推")
	}
	r.setNow(time.Date(2026, 11, 8, 9, 0, 0, 0, time.Local))
	r.bot.pushOnce(ctx)
	r.setNow(time.Date(2026, 11, 8, 15, 0, 0, 0, time.Local))
	r.bot.pushOnce(ctx)
	got := r.tg.texts()[n:]
	if len(got) != 1 {
		t.Fatalf("同一天只推一次：%v", got)
	}
	for _, want := range []string{"每日日報", "昨天完成：\n  T0009", "T0011", "T0012", "10:30", "看報表"} {
		if !strings.Contains(got[0], want) {
			t.Fatalf("日報缺 %q：%s", want, got[0])
		}
	}
	r.setNow(time.Date(2026, 11, 9, 9, 1, 0, 0, time.Local))
	r.bot.pushOnce(ctx)
	if len(r.tg.texts()) != n+2 {
		t.Fatal("隔天要再推")
	}
}

func TestRun遇到401停止並寫聊天室(t *testing.T) {
	for _, code := range []int{401, 404} {
		r := newRig(t, true)
		r.bot.Every = time.Hour
		r.tg.script = []func(http.ResponseWriter){status(code, `{"ok":false,"description":"Unauthorized"}`)}
		done := make(chan error, 1)
		go func() { done <- r.bot.Run(context.Background()) }()
		select {
		case err := <-done:
			if err != nil {
				t.Fatal(err)
			}
		case <-time.After(3 * time.Second):
			t.Fatalf("%d：Run 沒有停止", code)
		}
		msgs, _ := chat.Recent(filepath.Join(r.dir, "chat"), 5)
		if len(msgs) != 1 || msgs[0].Kind != chat.KindSystem || !strings.Contains(msgs[0].Text, "Telegram token 失效，請重新設定") {
			t.Fatalf("%d：聊天室=%v", code, msgs)
		}
	}
}

func TestRun網路錯誤退避與RetryAfter(t *testing.T) {
	r := newRig(t, true)
	r.bot.Every = time.Hour
	r.tg.script = []func(http.ResponseWriter){
		status(500, `{"ok":false}`),
		status(500, `{"ok":false}`),
		status(500, `{"ok":false}`),
		status(429, `{"ok":false,"parameters":{"retry_after":5}}`),
		body(`{"ok":true,"result":[{"update_id":3,"message":{"message_id":1,"from":{"id":42},"chat":{"id":7},"text":"hi"}}]}`),
		status(500, `{"ok":false}`),
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var mu sync.Mutex
	var waits []time.Duration
	r.bot.Sleep = func(c context.Context, d time.Duration) error {
		mu.Lock()
		defer mu.Unlock()
		waits = append(waits, d)
		if len(waits) == 5 {
			cancel()
			return c.Err()
		}
		return nil
	}
	if err := r.bot.Run(ctx); err != nil {
		t.Fatal(err)
	}
	want := []time.Duration{2 * time.Second, 4 * time.Second, 8 * time.Second, 5 * time.Second, 2 * time.Second}
	if fmt.Sprint(waits) != fmt.Sprint(want) {
		t.Fatalf("waits=%v want=%v", waits, want)
	}
	if len(r.got.chat) != 1 || r.got.chat[0] != "hi" {
		t.Fatalf("成功收到的訊息要處理：%v", r.got.chat)
	}
	r.tg.mu.Lock()
	defer r.tg.mu.Unlock()
	if r.tg.offsets[len(r.tg.offsets)-1] != 4 {
		t.Fatalf("offsets=%v", r.tg.offsets)
	}
}

func TestBackoff上限60秒(t *testing.T) {
	if backoff(0) != 2*time.Second || backoff(3) != 16*time.Second || backoff(10) != 60*time.Second || backoff(100) != 60*time.Second {
		t.Fatal(backoff(0), backoff(3), backoff(10))
	}
}

func TestPush失敗退避與RetryAfter(t *testing.T) {
	r := newRig(t, true)
	ctx := context.Background()
	saveTask(t, r.dir, "T0011", board.NeedsBoss)
	var warns []string
	r.bot.Warn = func(s string) { warns = append(warns, s) }
	mode := 500
	r.tg.sendFail = func(w http.ResponseWriter) bool {
		switch mode {
		case 500:
			w.WriteHeader(500)
			w.Write([]byte(`{"ok":false}`))
			return true
		case 429:
			w.WriteHeader(429)
			w.Write([]byte(`{"ok":false,"parameters":{"retry_after":30}}`))
			return true
		}
		return false
	}
	t0 := r.now
	st := &pushState{}
	at := func(sec int) int {
		r.setNow(t0.Add(time.Duration(sec) * time.Second))
		if err := r.bot.pushStep(ctx, st); err != nil {
			t.Fatal(err)
		}
		r.tg.mu.Lock()
		defer r.tg.mu.Unlock()
		return r.tg.attempts
	}
	steps := []struct{ sec, want int }{
		{0, 1}, {1, 1}, {2, 2}, {5, 2}, {6, 3}, {13, 3},
	}
	for _, s := range steps {
		if got := at(s.sec); got != s.want {
			t.Fatalf("第 %d 秒：嘗試 %d 次，要 %d 次", s.sec, got, s.want)
		}
	}
	mode = 429
	if got := at(14); got != 4 {
		t.Fatalf("第 14 秒要再試一次：%d", got)
	}
	mode = 0
	if got := at(43); got != 4 {
		t.Fatalf("RetryAfter 30 秒內不能再試：%d", got)
	}
	if got := at(44); got != 5 || len(r.tg.texts()) != 1 {
		t.Fatalf("到時間要再試並成功：%d %v", got, r.tg.texts())
	}
	failWarns := 0
	for _, w := range warns {
		if strings.Contains(w, "推送失敗") {
			failWarns++
		}
	}
	if failWarns != 1 {
		t.Fatalf("連續失敗只警告一次：%v", warns)
	}
	// 成功後重置，下一次失敗又從 2 秒開始
	mode = 500
	saveTask(t, r.dir, "T0012", board.NeedsBoss)
	if got := at(45); got != 6 {
		t.Fatal(got)
	}
	if got := at(47); got != 7 {
		t.Fatalf("成功後退避要重置：%d", got)
	}
}

func TestRun結束前確認已處理的訊息(t *testing.T) {
	r := newRig(t, true)
	r.bot.Every = time.Hour
	r.tg.script = []func(http.ResponseWriter){
		body(`{"ok":true,"result":[{"update_id":9,"message":{"message_id":1,"from":{"id":42},"chat":{"id":7},"text":"hi"}}]}`),
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- r.bot.Run(ctx) }()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		r.got.mu.Lock()
		n := len(r.got.chat)
		r.got.mu.Unlock()
		if n == 1 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	r.tg.mu.Lock()
	defer r.tg.mu.Unlock()
	n := len(r.tg.offsets)
	if r.tg.offsets[n-1] != 10 || r.tg.timeouts[n-1] != 0 {
		t.Fatalf("結束時要用 offset 10、timeout 0 確認：offsets=%v timeouts=%v", r.tg.offsets, r.tg.timeouts)
	}
}
