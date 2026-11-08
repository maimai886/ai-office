package telegram

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/maimai886/ai-office/internal/board"
	"github.com/maimai886/ai-office/internal/chat"
	"github.com/maimai886/ai-office/internal/company"
	"github.com/maimai886/ai-office/internal/config"
	"github.com/maimai886/ai-office/internal/journal"
	"github.com/maimai886/ai-office/internal/schedule"
	"github.com/maimai886/ai-office/internal/secrets"
)

// Actions 由 cli 注入，bot 不直接依賴 cli 套件，避免循環引用。
type Actions struct {
	Status    func() string
	Log       func(arg string) string
	Schedule  func() string
	Task      func(action, id, text string) (string, error) // reply、approve、cancel、retry
	Chat      func(text string) error                       // 以 boss 身分發言
	SetNotify func(v string) error                          // 改 telegram_notify 並存檔
}

type Bot struct {
	API *Client
	Dir string // 公司資料夾，讀 secrets、chat、board
	Act Actions
	Now func() time.Time
	Cfg func() config.Telegram
	// Sleep 退避等待用，測試可換掉；nil 就真的等。
	Sleep func(context.Context, time.Duration) error
	// Every 是檢查推送的間隔，0 代表 2 秒。
	Every time.Duration
	// Warn 收到不會中斷機器人的錯誤，nil 就不印。
	Warn func(string)

	mu sync.Mutex
}

const (
	mapFile   = "telegram-map.json"
	sentFile  = "telegram-sent.txt"
	dailyFile = "telegram-daily.txt"
	seenFile  = "telegram-chat-seen.txt"
	mapKeep   = 500
	pollSec   = 30
)

// importantWords 是 important 模式下系統訊息要含的字，含其中一個才推。
var importantWords = []string{"完成", "受阻", "等老闆", "失敗"}

const helpText = `AI 辦公室指令：
/status 各專案狀態
/log [角色或任務編號] 工作日誌，不帶參數是今天全公司
/schedule 定時任務清單
/approve 編號 確認通過
/cancel 編號 取消任務
/retry 編號 重新執行受阻或失敗的任務
/mute 聊天室通知全部靜音，等你決定的任務仍會通知
/unmute 只通知完成、受阻、等老闆、失敗
/verbose 通知所有聊天
直接打字會送到公司聊天室；回覆「等你決定」的通知就是回覆那個任務。`

func (b *Bot) co() *company.Company { return &company.Company{Dir: b.Dir} }

func (b *Bot) now() time.Time {
	if b.Now != nil {
		return b.Now()
	}
	return time.Now()
}

func (b *Bot) cfg() config.Telegram {
	if b.Cfg != nil {
		return b.Cfg()
	}
	return config.Telegram{Notify: "important"}
}

