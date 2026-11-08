package runner

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/maimai886/ai-office/internal/board"
	"github.com/maimai886/ai-office/internal/company"
	"github.com/maimai886/ai-office/internal/config"
	"github.com/maimai886/ai-office/internal/roster"
	"github.com/maimai886/ai-office/internal/testutil"
)

type env struct {
	c    *company.Company
	r    *Runner
	fake string
	proj map[string]string
}

func setup(t *testing.T) *env {
	t.Helper()
	dir := t.TempDir()
	script := testutil.FakeEngine(t)
	cfg := config.Default("測試公司")
	cfg.Engines = map[string]config.Engine{"fake": {Edit: []string{script}, Readonly: []string{script}, PromptVia: "stdin"}}
	cfg.DefaultEngine = "fake"
	cfg.Limits.RetryOnCrash = 1
	e := &env{fake: t.TempDir(), proj: map[string]string{}}
	for _, name := range []string{"shop", "blog", "wedding"} {
		p := t.TempDir()
		e.proj[name] = p
		cfg.Projects = append(cfg.Projects, config.Project{Name: name, Path: p, Priority: "normal"})
	}
	if err := cfg.Save(filepath.Join(dir, company.ConfigFile)); err != nil {
		t.Fatal(err)
	}
	for _, r := range []string{"ceo", "engineer", "reviewer", "writer", "editor"} {
		roster.Hire(dir, r)
	}
	t.Setenv("FAKE_DIR", e.fake)
	e.c, _ = company.Open(dir)
	e.r = New(e.c)
	e.r.Timeout = 5 * time.Second
	return e
}

func (e *env) script(id, out string) {
	os.WriteFile(filepath.Join(e.fake, id), []byte(out), 0o644)
}

func done(summary string) string {
	return "===OFFICE-REPORT===\nresult: done\nsummary: " + summary + "\n---\n" + summary + "\n===END===\n"
}

func checked(n int) string {
	return "===OFFICE-REPORT===\nresult: done\nsummary: 檢查完\nissues: " + string(rune('0'+n)) + "\n---\n意見\n===END===\n"
}

func (e *env) add(t *testing.T, task *board.Task) {
	if task.ID == "" {
		task.ID = board.NextID(e.c.Board())
	}
	if task.Status == "" {
		task.Status = board.Todo
	}
	if err := board.Save(e.c.Board(), task); err != nil {
		t.Fatal(err)
	}
}

// settle 一直指派直到沒有事可做。
func (e *env) settle(t *testing.T) []*board.Task {
	t.Helper()
	for i := 0; i < 30; i++ {
		e.r.Tick(context.Background())
		e.r.Wait()
		tasks, _ := board.LoadAll(e.c.Board())
		busy := false
		for _, task := range tasks {
			if task.Status == board.Todo && afterDone(task, tasks) {
				busy = true
			}
		}
		if !busy {
			return tasks
		}
	}
	t.Fatal("一直沒有停下來")
	return nil
}

func status(tasks []*board.Task) string {
	var s []string
	for _, t := range tasks {
		s = append(s, t.ID+":"+t.Role+":"+t.Status)
	}
	return strings.Join(s, " ")
}

func TestParallelLimitAndOnePerProject(t *testing.T) {
	e := setup(t)
	e.script("default", done("好"))
	for _, p := range []string{"shop", "shop", "blog", "wedding"} {
		e.add(t, &board.Task{Title: "x", Project: p, Role: "engineer"})
	}
	for _, id := range []string{"T0001", "T0002", "T0003", "T0004"} {
		os.WriteFile(filepath.Join(e.fake, id+".sleep"), []byte("1"), 0o644)
	}
	e.r.Tick(context.Background())
	running := e.r.Running()
	if len(running) != 2 || running[0].TaskID != "T0001" || running[1].TaskID != "T0003" {
		t.Fatalf("應該同時兩個、同專案一次一個: %+v", running)
	}
	if got := ReadRunning(e.c); len(got) != 2 {
		t.Fatalf("running.json 應該有兩筆: %+v", got)
	}
	e.r.Wait()
	tasks := e.settle(t)
	for _, task := range tasks {
		if task.Status != board.Done {
			t.Fatalf("最後應該全部完成: %s", status(tasks))
		}
	}
}

func TestAfterDependency(t *testing.T) {
	e := setup(t)
	e.script("default", done("好"))
	os.WriteFile(filepath.Join(e.fake, "T0001.sleep"), []byte("1"), 0o644)
	e.add(t, &board.Task{Title: "先", Project: "shop", Role: "engineer"})
	e.add(t, &board.Task{Title: "後", Project: "blog", Role: "engineer", After: []string{"T0001"}})
	e.r.Tick(context.Background())
	if len(e.r.Running()) != 1 {
		t.Fatalf("T0002 要等 T0001: %+v", e.r.Running())
	}
	e.r.Wait()
	if tasks := e.settle(t); tasks[1].Status != board.Done {
		t.Fatal(status(tasks))
	}
}

