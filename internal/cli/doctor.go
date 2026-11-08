package cli

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/maimai886/ai-office/internal/awake"
	"github.com/maimai886/ai-office/internal/board"
	"github.com/maimai886/ai-office/internal/company"
	"github.com/maimai886/ai-office/internal/config"
	"github.com/maimai886/ai-office/internal/engine"
	"github.com/maimai886/ai-office/internal/roster"
	"github.com/maimai886/ai-office/internal/secrets"
	"github.com/maimai886/ai-office/internal/service"
)

func splitLines(s string) []string { return strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n") }

// windowsArgWarnings 回傳在 Windows 上用命令列傳 prompt 的引擎警告，其他系統回傳空。
func windowsArgWarnings(goos string, engines map[string]config.Engine) []string {
	if goos != "windows" {
		return nil
	}
	var names []string
	for n, e := range engines {
		if e.PromptVia == "arg" {
			names = append(names, n)
		}
	}
	sort.Strings(names)
	var out []string
	for _, n := range names {
		out = append(out, "⚠ "+n+" 在 Windows 用命令列傳 prompt，超過 8000 字會失敗，建議改用其他 AI")
	}
	return out
}

func cmdDoctor(c *ctx, co *company.Company, args []string) error {
	flags, _ := parse(args, "fix")
	ok := func(good bool, msg string) {
		mark := "✓"
		if !good {
			mark = "✗"
		}
		c.printf("%s %s\n", mark, msg)
	}
	c.printf("工作區：%s\n\n", co.Dir)

	var names []string
	for n := range co.Cfg.Engines {
		names = append(names, n)
	}
	sort.Strings(names)
	usable := 0
	for _, n := range names {
		has := engine.Available(co.Cfg.Engines[n])
		if has {
			usable++
		}
		suffix := ""
		if n == co.Cfg.DefaultEngine {
			suffix = "（預設）"
		}
		ok(has, "AI 工具 "+n+suffix+map[bool]string{true: " 可以用", false: " 沒安裝"}[has])
	}
	for _, w := range windowsArgWarnings(runtime.GOOS, co.Cfg.Engines) {
		c.printf("%s\n", w)
	}
	ok(usable > 0, "至少有一個 AI 工具可以用")
	_, defOK := co.Cfg.Engines[co.Cfg.DefaultEngine]
	ok(defOK && engine.Available(co.Cfg.Engines[co.Cfg.DefaultEngine]), "預設 AI "+co.Cfg.DefaultEngine+" 可以用")

	for _, p := range co.Cfg.Projects {
		st, err := os.Stat(config.Expand(p.Path))
		ok(err == nil && st.IsDir(), "專案 "+p.Name+"："+p.Path)
	}
	if len(co.Cfg.Projects) == 0 {
		ok(false, "還沒有登記專案（office project add <資料夾>）")
	}
	hired, err := roster.Hired(co.Dir)
	ok(err == nil, "成員名單可以讀")
	_, ceoErr := roster.Get(co.Dir, "ceo")
	ok(ceoErr == nil, "成員名單裡有 CEO")
	for _, r := range hired {
		if r.Engine != "" {
			_, has := co.Cfg.Engines[r.Engine]
			ok(has, r.Title+" 指定的 AI "+r.Engine+" 有設定")
		}
	}
	_, agentsErr := os.Stat(filepath.Join(co.Dir, "AGENTS.md"))
	ok(agentsErr == nil, "CEO 說明 AGENTS.md")
	_, errs := board.LoadAll(co.Board())
	ok(len(errs) == 0, "任務檔格式都正確")
	for _, e := range errs {
		c.printf("    %v\n", e)
	}
	doctorService(c, co, ok)
	doctorTelegram(c, co, ok)
	if co.Cfg.SleepPrevented() && !awake.Supported() {
		c.printf("⚠ 已開啟防睡眠，但這台電腦沒有可用的工具（Linux 需要 systemd-inhibit）\n")
	}
	if flags["fix"] == "true" {
		if err := co.WriteDocs(); err != nil {
			return err
		}
		c.printf("\n已依 roles/ceo.md 重新產生 AGENTS.md、CLAUDE.md、GEMINI.md\n")
	}
	return nil
}

func doctorService(c *ctx, co *company.Company, ok func(bool, string)) {
	spec, err := serviceSpec(co)
	if err != nil {
		return
	}
	installed, running, detail := service.Status(spec)
	switch {
	case running:
		ok(true, "背景服務執行中")
	case installed:
		ok(false, "背景服務已安裝但沒在執行（查看 "+spec.LogFile+"）")
	case runtime.GOOS == "darwin" || runtime.GOOS == "linux" || runtime.GOOS == "windows":
		c.printf("⚠ 背景服務沒安裝（需要開機自動執行請用 office service install）\n")
	default:
		c.printf("⚠ 背景服務：%s\n", detail)
	}
}

func doctorTelegram(c *ctx, co *company.Company, ok func(bool, string)) {
	s, err := secrets.Load(co.Dir)
	if err != nil {
		ok(false, "secrets.json 讀不了："+err.Error())
		return
	}
	if s.Telegram.Token == "" {
		return
	}
	tctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	me, err := newTelegramClient(s.Telegram.Token).GetMe(tctx)
	if err != nil {
		ok(false, "Telegram token 無法使用："+err.Error())
	} else {
		ok(true, "Telegram token 有效（@"+me.Username+"）")
	}
	if s.Telegram.UserID != 0 {
		ok(true, "Telegram 已綁定手機")
	} else {
		ok(false, "Telegram 還沒綁定手機（office telegram setup）")
	}
}
