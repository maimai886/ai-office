package config

import (
	"fmt"
	"strconv"
)

// Setting 是可以用 office config 或網頁修改的設定項目。
type Setting struct {
	Key     string
	Label   string
	Choices []string // 空的代表自由輸入
	get     func(*Config) string
	set     func(*Config, string) error
}

func positive(v string) (int, error) {
	n, err := strconv.Atoi(v)
	if err != nil || n < 1 {
		return 0, fmt.Errorf("必須是 1 以上的整數")
	}
	return n, nil
}

var Settings = []Setting{
	{Key: "project_mode", Label: "專案執行模式（serial 依序執行；parallel 唯讀角色可並行）", Choices: []string{ModeSerial, ModeParallel},
		get: func(c *Config) string { return c.Limits.ProjectMode },
		set: func(c *Config, v string) error { c.Limits.ProjectMode = v; return nil }},
	{Key: "max_parallel", Label: "同時執行的任務上限",
		get: func(c *Config) string { return strconv.Itoa(c.Limits.MaxParallel) },
		set: func(c *Config, v string) error { n, err := positive(v); c.Limits.MaxParallel = n; return err }},
	{Key: "hiring", Label: "新增角色前是否需核准（ask 需核准；auto 直接新增）", Choices: []string{"ask", "auto"},
		get: func(c *Config) string { return c.Hiring },
		set: func(c *Config, v string) error { c.Hiring = v; return nil }},
	{Key: "default_engine", Label: "成員預設使用的 AI 工具",
		get: func(c *Config) string { return c.DefaultEngine },
		set: func(c *Config, v string) error {
			if _, ok := c.Engines[v]; !ok {
				return fmt.Errorf("設定中沒有 %s 這個 AI 工具", v)
			}
			c.DefaultEngine = v
			return nil
		}},
	{Key: "max_rounds", Label: "檢查未通過時最多退回幾輪",
		get: func(c *Config) string { return strconv.Itoa(c.Handoff.MaxRounds) },
		set: func(c *Config, v string) error { n, err := positive(v); c.Handoff.MaxRounds = n; return err }},
	{Key: "task_timeout_minutes", Label: "單一任務執行時限（分鐘）",
		get: func(c *Config) string { return strconv.Itoa(c.Limits.TaskTimeoutMinutes) },
		set: func(c *Config, v string) error { n, err := positive(v); c.Limits.TaskTimeoutMinutes = n; return err }},
	{Key: "company_name", Label: "公司名稱",
		get: func(c *Config) string { return c.CompanyName },
		set: func(c *Config, v string) error { c.CompanyName = v; return nil }},
	{Key: "projects_root", Label: "專案所在資料夾（網頁加入專案時預設列出這裡）",
		get: func(c *Config) string { return c.ProjectsRoot },
		set: func(c *Config, v string) error { c.ProjectsRoot = v; return nil }},
}

// Get 讀一個設定值。
func (c *Config) Get(key string) (string, error) {
	for _, s := range Settings {
		if s.Key == key {
			return s.get(c), nil
		}
	}
	return "", fmt.Errorf("沒有 %s 這個設定項目", key)
}

// Set 改一個設定值，有固定選項的會檢查。
func (c *Config) Set(key, value string) error {
	for _, s := range Settings {
		if s.Key != key {
			continue
		}
		if len(s.Choices) > 0 {
			ok := false
			for _, ch := range s.Choices {
				ok = ok || ch == value
			}
			if !ok {
				return fmt.Errorf("%s 只能是 %v", key, s.Choices)
			}
		}
		return s.set(c, value)
	}
	return fmt.Errorf("沒有 %s 這個設定項目", key)
}
