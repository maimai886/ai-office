package company

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/maimai886/ai-office/internal/config"
)

// ShortPath 家目錄底下的路徑存成 ~/... ，工作區搬到別台電腦也能用。
func ShortPath(p string) string {
	home, err := os.UserHomeDir()
	if err == nil && (p == home || strings.HasPrefix(p, home+string(os.PathSeparator))) {
		return "~" + strings.TrimPrefix(p, home)
	}
	return p
}

// ProjectName 從資料夾名稱產生專案代號。
func ProjectName(dir string) string {
	name := filepath.Base(dir)
	name = strings.Map(func(r rune) rune {
		if r == ' ' || r == ':' || r == '/' || r == '\\' || r == ',' || r == '[' || r == ']' {
			return '-'
		}
		return r
	}, name)
	return strings.Trim(name, "-.")
}

// AddProject 登記一個專案資料夾；一個專案就是辦公室裡的一個專案區。
func (c *Company) AddProject(path, name, priority, notes string) (*config.Project, error) {
	abs, err := filepath.Abs(config.Expand(path))
	if err != nil {
		return nil, err
	}
	if st, err := os.Stat(abs); err != nil || !st.IsDir() {
		return nil, fmt.Errorf("找不到資料夾 %s", path)
	}
	if name == "" {
		name = ProjectName(abs)
	}
	if name == "" || strings.ContainsAny(name, " :/\\,[]\n") {
		return nil, fmt.Errorf("專案名稱 %q 不能有空白或 : / , [ ]", name)
	}
	if priority == "" {
		priority = "normal"
	}
	if priority != "normal" && priority != "high" {
		return nil, fmt.Errorf("優先度只能是 high 或 normal")
	}
	for _, p := range c.Cfg.Projects {
		if p.Name == name {
			return nil, fmt.Errorf("專案名稱 %s 已存在，請使用 --name 指定其他名稱", name)
		}
		if filepath.Clean(config.Expand(p.Path)) == abs {
			return nil, fmt.Errorf("此資料夾已登記為 %s", p.Name)
		}
	}
	p := config.Project{Name: name, Path: ShortPath(abs), Priority: priority, Notes: notes}
	c.Cfg.Projects = append(c.Cfg.Projects, p)
	if err := c.SaveConfig(); err != nil {
		return nil, err
	}
	return &p, nil
}

func (c *Company) RemoveProject(name string) error {
	for i, p := range c.Cfg.Projects {
		if p.Name == name {
			c.Cfg.Projects = append(c.Cfg.Projects[:i], c.Cfg.Projects[i+1:]...)
			return c.SaveConfig()
		}
	}
	return fmt.Errorf("專案 %s 尚未登記", name)
}

// Candidate 是掃描時找到、還沒登記的資料夾。
type Candidate struct {
	Name string `json:"name"`
	Path string `json:"path"`
	Git  bool   `json:"git"`
}

// Candidates 列出 root 底下還沒登記的資料夾（不含隱藏資料夾）。
func (c *Company) Candidates(root string) ([]Candidate, error) {
	abs, err := filepath.Abs(config.Expand(root))
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(abs)
	if err != nil {
		return nil, fmt.Errorf("無法讀取資料夾 %s", root)
	}
	registered := map[string]bool{}
	for _, p := range c.Cfg.Projects {
		registered[filepath.Clean(config.Expand(p.Path))] = true
	}
	var out []Candidate
	for _, e := range entries {
		if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		full := filepath.Join(abs, e.Name())
		if registered[full] || full == c.Dir {
			continue
		}
		_, gitErr := os.Stat(filepath.Join(full, ".git"))
		out = append(out, Candidate{Name: ProjectName(full), Path: ShortPath(full), Git: gitErr == nil})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}