func TestMissingRoleAndEngine(t *testing.T) {
	e := setup(t)
	e.add(t, &board.Task{Title: "翻譯", Project: "shop", Role: "translator"})
	e.add(t, &board.Task{Title: "x", Project: "blog", Role: "engineer", Engine: "nope"})
	cfg := e.c.Cfg
	cfg.Engines["ghost"] = config.Engine{Edit: []string{"no-such-ai-tool-xyz"}}
	e.c.SaveConfig()
	e.add(t, &board.Task{Title: "y", Project: "wedding", Role: "engineer", Engine: "ghost"})
	e.add(t, &board.Task{Title: "z", Project: "nowhere", Role: "engineer"})
	tasks := e.settle(t)
	want := []string{board.NeedsBoss, board.Blocked, board.Blocked, board.Blocked}
	for i, w := range want {
		if tasks[i].Status != w {
			t.Fatalf("%s 應該是 %s: %s", tasks[i].ID, w, status(tasks))
		}
	}
	if !strings.Contains(tasks[0].Report, "需先新增 translator") || !strings.Contains(tasks[2].Report, "沒安裝 ghost") {
		t.Fatalf("原因沒寫清楚: %q / %q", tasks[0].Report, tasks[2].Report)
	}
}

func TestEngineerReviewerLoop(t *testing.T) {
	e := setup(t)
	e.add(t, &board.Task{Title: "加忘記密碼", Project: "shop", Role: "engineer", Then: []string{"reviewer"}, Brief: "做忘記密碼"})
	e.script("T0001", done("第一版"))
	e.script("T0002", checked(2))
	e.script("T0003", done("修好了"))
	e.script("T0004", checked(0))
	tasks := e.settle(t)
	if status(tasks) != "T0001:engineer:done T0002:reviewer:done T0003:engineer:done T0004:reviewer:done" {
		t.Fatalf("移交不對: %s", status(tasks))
	}
	if tasks[2].Round != 2 || !strings.Contains(tasks[2].Brief, "做忘記密碼") {
		t.Fatalf("修正任務要第 2 輪並帶原本的交代: %+v", tasks[2])
	}
	if strings.Count(tasks[0].Discussion, "\n")+1 < 4 {
		t.Fatalf("整個流程討論應該記在第一個任務: %q", tasks[0].Discussion)
	}
	data, _ := os.ReadFile(filepath.Join(e.c.Runs(), "T0002-1.log"))
	if !strings.Contains(string(data), "假成員收到 T0002") {
		t.Fatal("每次執行要有紀錄檔")
	}
}

func TestBossConfirmation(t *testing.T) {
	e := setup(t)
	e.add(t, &board.Task{Title: "邀請信", Project: "wedding", Role: "writer", Then: []string{"editor", "boss"}, Brief: "寫信"})
	e.script("T0001", done("初稿"))
	e.script("T0002", checked(0))
	tasks := e.settle(t)
	if status(tasks) != "T0001:writer:review T0002:editor:needs-boss" {
		t.Fatalf("應該停在待決策: %s", status(tasks))
	}
}

func TestTimeoutRetryThenFail(t *testing.T) {
	e := setup(t)
	e.r.Timeout = 300 * time.Millisecond
	os.WriteFile(filepath.Join(e.fake, "T0001.sleep"), []byte("3"), 0o644)
	e.add(t, &board.Task{Title: "慢", Project: "shop", Role: "engineer"})
	tasks := e.settle(t)
	if tasks[0].Status != board.Failed || !strings.Contains(tasks[0].Discussion, "自動重試") {
		t.Fatalf("逾時應該重試一次再失敗: %s %q", status(tasks), tasks[0].Discussion)
	}
}

func TestNoReportBlocks(t *testing.T) {
	e := setup(t)
	e.script("T0001", "我完成了但忘了回報\n")
	e.add(t, &board.Task{Title: "x", Project: "shop", Role: "engineer"})
	tasks := e.settle(t)
	if tasks[0].Status != board.Blocked || !strings.Contains(tasks[0].Report, "忘了回報") {
		t.Fatalf("%s %q", status(tasks), tasks[0].Report)
	}
}

func TestRecover(t *testing.T) {
	e := setup(t)
	e.add(t, &board.Task{Title: "x", Project: "shop", Role: "engineer", Status: board.Doing})
	e.r.Recover()
	task, _ := board.Load(e.c.Board(), "T0001")
	if task.Status != board.Todo || !strings.Contains(task.Discussion, "重新排入佇列") {
		t.Fatalf("%+v", task)
	}
}

func TestChangedFilesInReport(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("沒有 git")
	}
	e := setup(t)
	exec.Command("git", "-C", e.proj["shop"], "init", "-q").Run()
	e.script("T0001", done("加了檔案"))
	os.WriteFile(filepath.Join(e.fake, "T0001.touch"), []byte("new-file.txt"), 0o644)
	e.add(t, &board.Task{Title: "x", Project: "shop", Role: "engineer"})
	tasks := e.settle(t)
	if !strings.Contains(tasks[0].Report, "new-file.txt") {
		t.Fatalf("回報要列出改動的檔案: %q", tasks[0].Report)
	}
}