func (b *Bot) sleep(ctx context.Context, d time.Duration) error {
	if b.Sleep != nil {
		return b.Sleep(ctx, d)
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

func (b *Bot) warn(format string, a ...any) {
	if b.Warn != nil {
		b.Warn(fmt.Sprintf(format, a...))
	}
}

// backoff 第 n 次連續失敗要等多久：2、4、8……最多 60 秒。
func backoff(n int) time.Duration {
	if n > 5 {
		return 60 * time.Second
	}
	d := 2 * time.Second << n
	if d > 60*time.Second {
		d = 60 * time.Second
	}
	return d
}

// Bind 等第一個 /start，記下 chat_id、user_id 存進 secrets，回覆「已綁定」。ctx 逾時就回錯誤。
func (b *Bot) Bind(ctx context.Context) error {
	var offset int64
	fails := 0
	for {
		if ctx.Err() != nil {
			return fmt.Errorf("沒有等到 /start：%w", ctx.Err())
		}
		ups, err := b.API.GetUpdates(ctx, offset, pollSec)
		if err != nil {
			if ctx.Err() != nil {
				return fmt.Errorf("沒有等到 /start：%w", ctx.Err())
			}
			if errors.Is(err, ErrUnauthorized) {
				return err
			}
			wait := backoff(fails)
			fails++
			var re *RetryError
			if errors.As(err, &re) && re.RetryAfter > 0 {
				wait = re.RetryAfter
			}
			if b.sleep(ctx, wait) != nil {
				return fmt.Errorf("沒有等到 /start：%w", ctx.Err())
			}
			continue
		}
		fails = 0
		for _, u := range ups {
			if u.UpdateID >= offset {
				offset = u.UpdateID + 1
			}
			m := u.Message
			// 只接受私訊，群組裡的 /start 不理，免得綁到群組
			if m == nil || m.From.ID == 0 || m.Chat.Type != "private" {
				continue
			}
			if cmd, _ := command(m.Text); cmd != "/start" {
				continue
			}
			s, err := secrets.Load(b.Dir)
			if err != nil {
				return err
			}
			s.Telegram.ChatID, s.Telegram.UserID = m.Chat.ID, m.From.ID
			s.Telegram.UserName = m.From.Username
			if s.Telegram.UserName == "" {
				s.Telegram.UserName = m.From.FirstName
			}
			if err := secrets.Save(b.Dir, s); err != nil {
				return err
			}
			// 讓 Telegram 知道這些訊息收過了，office run 啟動後不會再處理一次 /start
			b.API.GetUpdates(ctx, offset, 0)
			if _, err := b.API.Send(ctx, m.Chat.ID, "已綁定。office run 啟動後就能用手機操作，傳 /help 看指令。"); err != nil {
				return err
			}
			return nil
		}
	}
}

// Run 長輪詢收訊息，同時每 2 秒檢查聊天室新訊息與等老闆的任務要不要推送，並檢查日報時間。ctx 取消就結束。
// token 失效時停止，在聊天室留言並回傳 nil。
func (b *Bot) Run(ctx context.Context) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var once sync.Once
	dead := func() {
		once.Do(func() {
			cancel()
			b.say("Telegram token 失效，請重新設定")
		})
	}
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		b.pushLoop(ctx, dead)
	}()
	b.pollLoop(ctx, dead)
	cancel()
	wg.Wait()
	return nil
}

func (b *Bot) say(text string) {
	if _, err := chat.Append(b.co().Chat(), chat.Message{From: "system", Text: text, Kind: chat.KindSystem}, time.Now()); err != nil {
		b.warn("寫聊天室失敗：%v", err)
	}
}

func (b *Bot) pollLoop(ctx context.Context, dead func()) {
	var offset int64
	fails := 0
	unauthorized := false
	defer func() {
		// 結束前讓 Telegram 知道處理過的訊息收到了，重開時才不會再執行一次
		if offset > 0 && !unauthorized {
			c, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			b.API.GetUpdates(c, offset, 0)
		}
	}()
	for ctx.Err() == nil {
		ups, err := b.API.GetUpdates(ctx, offset, pollSec)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			if errors.Is(err, ErrUnauthorized) {
				unauthorized = true
				dead()
				return
			}
			wait := backoff(fails)
			var re *RetryError
			if errors.As(err, &re) && re.RetryAfter > 0 {
				wait = re.RetryAfter
			} else {
				fails++
			}
			b.warn("Telegram 連線失敗，%v 後重試：%v", wait, err)
			if b.sleep(ctx, wait) != nil {
				return
			}
			continue
		}
		fails = 0
		for _, u := range ups {
			if u.UpdateID >= offset {
				offset = u.UpdateID + 1
			}
			if u.Message == nil {
				continue
			}
			if err := b.Handle(ctx, u.Message); err != nil {
				if errors.Is(err, ErrUnauthorized) {
					unauthorized = true
					dead()
					return
				}
				b.warn("處理 Telegram 訊息失敗：%v", err)
			}
		}
	}
}

