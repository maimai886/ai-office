package cli

import (
	"context"
	"errors"
	"fmt"
	"os/signal"
	"path/filepath"
	"strings"
	"time"

	"github.com/maimai886/ai-office/internal/chat"
	"github.com/maimai886/ai-office/internal/company"
	"github.com/maimai886/ai-office/internal/config"
	"github.com/maimai886/ai-office/internal/secrets"
	"github.com/maimai886/ai-office/internal/telegram"
)

// telegramBase 是 Telegram API 位址，測試換成假伺服器。空字串用官方位址。
var telegramBase = ""

// bindTimeout 是 setup 等 /start 的時間。
var bindTimeout = 5 * time.Minute

const telegramUsage = "用法：office telegram setup|status|test|unbind"

const botFatherSteps = `建立 Telegram 機器人：
  1. 在 Telegram 搜尋 @BotFather，傳 /newbot
  2. 依指示取名字，最後要以 bot 結尾，例如 my_office_bot
  3. BotFather 會給一串 token，長得像 123456789:ABC-DEF...，複製下來貼到這裡
`

func newTelegramClient(token string) *telegram.Client {
	return &telegram.Client{Token: token, Base: telegramBase}
}

func cmdTelegram(c *ctx, co *company.Company, args []string) error {
	if len(args) == 0 {
		return usageError{telegramUsage}
	}
	flags, _ := parse(args[1:])
	switch args[0] {
	case "setup":
		return telegramSetup(c, co, flags["token"])
	case "status":
		s, err := secrets.Load(co.Dir)
		if err != nil {
			return err
		}
		tg := s.Telegram
		if tg.Token == "" {
			c.printf("Telegram：尚未設定。執行 office telegram setup 開始設定。\n")
			return nil
		}
		bound := "未綁定，執行 office telegram setup 重新綁定"
		if tg.UserID != 0 && tg.ChatID != 0 {
			bound = "已綁定"
		}
		daily := co.Cfg.Telegram.Daily
		if daily == "" {
			daily = "不送"
		}
		c.printf("Telegram：已設定\n機器人：@%s\n綁定：%s\nToken：%s\n通知範圍：%s\n每日日報：%s\n",
			tg.BotName, bound, secrets.Mask(tg.Token), co.Cfg.Telegram.Notify, daily)
	case "test":
		s, err := secrets.Load(co.Dir)
		if err != nil {
			return err
		}
		if s.Telegram.Token == "" || s.Telegram.ChatID == 0 {
			return errors.New("Telegram 還沒綁定，請先執行 office telegram setup")
		}
		ctx, cancel := context.WithTimeout(baseContext(), 30*time.Second)
		defer cancel()
		if _, err := newTelegramClient(s.Telegram.Token).Send(ctx, s.Telegram.ChatID, "AI 辦公室測試訊息"); err != nil {
			return telegramErr(err)
		}
		c.printf("已送出測試訊息，請看手機。\n")
	case "unbind":
		s, err := secrets.Load(co.Dir)
		if err != nil {
			return err
		}
		s.Telegram.ChatID, s.Telegram.UserID, s.Telegram.UserName = 0, 0, ""
		if err := secrets.Save(co.Dir, s); err != nil {
			return err
		}
		c.printf("已解除綁定，token 保留。要重新綁定請執行 office telegram setup。\n")
	default:
		return usageError{telegramUsage}
	}
	return nil
}

func telegramErr(err error) error {
	if errors.Is(err, telegram.ErrUnauthorized) {
		return errors.New("Telegram token 無效，請到 @BotFather 確認後重新執行 office telegram setup")
	}
	return err
}

func telegramSetup(c *ctx, co *company.Company, token string) error {
	token = strings.TrimSpace(token)
	if token == "" {
		c.printf("%s", botFatherSteps)
		token = strings.TrimSpace(c.ask("請貼上 token", ""))
	}
	if token == "" {
		return usageError{"沒有輸入 token，已取消"}
	}
	ctx, stop := signal.NotifyContext(baseContext(), stopSignals()...)
	defer stop()
	client := newTelegramClient(token)
	check, cancel := context.WithTimeout(ctx, 30*time.Second)
	me, err := client.GetMe(check)
	cancel()
	if err != nil {
		return telegramErr(err)
	}
	s, err := secrets.Load(co.Dir)
	if err != nil {
		return err
	}
	s.Telegram = secrets.Telegram{Token: token, BotName: me.Username}
	if err := secrets.Save(co.Dir, s); err != nil {
		return err
	}
	c.printf("token 有效，機器人是 @%s，已存到 secrets.json\n", me.Username)
	c.printf("請用手機傳 /start 給 @%s，%d 分鐘內有效……\n", me.Username, int(bindTimeout.Minutes()))
	wait, cancel := context.WithTimeout(ctx, bindTimeout)
	defer cancel()
	bot := &telegram.Bot{API: client, Dir: co.Dir}
	if err := bot.Bind(wait); err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			return errors.New("沒有收到 /start，請重新執行 office telegram setup")
		}
		return telegramErr(err)
	}
	c.printf("已綁定。執行 office run 之後，就能在手機上用 /help 查看指令。\n")
	return nil
}

// newTelegramBot 建立 office run 用的機器人。每個動作都重新開一份工作區，不和排程器共用設定物件。
func newTelegramBot(c *ctx, dir, token string) *telegram.Bot {
	open := func() (*company.Company, error) { return company.Open(dir) }
	act := telegram.Actions{
		Status: func() string {
			co, err := open()
			if err != nil {
				return err.Error()
			}
			return StatusText(co)
		},
		Log: func(arg string) string {
			co, err := open()
			if err != nil {
				return err.Error()
			}
			return LogText(co, arg, 3500)
		},
		Schedule: func() string {
			co, err := open()
			if err != nil {
				return err.Error()
			}
			return ScheduleText(co)
		},
		Task: func(action, id, text string) (string, error) {
			co, err := open()
			if err != nil {
				return "", err
			}
			return TaskAction(co, action, id, text)
		},
		Chat: func(text string) error {
			co, err := open()
			if err != nil {
				return err
			}
			_, err = chat.Append(co.Chat(), chat.Message{From: "boss", Text: text, Kind: chat.KindChat}, time.Now())
			return err
		},
		SetNotify: func(v string) error {
			co, err := open()
			if err != nil {
				return err
			}
			if err := co.Cfg.Set("telegram_notify", v); err != nil {
				return err
			}
			return co.SaveConfig()
		},
	}
	return &telegram.Bot{
		API: newTelegramClient(token),
		Dir: dir,
		Act: act,
		Cfg: func() config.Telegram {
			cfg, err := config.Load(filepath.Join(dir, company.ConfigFile))
			if err != nil {
				return config.Telegram{Notify: "important"}
			}
			return cfg.Telegram
		},
		Warn: func(s string) { fmt.Fprintln(c.err, s) },
	}
}
