// Package config 讀寫公司設定 office.json。
package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

type Project struct {
	Name     string `json:"name"`
	Path     string `json:"path"`
	Priority string `json:"priority"`
	Notes    string `json:"notes"`
}

// Engine 是一家 AI 命令列工具的呼叫方式。
// Edit 給可以改檔的角色用，Readonly 給只能看的角色用。
// PromptVia 是 "stdin" 時提示從標準輸入送進去；是 "arg" 時把指令裡的 {prompt} 換成提示。
type Engine struct {
	Edit      []string `json:"edit"`
	Readonly  []string `json:"readonly"`
	PromptVia string   `json:"prompt_via"`
	// SessionArgs 開工時附加在指令後面，{session} 會被換成對話代號。
	SessionArgs []string `json:"session_args,omitempty"`
	// ResumeArgs 接續時附加在指令後面。
	ResumeArgs []string `json:"resume_args,omitempty"`
}

// CanResume 代表這個工具可以接續上次的對話。
func (e Engine) CanResume() bool { return len(e.ResumeArgs) > 0 }

// Chat 是公司聊天室的次數上限。
type Chat struct {
	ThreadMax int `json:"thread_max"`
	DailyMax  int `json:"daily_max"`
	AskMax    int `json:"ask_max"`
}

// Telegram 是通知設定。Daily 空字串代表不送日報，Notify 是 important、all 或 mute。
type Telegram struct {
	Daily  string `json:"daily"`
	Notify string `json:"notify"`
}

type Handoff struct {
	MaxRounds int `json:"max_rounds"`
}

// 同一個專案的執行模式
const (
	ModeSerial   = "serial"   // 依序執行：同一專案一次一個任務
	ModeParallel = "parallel" // 唯讀角色可並行：可改檔的角色仍一次一個
)

type Limits struct {
	ProjectMode        string `json:"project_mode"`
	MaxParallel        int    `json:"max_parallel"`
	TaskTimeoutMinutes int    `json:"task_timeout_minutes"`
	RetryOnCrash       int    `json:"retry_on_crash"`
}

type Web struct {
	Host string `json:"host"`
	Port int    `json:"port"`
}

type Config struct {
	Version       int               `json:"version"`
	CompanyName   string            `json:"company_name"`
	Language      string            `json:"language"`
	ProjectsRoot  string            `json:"projects_root"`
	Projects      []Project         `json:"projects"`
	Engines       map[string]Engine `json:"engines"`
	DefaultEngine string            `json:"default_engine"`
	Hiring        string            `json:"hiring"`
	Handoff       Handoff           `json:"handoff"`
	Limits        Limits            `json:"limits"`
	Web           Web               `json:"web"`
	Chat          Chat              `json:"chat"`
	LogDays       int               `json:"log_days"`
	Telegram      Telegram          `json:"telegram"`
	PreventSleep  *bool             `json:"prevent_sleep"`
}

// DefaultEngines 是各家 AI 工具的預設呼叫方式；使用者可以在 office.json 改。
func DefaultEngines() map[string]Engine { return defaultEngines(runtime.GOOS) }

// defaultEngines 依作業系統給預設值。Windows 的命令列長度有限又會經過 cmd.exe，gemini 和 cursor 改用標準輸入傳 prompt。
func defaultEngines(goos string) map[string]Engine {
	m := map[string]Engine{
		"claude": {
			Edit:        []string{"claude", "-p", "--permission-mode", "acceptEdits"},
			Readonly:    []string{"claude", "-p", "--permission-mode", "plan"},
			PromptVia:   "stdin",
			SessionArgs: []string{"--session-id", "{session}"},
			ResumeArgs:  []string{"--resume", "{session}"},
		},
		"codex": {
			Edit:      []string{"codex", "exec", "--sandbox", "workspace-write", "-"},
			Readonly:  []string{"codex", "exec", "--sandbox", "read-only", "-"},
			PromptVia: "stdin",
		},
		"gemini": {
			Edit:      []string{"gemini", "--approval-mode", "auto_edit", "-p", "{prompt}"},
			Readonly:  []string{"gemini", "--approval-mode", "plan", "-p", "{prompt}"},
			PromptVia: "arg",
		},
		"cursor": {
			Edit:      []string{"cursor-agent", "-p", "--force", "--output-format", "text", "{prompt}"},
			Readonly:  []string{"cursor-agent", "-p", "--output-format", "text", "{prompt}"},
			PromptVia: "arg",
		},
	}
	if goos == "windows" {
		m["gemini"] = Engine{
			Edit:      []string{"gemini", "--approval-mode", "auto_edit"},
			Readonly:  []string{"gemini", "--approval-mode", "plan"},
			PromptVia: "stdin",
		}
		// npm 裝的 cursor-agent 是 .cmd，prompt 放命令列會經過 cmd.exe 解讀，改用標準輸入
		m["cursor"] = Engine{
			Edit:      []string{"cursor-agent", "-p", "--force", "--output-format", "text"},
			Readonly:  []string{"cursor-agent", "-p", "--output-format", "text"},
			PromptVia: "stdin",
		}
	}
	return m
}

