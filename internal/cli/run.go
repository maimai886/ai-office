package cli

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os/signal"
	"strconv"
	"time"

	"github.com/maimai886/ai-office/internal/company"
	"github.com/maimai886/ai-office/internal/runner"
	"github.com/maimai886/ai-office/internal/web"
)

// TickEvery 是排程器掃任務清單的間隔。
var TickEvery = 2 * time.Second

// baseContext 測試時換成可以取消的 context，代替按 Ctrl-C。
var baseContext = context.Background

func cmdRun(c *ctx, co *company.Company, args []string) error {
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