func (b *Bot) pushLoop(ctx context.Context, dead func()) {
	every := b.Every
	if every <= 0 {
		every = 2 * time.Second
	}
	t := time.NewTicker(every)
	defer t.Stop()
	st := &pushState{}
	for {
		if err := b.pushStep(ctx, st); err != nil {
			dead()
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// pushState 記錄推送連續失敗的狀態，用來退避。
type pushState struct {
	fails   int
	until   time.Time // 這個時間之前不再嘗試
	failing bool
}

// pushStep 時間到了才推送一輪；失敗依 2、4、8…最多 60 秒退避，429 照 RetryAfter 等，成功就重置。
// 只有 token 失效會回傳錯誤。
func (b *Bot) pushStep(ctx context.Context, st *pushState) error {
	now := b.now()
	if now.Before(st.until) {
		return nil
	}
	err := b.pushOnce(ctx)
	if err == nil {
		if st.failing {
			b.warn("Telegram 推送恢復正常")
		}
		*st = pushState{}
		return nil
	}
	if errors.Is(err, ErrUnauthorized) {
		return err
	}
	if ctx.Err() != nil {
		return nil
	}
	wait := backoff(st.fails)
	var re *RetryError
	if errors.As(err, &re) && re.RetryAfter > 0 {
		wait = re.RetryAfter
	} else {
		st.fails++
	}
	st.until = now.Add(wait)
	if !st.failing {
		st.failing = true
		b.warn("Telegram 推送失敗，之後會自動重試：%v", err)
	}
	return nil
}

// ids 回傳綁定的使用者與聊天，每次重讀 secrets，解除綁定能馬上生效。
func (b *Bot) ids() (user, chatID int64, err error) {
	s, err := secrets.Load(b.Dir)
	if err != nil {
		return 0, 0, err
	}
	return s.Telegram.UserID, s.Telegram.ChatID, nil
}

func (b *Bot) send(ctx context.Context, text string) (int64, error) {
	_, chatID, err := b.ids()
	if err != nil {
		return 0, err
	}
	if chatID == 0 {
		return 0, errors.New("Telegram 還沒綁定")
	}
	return b.API.Send(ctx, chatID, text)
}

// command 拆出小寫指令與參數，/cmd@BotName 會去掉 @ 後面；不是指令就回空字串。
func command(text string) (string, string) {
	text = strings.TrimSpace(text)
	if !strings.HasPrefix(text, "/") {
		return "", text
	}
	head, rest, _ := strings.Cut(text, " ")
	head, _, _ = strings.Cut(head, "@")
	return strings.ToLower(head), strings.TrimSpace(rest)
}

// Handle 處理一則訊息，Run 內部用，匯出給測試。
func (b *Bot) Handle(ctx context.Context, m *Msg) error {
	user, _, err := b.ids()
	if err != nil {
		return err
	}
	if user == 0 || m == nil || m.From.ID != user {
		return nil
	}
	text := strings.TrimSpace(m.Text)
	if text == "" {
		return nil
	}
	reply := b.answer(text, m.ReplyTo)
	_, err = b.send(ctx, reply)
	return err
}

func (b *Bot) answer(text string, replyTo *Msg) string {
	cmd, arg := command(text)
	switch cmd {
	case "":
	case "/start", "/help":
		return helpText
	case "/status":
		return b.Act.Status()
	case "/log":
		return b.Act.Log(arg)
	case "/schedule":
		return b.Act.Schedule()
	case "/approve", "/cancel", "/retry":
		f := strings.Fields(arg)
		if len(f) == 0 {
			return "用法：" + cmd + " 任務編號，例如 " + cmd + " T0011"
		}
		return b.task(cmd[1:], strings.ToUpper(f[0]), "")
	case "/mute", "/unmute", "/verbose":
		v := map[string]string{"/mute": "mute", "/unmute": "important", "/verbose": "all"}[cmd]
		if err := b.Act.SetNotify(v); err != nil {
			return "設定失敗：" + err.Error()
		}
		return map[string]string{
			"mute":      "已靜音聊天室通知，等你決定的任務仍會通知。",
			"important": "已恢復：只通知完成、受阻、等老闆、失敗。",
			"all":       "已改成通知所有聊天。",
		}[v]
	default:
		return "不認得這個指令，傳 /help 看說明。"
	}
	if replyTo != nil {
		if id := b.lookup(replyTo.MessageID); id != "" {
			return b.task("reply", id, text)
		}
	}
	if err := b.Act.Chat(text); err != nil {
		return "送到聊天室失敗：" + err.Error()
	}
	return "已送到聊天室"
}

func (b *Bot) task(action, id, text string) string {
	out, err := b.Act.Task(action, id, text)
	if err != nil {
		return "失敗：" + err.Error()
	}
	return out
}

// ---- 狀態檔 ----

func (b *Bot) path(name string) string { return filepath.Join(b.co().Log(), name) }

func writeAtomic(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func (b *Bot) loadMap() map[string]string {
	m := map[string]string{}
	data, err := os.ReadFile(b.path(mapFile))
	if err == nil {
		json.Unmarshal(data, &m)
	}
	return m
}

func (b *Bot) saveMap(m map[string]string) error {
	if len(m) > mapKeep {
		var ids []int64
		for k := range m {
			n, _ := strconv.ParseInt(k, 10, 64)
			ids = append(ids, n)
		}
		sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
		for _, n := range ids[:len(ids)-mapKeep] {
			delete(m, strconv.FormatInt(n, 10))
		}
	}
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	return writeAtomic(b.path(mapFile), data)
}

func (b *Bot) lookup(msgID int64) string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.loadMap()[strconv.FormatInt(msgID, 10)]
}

func (b *Bot) loadSent() map[string]bool {
	set := map[string]bool{}
	data, _ := os.ReadFile(b.path(sentFile))
	for _, line := range strings.Split(string(data), "\n") {
		if line = strings.TrimSpace(line); line != "" {
			set[line] = true
		}
	}
	return set
}

func (b *Bot) saveSent(set map[string]bool) error {
	var ids []string
	for id := range set {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	out := strings.Join(ids, "\n")
	if out != "" {
		out += "\n"
	}
	return writeAtomic(b.path(sentFile), []byte(out))
}

func readLine(path string) (string, bool) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", false
	}
	return strings.TrimSpace(string(data)), true
}

// ---- 推送 ----

// pushOnce 依序做等老闆推播、聊天室推播、日報，遇到 token 失效馬上回傳。
func (b *Bot) pushOnce(ctx context.Context) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	// 解除綁定後不推，也不讓錯誤每 2 秒洗一次畫面
	if _, chatID, err := b.ids(); err != nil || chatID == 0 {
		return err
	}
	var first error
	for _, step := range []func(context.Context) error{b.pushNeedsBoss, b.pushChat, b.pushDaily} {
		err := step(ctx)
		if errors.Is(err, ErrUnauthorized) {
			return err
		}
		if err != nil && first == nil {
			first = err
		}
	}
	return first
}

func summary(t *board.Task) string {
	r := []rune(strings.TrimSpace(t.Report))
	if len(r) > 800 {
		r = append(r[:800], '…')
	}
	s := t.Title
	if len(r) > 0 {
		s += "\n" + string(r)
	}
	return s
}

func (b *Bot) pushNeedsBoss(ctx context.Context) error {
	tasks, _ := board.LoadAll(b.co().Board())
	sent := b.loadSent()
	changed := false
	waiting := map[string]bool{}
	for _, t := range tasks {
		if t.Status == board.NeedsBoss {
			waiting[t.ID] = true
		}
	}
	// 離開等老闆的任務從已推清單拿掉，之後再進來會重推
	for id := range sent {
		if !waiting[id] {
			delete(sent, id)
			changed = true
		}
	}
	var err error
	var m map[string]string
	for _, t := range tasks {
		if !waiting[t.ID] || sent[t.ID] {
			continue
		}
		head := "【等你決定】" + t.ID
		if t.Project != "" {
			head += " " + t.Project
		}
		var id int64
		id, err = b.send(ctx, head+"\n"+summary(t)+"\n直接回覆這則訊息就是回覆任務")
		if err != nil {
			break
		}
		if m == nil {
			m = b.loadMap()
		}
		m[strconv.FormatInt(id, 10)] = t.ID
		sent[t.ID] = true
		changed = true
	}
	if m != nil {
		if e := b.saveMap(m); e != nil && err == nil {
			err = e
		}
	}
	if changed {
		if e := b.saveSent(sent); e != nil && err == nil {
			err = e
		}
	}
	return err
}

func (b *Bot) pushChat(ctx context.Context) error {
	dir := b.co().Chat()
	cursor, ok := readLine(b.path(seenFile))
	if !ok {
		// 第一次啟動從現在開始，不推歷史訊息
		last := ""
		if msgs, err := chat.Recent(dir, 1); err == nil && len(msgs) > 0 {
			last = msgs[0].ID
		}
		return writeAtomic(b.path(seenFile), []byte(last+"\n"))
	}
	msgs, err := chat.After(dir, cursor)
	if err != nil {
		// 游標壞掉就從最新一則重新開始
		last := ""
		if r, err := chat.Recent(dir, 1); err == nil && len(r) > 0 {
			last = r[0].ID
		}
		return writeAtomic(b.path(seenFile), []byte(last+"\n"))
	}
	if len(msgs) == 0 {
		return nil
	}
	mode := b.cfg().Notify
	pushed := b.loadSent()
	var sendErr error
	done := cursor
	for _, m := range msgs {
		if want(m, mode, pushed) {
			if _, sendErr = b.send(ctx, chatText(m)); sendErr != nil {
				break
			}
		}
		done = m.ID
	}
	if done != cursor {
		if err := writeAtomic(b.path(seenFile), []byte(done+"\n")); err != nil && sendErr == nil {
			sendErr = err
		}
	}
	return sendErr
}

// want 判斷這則聊天要不要推給老闆。
func want(m chat.Message, mode string, pushed map[string]bool) bool {
	if m.From == "boss" || mode == "mute" {
		return false
	}
	// 已經用「等你決定」推過的任務，系統的等老闆訊息不重複推
	if m.Kind == chat.KindSystem && m.Task != "" && pushed[m.Task] && strings.Contains(m.Text, "等老闆") {
		return false
	}
	if mode == "all" {
		return true
	}
	if m.Kind != chat.KindSystem {
		return false
	}
	for _, w := range importantWords {
		if strings.Contains(m.Text, w) {
			return true
		}
	}
	return false
}

func chatText(m chat.Message) string {
	text := strings.TrimSpace(m.Text)
	if m.From == "system" {
		return "· " + text
	}
	return m.From + "：" + text
}

func (b *Bot) pushDaily(ctx context.Context) error {
	cfg := b.cfg()
	if cfg.Daily == "" {
		return nil
	}
	now := b.now()
	if now.Format("15:04") < cfg.Daily {
		return nil
	}
	today := now.Format("2006-01-02")
	if last, _ := readLine(b.path(dailyFile)); last == today {
		return nil
	}
	if _, err := b.send(ctx, b.dailyText(now)); err != nil {
		return err
	}
	return writeAtomic(b.path(dailyFile), []byte(today+"\n"))
}

func taskLine(t *board.Task) string {
	s := "  " + t.ID
	if t.Project != "" {
		s += " " + t.Project
	}
	return s + " " + t.Title
}

// dailyText 產生日報：昨天完成的任務、正在跑的、等老闆的、今天會觸發的定時任務。
func (b *Bot) dailyText(now time.Time) string {
	co := b.co()
	tasks, _ := board.LoadAll(co.Board())
	var sb strings.Builder
	fmt.Fprintf(&sb, "【每日日報】%s\n", now.Format("2006-01-02"))

	section := func(title string, lines []string) {
		sb.WriteString("\n" + title + "\n")
		if len(lines) == 0 {
			sb.WriteString("  沒有\n")
		}
		for _, l := range lines {
			sb.WriteString(l + "\n")
		}
	}

	yesterday := now.AddDate(0, 0, -1)
	var done []string
	seen := map[string]bool{}
	entries, _ := journal.List(co.Runs(), yesterday, yesterday, func(e journal.Entry) bool { return e.Result == board.Done })
	for _, e := range entries {
		if seen[e.Task] {
			continue
		}
		seen[e.Task] = true
		if t := board.Find(tasks, e.Task); t != nil && t.Status == board.Done {
			done = append(done, taskLine(t))
		}
	}
	section("昨天完成：", done)

	var running, waiting []string
	for _, t := range tasks {
		switch t.Status {
		case board.Doing:
			running = append(running, taskLine(t))
		case board.NeedsBoss:
			waiting = append(waiting, taskLine(t))
		}
	}
	section("正在跑的：", running)
	section("等你決定：", waiting)

	type fire struct {
		at   time.Time
		line string
	}
	var fires []fire
	list, _ := schedule.Load(co.Schedules())
	start := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	for _, s := range list {
		if s.Paused {
			continue
		}
		cr, err := schedule.ParseCron(s.Cron)
		if err != nil {
			continue
		}
		n := cr.Next(start.Add(-time.Minute))
		if n.IsZero() || n.Format("2006-01-02") != start.Format("2006-01-02") {
			continue
		}
		fires = append(fires, fire{n, fmt.Sprintf("  %s %s %s", n.Format("15:04"), s.ID, s.Title)})
	}
	sort.SliceStable(fires, func(i, j int) bool { return fires[i].at.Before(fires[j].at) })
	var lines []string
	for _, f := range fires {
		lines = append(lines, f.line)
	}
	section("今天會觸發的定時任務：", lines)
	return strings.TrimRight(sb.String(), "\n")
}
