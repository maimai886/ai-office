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
	if defaultEngines("windows")["cursor"].PromptVia != "arg" || defaultEngines("linux")["gemini"].PromptVia != "arg" {
		t.Fatal("cursor 與非 Windows 的 gemini 維持 arg")
	}
	if runtime.GOOS == "windows" && DefaultEngines()["gemini"].PromptVia != "stdin" {
		t.Fatal("DefaultEngines 在 Windows 要用 stdin")
	}
}
