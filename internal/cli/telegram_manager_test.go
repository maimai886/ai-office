package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/maimai886/ai-office/internal/secrets"
)

// pollTelegram 是假的 Telegram：長輪詢會一直等，直到測試送出 /start；
// 同一個 token 同時有兩個長輪詢就記成衝突，真的 Telegram 會回 409。
type pollTelegram struct {
	mu       sync.Mutex
	inflight map[string]int
	conflict bool
	polls    int
	sent     []string
	start    chan struct{}
	update   int
}

func newPollTelegram(t *testing.T) *pollTelegram {
	f := &pollTelegram{inflight: map[string]int{}, start: make(chan struct{}, 1)}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		json.NewDecoder(r.Body).Decode(&body)
		token := strings.SplitN(strings.TrimPrefix(r.URL.Path, "/bot"), "/", 2)[0]
		switch {
		case strings.HasSuffix(r.URL.Path, "/getMe"):
			if strings.Contains(token, "BAD") {
				w.WriteHeader(401)
				w.Write([]byte(`{"ok":false,"description":"Unauthorized"}`))
				return
			}
			w.Write([]byte(`{"ok":true,"result":{"id":1,"username":"office_bot"}}`))
		case strings.HasSuffix(r.URL.Path, "/sendMessage"):
			f.mu.Lock()
			f.sent = append(f.sent, fmt.Sprint(body["text"]))
			n := len(f.sent)
			f.mu.Unlock()
			fmt.Fprintf(w, `{"ok":true,"result":{"message_id":%d}}`, n)
		case strings.HasSuffix(r.URL.Path, "/getUpdates"):
			if body["timeout"].(float64) == 0 {
				w.Write([]byte(`{"ok":true,"result":[]}`))
				return
			}
			f.enter(token)
			defer f.leave(token)
			select {
			case <-f.start:
				f.mu.Lock()
				f.update++
				id := f.update
				f.mu.Unlock()
				fmt.Fprintf(w, `{"ok":true,"result":[{"update_id":%d,"message":{"message_id":1,"from":{"id":42,"username":"aming","first_name":"阿明"},"chat":{"id":7,"type":"private"},"text":"/start"}}]}`, id)
			case <-r.Context().Done():
			}
		}
	}))
	t.Cleanup(srv.Close)
	old := telegramBase
	telegramBase = srv.URL
	t.Cleanup(func() { telegramBase = old })
	return f
}

// enter 記一個長輪詢。上一個剛被取消的請求，伺服器端可能晚一點才看到，所以給半秒緩衝。
func (f *pollTelegram) enter(token string) {
	deadline := time.Now().Add(500 * time.Millisecond)
	for {
		f.mu.Lock()
		if f.inflight[token] == 0 || time.Now().After(deadline) {
			if f.inflight[token] > 0 {
				f.conflict = true
			}
			f.inflight[token]++
			f.polls++
			f.mu.Unlock()
			return
		}
		f.mu.Unlock()
		time.Sleep(10 * time.Millisecond)
	}
}

func (f *pollTelegram) leave(token string) {
	f.mu.Lock()
	f.inflight[token]--
	f.mu.Unlock()
}

func (f *pollTelegram) polling(token string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.inflight[token] > 0
}

func newTestManager(t *testing.T, dir string) (*telegramManager, *bytes.Buffer) {
	var mu sync.Mutex
	var buf bytes.Buffer
	c := &ctx{out: syncWriter{&mu, &buf}, err: syncWriter{&mu, &buf}}
	base, cancel := context.WithCancel(context.Background())
	m := newTelegramManager(c, dir, base)
	t.Cleanup(func() { cancel(); m.Stop() })
	return m, &buf
}

func TestTelegramManager網頁設定時先停機器人綁定後再啟動(t *testing.T) {
	dir := newCompany(t)
	f := newPollTelegram(t)
	secrets.Save(dir, &secrets.Secrets{Telegram: secrets.Telegram{Token: tgTok, ChatID: 7, UserID: 42, BotName: "office_bot"}})
	m, _ := newTestManager(t, dir)

	if !m.Start() {
		t.Fatal("已綁定要啟動機器人")
	}
	waitFor(t, "機器人開始輪詢", func() bool { return f.polling(tgTok) })
	if st := m.Status(); st.State != "已綁定" || !st.Bound || st.TokenMasked != secrets.Mask(tgTok) || st.Notify == "" {
		t.Fatalf("%+v", st)
	}

	name, err := m.Setup("  " + tgTok + " ")
	if err != nil || name != "office_bot" {
		t.Fatalf("%q %v", name, err)
	}
	if m.Running() {
		t.Fatal("綁定期間機器人要停下來")
	}
	if st := m.Status(); st.State != "等待綁定" || st.Bound {
		t.Fatalf("%+v", st)
	}
	s, _ := secrets.Load(dir)
	if s.Telegram.Token != tgTok || s.Telegram.UserID != 0 || s.Telegram.ChatID != 0 {
		t.Fatalf("重新設定要清掉舊的綁定：%+v", s.Telegram)
	}
	waitFor(t, "綁定開始輪詢", func() bool { return f.polling(tgTok) })
	f.start <- struct{}{}
	waitFor(t, "綁定後機器人重新啟動", func() bool { return m.Running() && m.Status().State == "已綁定" })
	if st := m.Status(); st.UserName != "aming" {
		t.Fatalf("要顯示綁定的帳號名稱：%+v", st)
	}
	waitFor(t, "機器人重新輪詢", func() bool { return f.polling(tgTok) })

	if err := m.Test(); err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	last := f.sent[len(f.sent)-1]
	conflict := f.conflict
	f.mu.Unlock()
	if last != "AI 辦公室測試訊息" {
		t.Fatal(last)
	}
	if conflict {
		t.Fatal("同一個 token 不能同時有兩個長輪詢")
	}

	if err := m.Unbind(); err != nil {
		t.Fatal(err)
	}
	if st := m.Status(); m.Running() || st.State != "等待綁定" || st.UserName != "" {
		t.Fatalf("解除綁定要停機器人：%+v", m.Status())
	}
	if err := m.Test(); err == nil {
		t.Fatal("沒綁定不能送測試訊息")
	}
}

func TestTelegramManager無效token不存且不含token(t *testing.T) {
	dir := newCompany(t)
	newPollTelegram(t)
	m, _ := newTestManager(t, dir)
	if st := m.Status(); st.State != "未設定" || st.Configured {
		t.Fatalf("%+v", st)
	}
	_, err := m.Setup("999:BADSECRET")
	if err == nil || strings.Contains(err.Error(), "BADSECRET") {
		t.Fatalf("%v", err)
	}
	if s, _ := secrets.Load(dir); s.Telegram.Token != "" {
		t.Fatal("無效的 token 不能存")
	}
	if _, err := m.Setup("  "); err == nil {
		t.Fatal("空的 token 要報錯")
	}
}

func TestTelegramManager綁定逾時不啟動機器人(t *testing.T) {
	dir := newCompany(t)
	f := newPollTelegram(t)
	old := bindTimeout
	bindTimeout = 300 * time.Millisecond
	t.Cleanup(func() { bindTimeout = old })
	m, _ := newTestManager(t, dir)
	if _, err := m.Setup(tgTok); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "綁定開始", func() bool { return f.polling(tgTok) })
	waitFor(t, "綁定逾時結束", func() bool { return !f.polling(tgTok) })
	time.Sleep(100 * time.Millisecond)
	if m.Running() {
		t.Fatal("沒綁定成功不能啟動機器人")
	}
}
