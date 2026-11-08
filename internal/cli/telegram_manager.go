package cli

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/maimai886/ai-office/internal/company"
	"github.com/maimai886/ai-office/internal/secrets"
	"github.com/maimai886/ai-office/internal/service"
	"github.com/maimai886/ai-office/internal/telegram"
	"github.com/maimai886/ai-office/internal/web"
)

// telegramManager 管 office run 裡的 Telegram 機器人，也給網頁設定用。
// 同一個 token 同時只能有一個地方收訊息，所以網頁重新設定時先停機器人，綁定結束後再啟動。
type telegramManager struct {
	c    *ctx
	dir  string
	base context.Context

	op sync.Mutex // Setup、Unbind 一次只做一個

	mu       sync.Mutex
	gen      int // 每次 Stop 加一，舊的綁定結束後就不會去啟動機器人
	botStop  context.CancelFunc
	botDone  chan struct{}
	bindStop context.CancelFunc
	bindDone chan struct{}
}

func newTelegramManager(c *ctx, dir string, base context.Context) *telegramManager {
	return &telegramManager{c: c, dir: dir, base: base}
}

func closed(ch chan struct{}) bool {
	select {
	case <-ch:
		return true
	default:
		return false
	}
}

// Start 有綁定就啟動機器人，已經在跑就不動。回傳機器人是否在跑。
func (m *telegramManager) Start() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.startLocked()
}

func (m *telegramManager) startLocked() bool {
	if m.botDone != nil && !closed(m.botDone) {
		return true
	}
	m.botStop, m.botDone = nil, nil
	if m.base.Err() != nil {
		return false
	}
	s, err := secrets.Load(m.dir)
	if err != nil {
		fmt.Fprintf(m.c.err, "讀 secrets.json 時出錯，Telegram 機器人不啟動：%v\n", err)
		return false
	}
	if s.Telegram.Token == "" || s.Telegram.UserID == 0 {
		return false
	}
	ctx, cancel := context.WithCancel(m.base)
	done := make(chan struct{})
	bot := newTelegramBot(m.c, m.dir, s.Telegram.Token)
	go func() {
		defer close(done)
		bot.Run(ctx)
	}()
	m.botStop, m.botDone = cancel, done
	m.c.printf("Telegram 機器人已啟動：@%s\n", s.Telegram.BotName)
	return true
}

// Running 回傳機器人是否在跑，防睡眠用。
func (m *telegramManager) Running() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.botDone != nil && !closed(m.botDone)
}

// Stop 停掉機器人和進行中的綁定，等它們真的結束才回來。
func (m *telegramManager) Stop() {
	m.mu.Lock()
	m.gen++
	stops := []context.CancelFunc{m.botStop, m.bindStop}
	dones := []chan struct{}{m.botDone, m.bindDone}
	m.botStop, m.botDone, m.bindStop, m.bindDone = nil, nil, nil, nil
	m.mu.Unlock()
	for _, s := range stops {
		if s != nil {
			s()
		}
	}
	for _, d := range dones {
		if d != nil {
			<-d
		}
	}
}

func webTelegramErr(err error) error {
	if errors.Is(err, telegram.ErrUnauthorized) {
		return errors.New("Telegram token 無效，請到 @BotFather 確認後重新貼上")
	}
	return err
}