func TestPriorityHighFirst(t *testing.T) {
	e := setup(t)
	e.c.Cfg.Limits.MaxParallel = 1
	p, _ := e.c.Cfg.Project("wedding")
	p.Priority = "high"
	e.c.SaveConfig()
	e.script("default", done("好"))
	os.WriteFile(filepath.Join(e.fake, "T0002.sleep"), []byte("1"), 0o644)
	e.add(t, &board.Task{Title: "a", Project: "shop", Role: "engineer"})
	e.add(t, &board.Task{Title: "b", Project: "wedding", Role: "engineer"})
	e.r.Tick(context.Background())
	if r := e.r.Running(); len(r) != 1 || r[0].Project != "wedding" {
		t.Fatalf("高優先的專案先派: %+v", r)
	}
	e.r.Wait()
}

func TestProjectModes(t *testing.T) {
	e := setup(t)
	e.script("default", done("好"))
	for _, id := range []string{"T0001", "T0002", "T0003"} {
		os.WriteFile(filepath.Join(e.fake, id+".sleep"), []byte("1"), 0o644)
	}
	e.c.Cfg.Limits.MaxParallel = 5
	e.c.SaveConfig()
	e.add(t, &board.Task{Title: "改程式", Project: "shop", Role: "engineer"})
	e.add(t, &board.Task{Title: "審查舊程式", Project: "shop", Role: "reviewer"})
	e.add(t, &board.Task{Title: "另一個改動", Project: "shop", Role: "engineer"})

	e.r.Tick(context.Background())
	if n := len(e.r.Running()); n != 1 {
		t.Fatalf("依序執行時同一專案一次一個，得到 %d", n)
	}
	e.r.Wait()
	e.settle(t)

	e.c.Cfg.Limits.ProjectMode = config.ModeParallel
	e.c.SaveConfig()
	for _, id := range []string{"T0004", "T0005", "T0006"} {
		os.WriteFile(filepath.Join(e.fake, id+".sleep"), []byte("1"), 0o644)
	}
	e.add(t, &board.Task{Title: "改程式", Project: "shop", Role: "engineer"})
	e.add(t, &board.Task{Title: "審查", Project: "shop", Role: "reviewer"})
	e.add(t, &board.Task{Title: "另一個改動", Project: "shop", Role: "engineer"})
	e.r.Tick(context.Background())
	got := e.r.Running()
	if len(got) != 2 || got[0].Role != "engineer" || got[1].Role != "reviewer" {
		t.Fatalf("唯讀角色可並行時：一個工程師加一個審查員，第二個工程師要等: %+v", got)
	}
	e.r.Wait()
}

func TestRecruiterResearch(t *testing.T) {
	e := setup(t)
	roster.Hire(e.c.Dir, "recruiter")
	out := "調查中……\n===ROLE-FILE===\n```markdown\n---\nname: translator\ntitle: 翻譯\nmode: edit\nchecks: false\nsummary: 將文件翻譯為英文\n---\n\n你是翻譯。\n```\n===END-ROLE===\n" +
		"===OFFICE-REPORT===\nresult: done\nsummary: 職務研究完成\n---\n## 所屬產業\n本地化產業（來源：https://example.org）\n===END==="
	e.script("T0001", out)
	e.add(t, &board.Task{Title: "職務研究：translator", Role: "recruiter", Target: "translator"})
	tasks := e.settle(t)
	if tasks[0].Status != board.NeedsBoss {
		t.Fatalf("需核准時應停在待決策: %s", status(tasks))
	}
	if p, _ := roster.Proposed(e.c.Dir); len(p) != 1 || p[0].Title != "翻譯" {
		t.Fatalf("角色檔應列入待核准: %+v", p)
	}
	if data, err := os.ReadFile(filepath.Join(e.c.Dir, "roles", "research", "translator.md")); err != nil || !strings.Contains(string(data), "本地化產業") {
		t.Fatal("研究報告要保存")
	}

	e.c.Cfg.Hiring = "auto"
	e.c.SaveConfig()
	e.script("T0002", strings.ReplaceAll(out, "translator", "proofreader"))
	e.add(t, &board.Task{Title: "職務研究：proofreader", Role: "recruiter", Target: "proofreader"})
	tasks = e.settle(t)
	if tasks[1].Status != board.Done {
		t.Fatalf("自動核准時應直接完成: %s", status(tasks))
	}
	if _, err := roster.Get(e.c.Dir, "proofreader"); err != nil {
		t.Fatal("自動核准時應直接加入成員名單")
	}

	e.script("T0003", "===OFFICE-REPORT===\nresult: done\nsummary: 完成\n---\n沒有角色檔\n===END===")
	e.add(t, &board.Task{Title: "職務研究：x", Role: "recruiter", Target: "xyz"})
	tasks = e.settle(t)
	if tasks[2].Status != board.Blocked {
		t.Fatalf("缺少角色檔應受阻: %s", status(tasks))
	}
}
