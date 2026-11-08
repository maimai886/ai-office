package config

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestDefault(t *testing.T) {
	c := Default("我的公司")
	for _, name := range []string{"claude", "codex", "gemini", "cursor"} {
		if _, ok := c.Engines[name]; !ok {
			t.Errorf("缺少引擎 %s", name)
		}
	}
	if c.Hiring != "ask" || c.Limits.MaxParallel != 2 || c.DefaultEngine != "claude" || c.Web.Port != 8790 {
		t.Fatalf("預設值不對: %+v", c)
	}
}

func TestSaveLoad(t *testing.T) {
	path := filepath.Join(t.TempDir(), "office.json")
	c := Default("A")
	c.Projects = append(c.Projects, Project{Name: "shop", Path: "~/code/shop", Priority: "high"})
	if err := c.Save(path); err != nil {
		t.Fatal(err)
	}
	got, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	p, ok := got.Project("shop")
	if !ok || p.Priority != "high" || got.CompanyName != "A" {
		t.Fatalf("讀回來不對: %+v", got)
	}
}

func TestLoadFillsDefaults(t *testing.T) {
	path := filepath.Join(t.TempDir(), "office.json")
	os.WriteFile(path, []byte(`{"version":1,"company_name":"B"}`), 0o644)
	c, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if c.Limits.MaxParallel != 2 || c.Handoff.MaxRounds != 3 || c.Web.Port != 8790 || len(c.Engines) == 0 {
		t.Fatalf("缺的欄位沒有補預設: %+v", c)
	}
}

func TestExpand(t *testing.T) {
	home, _ := os.UserHomeDir()
	if Expand("~/x") != filepath.Join(home, "x") || Expand("/a/b") != "/a/b" {
		t.Fatal(Expand("~/x"))
	}
}

func TestEngineFor(t *testing.T) {
	c := Default("A")
	if c.EngineFor("", "") != "claude" || c.EngineFor("codex", "") != "codex" || c.EngineFor("codex", "gemini") != "gemini" {
		t.Fatal("引擎優先順序應該是 任務 > 角色 > 預設")
	}
}

func TestSettings(t *testing.T) {
	c := Default("A")
	if v, _ := c.Get("project_mode"); v != ModeSerial {
		t.Fatal(v)
	}
	if err := c.Set("project_mode", "parallel"); err != nil || c.Limits.ProjectMode != ModeParallel {
		t.Fatal(err)
	}
	if c.Set("project_mode", "fast") == nil || c.Set("max_parallel", "0") == nil || c.Set("nope", "1") == nil {
		t.Fatal("不合法的值要拒絕")
	}
	if c.Set("default_engine", "codex") != nil || c.DefaultEngine != "codex" || c.Set("default_engine", "x") == nil {
		t.Fatal("default_engine 要檢查引擎存在")
	}
}

func TestDefaultEnginesWindowsStdin(t *testing.T) {
	g := defaultEngines("windows")["gemini"]
	if g.PromptVia != "stdin" || strings.Contains(strings.Join(g.Edit, " "), "{prompt}") || g.Readonly[2] != "plan" {
		t.Fatalf("Windows 的 gemini 應該用 stdin: %+v", g)
	}
	c := defaultEngines("windows")["cursor"]
	if c.PromptVia != "stdin" || strings.Contains(strings.Join(append(c.Edit, c.Readonly...), " "), "{prompt}") || c.Edit[0] != "cursor-agent" {
		t.Fatalf("Windows 的 cursor 也要用 stdin，避免 prompt 經過 cmd.exe: %+v", c)
	}
	if defaultEngines("linux")["cursor"].PromptVia != "arg" || defaultEngines("linux")["gemini"].PromptVia != "arg" {
		t.Fatal("非 Windows 的 cursor 與 gemini 維持 arg")
	}
	if runtime.GOOS == "windows" && DefaultEngines()["gemini"].PromptVia != "stdin" {
		t.Fatal("DefaultEngines 在 Windows 要用 stdin")
	}
}

func TestCollabDefaults(t *testing.T) {
	c := Default("A")
	if c.Chat != (Chat{ThreadMax: 5, DailyMax: 30, AskMax: 3}) || c.LogDays != 30 ||
		c.Telegram != (Telegram{Daily: "09:00", Notify: "important"}) || !c.SleepPrevented() {
		t.Fatalf("預設值不對: %+v", c)
	}
	cl := c.Engines["claude"]
	if !cl.CanResume() || cl.SessionArgs[0] != "--session-id" || cl.ResumeArgs[0] != "--resume" {
		t.Fatalf("claude 接續參數不對: %+v", cl)
	}
	if c.Engines["codex"].CanResume() {
		t.Fatal("codex 先不支援接續")
	}
}

func TestLoadOldConfigFillsCollab(t *testing.T) {
	path := filepath.Join(t.TempDir(), "office.json")
	old := `{"version":1,"company_name":"舊","engines":{"claude":{"edit":["claude","-p"],"readonly":["claude","-p"],"prompt_via":"stdin"}}}`
	os.WriteFile(path, []byte(old), 0o644)
	c, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if c.Chat.ThreadMax != 5 || c.LogDays != 30 || c.Telegram.Daily != "09:00" || !c.SleepPrevented() {
		t.Fatalf("舊檔沒補齊: %+v", c)
	}
	if !c.Engines["claude"].CanResume() {
		t.Fatal("舊檔的 claude 應補上接續參數")
	}
}

func TestCollabSettings(t *testing.T) {
	c := Default("A")
	if err := c.Set("telegram_daily", "25:00"); err == nil {
		t.Fatal("25:00 應報錯")
	}
	if err := c.Set("telegram_daily", ""); err != nil || c.Telegram.Daily != "" {
		t.Fatal("空字串代表不送日報")
	}
	if err := c.Set("telegram_daily", "08:30"); err != nil || c.Telegram.Daily != "08:30" {
		t.Fatal("08:30 應可設定")
	}
	if err := c.Set("prevent_sleep", "false"); err != nil || c.SleepPrevented() {
		t.Fatal("prevent_sleep false 沒生效")
	}
	if err := c.Set("chat_thread_max", "0"); err == nil {
		t.Fatal("0 應報錯")
	}
	if err := c.Set("telegram_notify", "mute"); err != nil || c.Telegram.Notify != "mute" {
		t.Fatal("notify 沒生效")
	}
	want := map[string]string{"chat_thread_max": "number", "chat_daily_max": "number", "ask_max": "number", "log_days": "number",
		"telegram_daily": "text", "telegram_notify": "choice", "prevent_sleep": "choice", "project_mode": "choice",
		"max_parallel": "number", "company_name": "text", "default_engine": "text"}
	for _, s := range Settings {
		if w, ok := want[s.Key]; ok {
			if s.Kind() != w {
				t.Errorf("%s Kind=%s 應為 %s", s.Key, s.Kind(), w)
			}
			delete(want, s.Key)
		}
		if s.Get(c) == "" && s.Key != "telegram_daily" && s.Key != "projects_root" {
			t.Errorf("%s Get 是空的", s.Key)
		}
	}
	if len(want) != 0 {
		t.Fatalf("缺少設定項目: %v", want)
	}
}
