package company

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/maimai886/ai-office/assets"
	"github.com/maimai886/ai-office/internal/roster"
)

// WriteDocs 寫出工作區給 AI 工具讀的說明：AGENTS.md 是本體，CLAUDE.md、GEMINI.md 指向它。
// rules.md 已經存在時不覆蓋，那是使用者自己的規則。
func (c *Company) WriteDocs() error {
	ceo, err := roster.Get(c.Dir, "ceo")
	if err != nil {
		if err := roster.Hire(c.Dir, "ceo"); err != nil {
			return err
		}
		if ceo, err = roster.Get(c.Dir, "ceo"); err != nil {
			return err
		}
	}
	tpl, err := assets.FS.ReadFile("templates/AGENTS.md")
	if err != nil {
		return err
	}
	agents := strings.ReplaceAll(string(tpl), "{{company}}", c.Cfg.CompanyName)
	agents = strings.ReplaceAll(agents, "{{ceo}}", ceo.Body)
	if err := os.WriteFile(filepath.Join(c.Dir, "AGENTS.md"), []byte(agents), 0o644); err != nil {
		return err
	}
	for _, name := range []string{"CLAUDE.md", "GEMINI.md"} {
		data, _ := assets.FS.ReadFile("templates/" + name)
		if err := os.WriteFile(filepath.Join(c.Dir, name), data, 0o644); err != nil {
			return err
		}
	}
	rules := filepath.Join(c.Dir, "rules.md")
	if _, err := os.Stat(rules); err != nil {
		data, _ := assets.FS.ReadFile("templates/rules.md")
		return os.WriteFile(rules, data, 0o644)
	}
	return nil
}

// Create 建立一間新公司：設定、成員名單只有 CEO、流程範本、說明文件。
func Create(dir string, cfg interface{ Save(string) error }) error {
	for _, sub := range []string{"board", "log", "roles"} {
		if err := os.MkdirAll(filepath.Join(dir, sub), 0o755); err != nil {
			return err
		}
	}
	if err := cfg.Save(filepath.Join(dir, ConfigFile)); err != nil {
		return err
	}
	for _, r := range roster.System {
		if err := roster.Hire(dir, r); err != nil {
			return err
		}
	}
	return roster.InstallWorkflows(dir)
}
