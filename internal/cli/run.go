package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os/signal"
	"strconv"
	"sync"
	"time"

	"github.com/maimai886/ai-office/internal/company"
	"github.com/maimai886/ai-office/internal/runner"
	"github.com/maimai886/ai-office/internal/secrets"
	"github.com/maimai886/ai-office/internal/web"
)

// TickEvery 是排程器掃任務清單的間隔。
var TickEvery = 2 * time.Second

// baseContext 測試時換成可以取消的 context，代替按 Ctrl-C。
var baseContext = context.Background

// syncWriter 讓排程器和 Telegram 機器人可以同時印訊息。
type syncWriter struct {
	mu *sync.Mutex
	w  io.Writer
}

func (s syncWriter) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.w.Write(p)
}

func cmdRun(c *ctx, co *company.Company, args []string) error {
	var mu sync.Mutex
	c = &ctx{in: c.in, raw: c.raw, out: syncWriter{&mu, c.out}, err: syncWriter{&mu, c.err}}
	flags, _ := parse(args, "no-web")
	unlock, err := company.Lock(co.Dir)
	if err != nil {
		return err
	}
	defer unlock()
	r := runner.New(co)
	r.Recover()
	if err := r.StartSchedules(); err != nil {
		fmt.Fprintf(c.err, "讀定時任務時出錯：%v\n", err)
	}
	lastPrune := time.Now().Format("2006-01-02")
	if err := pruneOld(co, time.Now()); err != nil {
		fmt.Fprintf(c.err, "清理舊紀錄時出錯：%v\n", err)
	}

	ctx, stop := signal.NotifyContext(baseContext(), stopSignals()...)
	defer stop()

	var srv *http.Server
	if flags["no-web"] != "true" {
		port := co.Cfg.Web.Port
		if p, ok := flags["port"]; ok {
			if port, err = strconv.Atoi(p); err != nil {
				return fmt.Errorf("--port 必須是數字")
			}
		}
		addr := net.JoinHostPort(co.Cfg.Web.Host, strconv.Itoa(port))
		ln, err := net.Listen("tcp", addr)
		if err != nil {
			return fmt.Errorf("無法啟動網頁服務（%s 可能已被占用，請用 --port 指定其他埠號）：%v", addr, err)
		}
		srv = &http.Server{Handler: web.Handler(co, r.Running), ReadHeaderTimeout: 5 * time.Second}
		go srv.Serve(ln)
		c.printf("網頁介面：http://%s\n", addr)
	}
	c.printf("排程器已啟動（工作區：%s）。按 Ctrl-C 停止。\n", company.ShortPath(co.Dir))

	botDone := make(chan struct{})
	if s, err := secrets.Load(co.Dir); err != nil {
		fmt.Fprintf(c.err, "讀 secrets.json 時出錯，Telegram 機器人不啟動：%v\n", err)
		close(botDone)
	} else if s.Telegram.Token != "" && s.Telegram.UserID != 0 {
		bot := newTelegramBot(c, co.Dir, s.Telegram.Token)
		go func() {
			defer close(botDone)
			bot.Run(ctx)
		}()
		c.printf("Telegram 機器人已啟動：@%s\n", s.Telegram.BotName)
	} else {
		close(botDone)
	}

	ticker := time.NewTicker(TickEvery)
	defer ticker.Stop()
	for {
		if err := r.Tick(ctx); err != nil && !errors.Is(err, context.Canceled) {
			fmt.Fprintf(c.err, "掃任務清單時出錯：%v\n", err)
		}
		if now := time.Now(); pruneDue(lastPrune, now) {
			lastPrune = now.Format("2006-01-02")
			if err := pruneOld(co, now); err != nil {
				fmt.Fprintf(c.err, "清理舊紀錄時出錯：%v\n", err)
			}
		}
		select {
		case <-ctx.Done():
			c.printf("\n正在停止，等待執行中的任務結束……\n")
			r.Wait()
			<-botDone
			if srv != nil {
				shutdown, cancel := context.WithTimeout(context.Background(), 2*time.Second)
				srv.Shutdown(shutdown)
				cancel()
			}
			c.printf("已停止。未完成的任務已放回佇列，下次執行 office run 時會繼續。\n")
			return nil
		case <-ticker.C:
		}
	}
}