// Setup 驗證 token、存檔並清掉舊的綁定，接著在背景等 /start，回傳機器人名稱。
func (m *telegramManager) Setup(token string) (string, error) {
	token = strings.TrimSpace(token)
	if token == "" {
		return "", errors.New("請貼上 BotFather 給的 token")
	}
	m.op.Lock()
	defer m.op.Unlock()
	client := newTelegramClient(token)
	check, cancel := context.WithTimeout(m.base, 30*time.Second)
	me, err := client.GetMe(check)
	cancel()
	if err != nil {
		return "", webTelegramErr(err)
	}
	m.Stop()
	s, err := secrets.Load(m.dir)
	if err != nil {
		m.Start()
		return "", err
	}
	s.Telegram = secrets.Telegram{Token: token, BotName: me.Username}
	if err := secrets.Save(m.dir, s); err != nil {
		m.Start()
		return "", err
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	gen := m.gen
	wait, stop := context.WithTimeout(m.base, bindTimeout)
	done := make(chan struct{})
	m.bindStop, m.bindDone = stop, done
	bot := &telegram.Bot{API: client, Dir: m.dir}
	go func() {
		defer close(done)
		err := bot.Bind(wait)
		timedOut := errors.Is(wait.Err(), context.DeadlineExceeded)
		stop()
		m.mu.Lock()
		defer m.mu.Unlock()
		if m.gen != gen {
			return
		}
		m.bindStop, m.bindDone = nil, nil
		switch {
		case err == nil:
			m.c.printf("Telegram 已綁定：@%s\n", me.Username)
		case timedOut:
			fmt.Fprintf(m.c.err, "Telegram 綁定逾時，沒有收到 /start\n")
		default:
			fmt.Fprintf(m.c.err, "Telegram 綁定失敗：%v\n", webTelegramErr(err))
		}
		m.startLocked()
	}()
	return me.Username, nil
}

// Status 回傳設定狀態，token 只給末 4 碼。
func (m *telegramManager) Status() web.TelegramStatus {
	st := web.TelegramStatus{State: "未設定"}
	if co, err := company.Open(m.dir); err == nil {
		st.Notify, st.Daily = co.Cfg.Telegram.Notify, co.Cfg.Telegram.Daily
	}
	s, err := secrets.Load(m.dir)
	if err != nil || s.Telegram.Token == "" {
		return st
	}
	tg := s.Telegram
	st.Configured, st.BotName, st.TokenMasked = true, tg.BotName, secrets.Mask(tg.Token)
	st.Bound = tg.UserID != 0 && tg.ChatID != 0
	st.State = "等待綁定"
	if st.Bound {
		st.State, st.UserName = "已綁定", tg.UserName
	}
	return st
}

// Test 傳一則測試訊息給綁定的帳號。
func (m *telegramManager) Test() error {
	s, err := secrets.Load(m.dir)
	if err != nil {
		return err
	}
	if s.Telegram.Token == "" || s.Telegram.ChatID == 0 {
		return errors.New("Telegram 還沒綁定，請先貼上 token 並用手機傳 /start")
	}
	ctx, cancel := context.WithTimeout(m.base, 30*time.Second)
	defer cancel()
	if _, err := newTelegramClient(s.Telegram.Token).Send(ctx, s.Telegram.ChatID, "AI 辦公室測試訊息"); err != nil {
		return webTelegramErr(err)
	}
	return nil
}

// Unbind 停掉機器人，清掉綁定的帳號，token 保留。
func (m *telegramManager) Unbind() error {
	m.op.Lock()
	defer m.op.Unlock()
	m.Stop()
	s, err := secrets.Load(m.dir)
	if err != nil {
		return err
	}
	s.Telegram.ChatID, s.Telegram.UserID, s.Telegram.UserName = 0, 0, ""
	return secrets.Save(m.dir, s)
}

// serviceAPI 讓網頁安裝、移除背景服務，結果和 office service 相同。
type serviceAPI struct{ dir string }

func (s serviceAPI) spec() (service.Spec, error) { return serviceSpec(&company.Company{Dir: s.dir}) }

func (s serviceAPI) Install() error {
	spec, err := s.spec()
	if err != nil {
		return err
	}
	return service.Install(spec)
}

func (s serviceAPI) Uninstall() error {
	spec, err := s.spec()
	if err != nil {
		return err
	}
	return service.Uninstall(spec)
}

func (s serviceAPI) Status() (bool, bool, string) {
	spec, err := s.spec()
	if err != nil {
		return false, false, err.Error()
	}
	return service.Status(spec)
}
