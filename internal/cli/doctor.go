package cli

import (
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/maimai886/ai-office/internal/board"
	"github.com/maimai886/ai-office/internal/company"
	"github.com/maimai886/ai-office/internal/config"
	"github.com/maimai886/ai-office/internal/engine"
	"github.com/maimai886/ai-office/internal/roster"
)

func splitLines(s string) []string { return strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n") }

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
	if flags["fix"] == "true" {
		if err := co.WriteDocs(); err != nil {
			return err
		}
		c.printf("\n已依 roles/ceo.md 重新產生 AGENTS.md、CLAUDE.md、GEMINI.md\n")
	}
	return nil
}
