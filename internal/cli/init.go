package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/maimai886/ai-office/internal/company"
	"github.com/maimai886/ai-office/internal/config"
	"github.com/maimai886/ai-office/internal/engine"
)

func cmdInit(c *ctx, args []string) error {
	flags, _ := parse(args, "yes")
	yes := flags["yes"] == "true"
	pick := func(key, q, def string) string {
		if v, ok := flags[key]; ok {
			return v
		}
		if yes {
			return def
		}
		return c.ask(q, def)
	}
	dir := pick("dir", "工作區位置", "~/ai-company")
	abs, err := filepath.Abs(config.Expand(dir))
	if err != nil {
		return err
	}
	if _, err := os.Stat(filepath.Join(abs, company.ConfigFile)); err == nil {
		return fmt.Errorf("%s 已存在工作區", abs)
	}
	name := pick("name", "公司名稱", "我的 AI 公司")

	var found []string
	for n, e := range config.DefaultEngines() {
		if engine.Available(e) {
			found = append(found, n)
		}
	}
	sort.Strings(found)
	def := "claude"
	if len(found) > 0 && !contains(found, "claude") {
		def = found[0]
	}
	foundText := "沒有偵測到"
	if len(found) > 0 {
		foundText = strings.Join(found, "、")
	}
	eng := pick("engine", fmt.Sprintf("成員預設使用的 AI 工具（本機已安裝：%s；可選 claude、codex、gemini、cursor）", foundText), def)
	if _, ok := config.DefaultEngines()[eng]; !ok {
		return fmt.Errorf("不支援 %s，可選 claude、codex、gemini、cursor", eng)
	}
	hiring := pick("hiring", "CEO 新增成員前是否需經使用者核准？（y 需核准／n 直接新增）", "y")
	if hiring == "y" || hiring == "ask" {
		hiring = "ask"
	} else {
		hiring = "auto"
	}
	par, err := strconv.Atoi(pick("parallel", "同時執行的任務上限（數量越多，用量消耗越快）", "2"))
	if err != nil || par < 1 {
		return fmt.Errorf("同時執行上限必須是 1 以上的數字")
	}

	cfg := config.Default(name)
	cfg.DefaultEngine, cfg.Hiring, cfg.Limits.MaxParallel = eng, hiring, par
	if err := company.Create(abs, cfg); err != nil {
		return err
	}
	co, err := company.Open(abs)
	if err != nil {
		return err
	}
	if err := co.WriteDocs(); err != nil {
		return err
	}
	c.printf("\n工作區已建立：%s\n目前成員只有 CEO，其他成員將由 CEO 依需求新增。\n", abs)

	root := pick("projects", "專案所在的資料夾（可稍後再加入，直接按 Enter 略過）", "")
	if root != "" {
		co.Cfg.ProjectsRoot = root
		co.SaveConfig()
		if err := scanAndAdd(c, co, root, yes); err != nil {
			c.printf("掃描專案時發生錯誤：%v\n", err)
		}
	}
	if len(found) == 0 {
		c.printf("\n注意：本機未偵測到任何 AI 命令列工具。請至少安裝其中一個（claude、codex、gemini 或 cursor-agent）。\n")
	}
	c.printf(`
後續步驟：
  1. 啟動排程器：office run（請保持執行；網頁介面位於 http://127.0.0.1:%d）
  2. 開啟另一個終端機：cd %s，以慣用的 AI 工具開啟對話（例如 claude），該對話即為 CEO
  3. 向 CEO 說明需求
`, cfg.Web.Port, company.ShortPath(abs))
	return nil
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}