// SleepPrevented 代表執行時要阻止電腦睡眠，沒設定視為要。
func (c *Config) SleepPrevented() bool { return c.PreventSleep == nil || *c.PreventSleep }

func Default(name string) *Config {
	c := &Config{Version: 1, CompanyName: name}
	c.fill()
	return c
}

// fill 把沒寫的欄位補上預設值，舊版設定檔也能直接用。
func (c *Config) fill() {
	if c.Version == 0 {
		c.Version = 1
	}
	if c.Language == "" {
		c.Language = "zh-TW"
	}
	if c.Engines == nil {
		c.Engines = DefaultEngines()
	}
	if c.DefaultEngine == "" {
		c.DefaultEngine = "claude"
	}
	if c.Hiring == "" {
		c.Hiring = "ask"
	}
	if c.Handoff.MaxRounds == 0 {
		c.Handoff.MaxRounds = 3
	}
	if c.Limits.MaxParallel == 0 {
		c.Limits.MaxParallel = 2
	}
	if c.Limits.ProjectMode != ModeParallel {
		c.Limits.ProjectMode = ModeSerial
	}
	if c.Limits.TaskTimeoutMinutes == 0 {
		c.Limits.TaskTimeoutMinutes = 30
	}
	if c.Web.Host == "" {
		c.Web.Host = "127.0.0.1"
	}
	if c.Web.Port == 0 {
		c.Web.Port = 8790
	}
	if cl, ok := c.Engines["claude"]; ok && len(cl.SessionArgs) == 0 && len(cl.ResumeArgs) == 0 &&
		len(cl.Edit) > 0 && cl.Edit[0] == "claude" {
		d := DefaultEngines()["claude"]
		cl.SessionArgs, cl.ResumeArgs = d.SessionArgs, d.ResumeArgs
		c.Engines["claude"] = cl
	}
	if c.Chat.ThreadMax == 0 {
		c.Chat.ThreadMax = 5
	}
	if c.Chat.DailyMax == 0 {
		c.Chat.DailyMax = 30
	}
	if c.Chat.AskMax == 0 {
		c.Chat.AskMax = 3
	}
	if c.LogDays == 0 {
		c.LogDays = 30
	}
	// 通知區塊整段沒寫過（Notify 空）才補預設日報時間，之後使用者清空日報時間會被保留
	if c.Telegram.Notify == "" {
		c.Telegram.Notify = "important"
		if c.Telegram.Daily == "" {
			c.Telegram.Daily = "09:00"
		}
	}
	for i := range c.Projects {
		if c.Projects[i].Priority == "" {
			c.Projects[i].Priority = "normal"
		}
	}
}

func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	c := &Config{}
	if err := json.Unmarshal(data, c); err != nil {
		return nil, err
	}
	c.fill()
	return c, nil
}

// Save 先寫暫存檔再改名，寫到一半當機也不會弄壞設定。
func (c *Config) Save(path string) error {
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(data, '\n'), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func (c *Config) Project(name string) (*Project, bool) {
	for i := range c.Projects {
		if c.Projects[i].Name == name {
			return &c.Projects[i], true
		}
	}
	return nil, false
}

// EngineFor 決定這次用哪個 AI：任務有指定用任務的，再來是角色的，最後是公司預設。
func (c *Config) EngineFor(roleEngine, taskEngine string) string {
	if taskEngine != "" {
		return taskEngine
	}
	if roleEngine != "" {
		return roleEngine
	}
	return c.DefaultEngine
}

// Expand 把開頭的 ~ 換成家目錄。
func Expand(p string) string {
	if p == "~" || strings.HasPrefix(p, "~/") {
		home, err := os.UserHomeDir()
		if err == nil {
			return filepath.Join(home, strings.TrimPrefix(p, "~"))
		}
	}
	return p
}
