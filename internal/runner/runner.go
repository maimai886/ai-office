// Package runner 是排程器：看任務清單、指派、收回報、照流程順序開下一階段。
package runner

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/maimai886/ai-office/internal/board"
	"github.com/maimai886/ai-office/internal/company"
	"github.com/maimai886/ai-office/internal/config"
	"github.com/maimai886/ai-office/internal/engine"
	"github.com/maimai886/ai-office/internal/events"
	"github.com/maimai886/ai-office/internal/handoff"
	"github.com/maimai886/ai-office/internal/report"
	"github.com/maimai886/ai-office/internal/roster"
)

type RunInfo struct {
	TaskID   string    `json:"task_id"`
	Project  string    `json:"project"`
	Role     string    `json:"role"`
	Engine   string    `json:"engine"`
	Title    string    `json:"title"`
	ReadOnly bool      `json:"readonly"`
	Since    time.Time `json:"since"`
}

type Runner struct {
	C *company.Company
	// Timeout 不是零時取代設定檔的任務時限，測試用。
	Timeout   time.Duration
	Available func(config.Engine) bool
	Now       func() time.Time

	mu       sync.Mutex // 保護 running、attempts，也讓寫任務清單一次只有一個人
	running  map[string]*RunInfo
	cancels  map[string]context.CancelFunc
	attempts map[string]int
	wg       sync.WaitGroup
}

func New(c *company.Company) *Runner {
	return &Runner{
		C: c, Available: engine.Available, Now: time.Now,
		running: map[string]*RunInfo{}, cancels: map[string]context.CancelFunc{}, attempts: map[string]int{},
	}
}

func (r *Runner) stamp() string { return r.Now().Format("2006-01-02 15:04") }

func (r *Runner) Running() []RunInfo {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]RunInfo, 0, len(r.running))
	for _, ri := range r.running {
		out = append(out, *ri)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].TaskID < out[j].TaskID })
	return out
}

// ReadRunning 給另一個程式（office status、網頁）讀排程器現在在跑什麼。
func ReadRunning(c *company.Company) []RunInfo {
	var out []RunInfo
	data, err := os.ReadFile(filepath.Join(c.Log(), "running.json"))
	if err == nil {
		json.Unmarshal(data, &out)
	}
	return out
}

func (r *Runner) saveRunningLocked() {
	out := make([]RunInfo, 0, len(r.running))
	for _, ri := range r.running {
		out = append(out, *ri)
	}
	data, _ := json.MarshalIndent(out, "", "  ")
	os.MkdirAll(r.C.Log(), 0o755)
	os.WriteFile(filepath.Join(r.C.Log(), "running.json"), data, 0o644)
}

func (r *Runner) event(t *board.Task, kind, text string) {
	events.Append(r.C.Log(), events.Event{Task: t.ID, Project: t.Project, Role: t.Role, Kind: kind, Text: text})
}

// Recover 排程器重新啟動時，把上次沒完成、現在也沒在跑的任務放回待派。
func (r *Runner) Recover() error {
	tasks, _ := board.LoadAll(r.C.Board())
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, t := range tasks {
		if t.Status == board.Doing && r.running[t.ID] == nil {
			t.Status = board.Todo
			r.discussLocked(t, tasks, "office", "排程器重新啟動，重新排入佇列")
			board.Save(r.C.Board(), t)
		}
	}
	r.saveRunningLocked()
	return nil
}

// Tick 掃一次任務清單，把可以開始的任務指派，不等它們完成。
func (r *Runner) Tick(ctx context.Context) error {
	if err := r.C.Reload(); err != nil {
		return err
	}
	cfg := r.C.Cfg
	tasks, _ := board.LoadAll(r.C.Board())
	priority := map[string]int{}
	for _, p := range cfg.Projects {
		if p.Priority == "high" {
			priority[p.Name] = 1
		}
	}
	var todo []*board.Task
	for _, t := range tasks {
		if t.Status == board.Todo {
			todo = append(todo, t)
		}
	}
	sort.SliceStable(todo, func(i, j int) bool {
		if priority[todo[i].Project] != priority[todo[j].Project] {
			return priority[todo[i].Project] > priority[todo[j].Project]
		}
		return todo[i].ID < todo[j].ID
	})

	r.mu.Lock()
	defer r.mu.Unlock()
	// 使用者用指令取消或改掉的任務：停掉正在做的成員
	for id, cancel := range r.cancels {
		if t := board.Find(tasks, id); t == nil || t.Status != board.Doing {
			cancel()
		}
	}
	for _, t := range todo {
		if len(r.running) >= cfg.Limits.MaxParallel {
			break
		}
		if !afterDone(t, tasks) {
			continue
		}
		role, err := roster.Get(r.C.Dir, t.Role)
		if err != nil {
			r.stopLocked(t, tasks, board.NeedsBoss, fmt.Sprintf("需先新增 %s，是否新增？", t.Role))
			continue
		}
		if r.projectBusyLocked(t.Project, role.Mode == "readonly") {
			continue
		}
		dir, err := r.C.ProjectDir(t.Project)
		if err != nil {
			r.stopLocked(t, tasks, board.Blocked, err.Error())
			continue
		}
		name := cfg.EngineFor(role.Engine, t.Engine)
		eng, ok := cfg.Engines[name]
		if !ok {
			r.stopLocked(t, tasks, board.Blocked, fmt.Sprintf("公司設定裡沒有 %s 這個 AI", name))
			continue
		}
		if !r.Available(eng) {
			r.stopLocked(t, tasks, board.Blocked, fmt.Sprintf("沒安裝 %s，請安裝或改用別的 AI", name))
			continue
		}
		r.startLocked(ctx, t, role, name, eng, dir)
	}
	return nil
}

func afterDone(t *board.Task, tasks []*board.Task) bool {
	for _, id := range t.After {
		if dep := board.Find(tasks, id); dep == nil || dep.Status != board.Done {
			return false
		}
	}
	return true
}

// projectBusyLocked 判斷這個專案現在能不能再開一個任務。
// 依序執行：專案裡有任何任務在跑就不行。
// 唯讀角色可並行：唯讀角色隨時可以開；可改檔的角色要等專案裡沒有其他可改檔的任務。
func (r *Runner) projectBusyLocked(project string, readonly bool) bool {
	parallel := r.C.Cfg.Limits.ProjectMode == config.ModeParallel
	for _, ri := range r.running {
		if ri.Project != project {
			continue
		}
		if !parallel {
			return true
		}
		if !readonly && !ri.ReadOnly {
			return true
		}
	}
	return false
}

func (r *Runner) stopLocked(t *board.Task, tasks []*board.Task, status, why string) {
	t.Status = status
	t.Report = why
	r.discussLocked(t, tasks, "office", why)
	board.Save(r.C.Board(), t)
	r.event(t, status, why)
}

// discussLocked 把一句話記到整個流程第一個任務的討論區。
func (r *Runner) discussLocked(t *board.Task, tasks []*board.Task, who, text string) {
	head := t
	if t.ChainID() != t.ID {
		if h, err := board.Load(r.C.Board(), t.ChainID()); err == nil {
			head = h
		}
	}
	head.AddDiscussion(r.stamp(), who, text)
	if head != t {
		board.Save(r.C.Board(), head)
		if inList := board.Find(tasks, head.ID); inList != nil {
			inList.Discussion = head.Discussion
		}
	}
}

func (r *Runner) startLocked(ctx context.Context, t *board.Task, role *roster.Role, engName string, eng config.Engine, dir string) {
	t.Status = board.Doing
	board.Save(r.C.Board(), t)
	r.attempts[t.ID]++
	attempt := r.attempts[t.ID]
	r.running[t.ID] = &RunInfo{TaskID: t.ID, Project: t.Project, Role: t.Role, Engine: engName, Title: t.Title, ReadOnly: role.Mode == "readonly", Since: r.Now()}
	timeout := r.Timeout
	if timeout == 0 {
		timeout = time.Duration(r.C.Cfg.Limits.TaskTimeoutMinutes) * time.Minute
	}
	tctx, cancel := context.WithTimeout(ctx, timeout)
	r.cancels[t.ID] = cancel
	r.saveRunningLocked()
	r.event(t, "start", fmt.Sprintf("%s（%s）開始：%s", role.Title, engName, t.Title))

	related := r.relatedTasks(t)
	prompt := engine.BuildPrompt(role, r.C.Rules(), t, related)
	logPath := filepath.Join(r.C.Runs(), fmt.Sprintf("%s-%d.log", t.ID, attempt))
	r.wg.Add(1)
	go func() {
		defer r.wg.Done()
		defer cancel()
		before := gitStatus(dir)
		out, err := engine.Run(tctx, eng, role.Mode == "readonly", prompt, dir, logPath)
		changed := diffStatus(before, gitStatus(dir))
		r.finish(ctx, t.ID, role, out, err, tctx.Err(), changed, timeout)
	}()
}

// relatedTasks 是要附給成員看的前一階段回報。
func (r *Runner) relatedTasks(t *board.Task) []*board.Task {
	var out []*board.Task
	ids := append([]string{}, t.After...)
	if t.Parent != "" {
		ids = append([]string{t.Parent}, ids...)
	}
	for _, id := range ids {
		if rt, err := board.Load(r.C.Board(), id); err == nil {
			out = append(out, rt)
		}
	}
	return out
}

func (r *Runner) finish(parent context.Context, id string, role *roster.Role, out string, runErr, ctxErr error, changed []string, timeout time.Duration) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.running, id)
	delete(r.cancels, id)
	defer r.saveRunningLocked()

	tasks, _ := board.LoadAll(r.C.Board())
	t := board.Find(tasks, id)
	if t == nil || t.Status != board.Doing {
		return // 任務被取消或改掉了，不覆蓋
	}
	if parent.Err() != nil {
		t.Status = board.Todo
		r.discussLocked(t, tasks, "office", "排程器停止，這個任務重新排入佇列")
		board.Save(r.C.Board(), t)
		return
	}
	retry := func(why string) {
		if r.attempts[id] <= r.C.Cfg.Limits.RetryOnCrash {
			t.Status = board.Todo
			r.discussLocked(t, tasks, "office", why+"，自動重試")
			board.Save(r.C.Board(), t)
			r.event(t, "retry", why)
			return
		}
		r.stopLocked(t, tasks, board.Failed, why+"\n\n最後的輸出：\n"+report.Tail(out, 50))
	}
	if errors.Is(ctxErr, context.DeadlineExceeded) {
		retry(fmt.Sprintf("超過 %s 沒完成", timeout.Round(time.Second)))
		return
	}
	rep, ok := report.Parse(out)
	if !ok {
		if runErr != nil {
			retry("AI 工具異常結束：" + runErr.Error())
			return
		}
		r.stopLocked(t, tasks, board.Blocked, "成員沒有印出回報區塊。\n\n最後的輸出：\n"+report.Tail(out, 50))
		return
	}
	if t.Role == roster.Recruiter && t.Target != "" {
		r.finishResearchLocked(t, tasks, rep, out)
		return
	}
	body := rep.Body
	if len(changed) > 0 {
		body += "\n\n### 這次改動的檔案\n" + strings.Join(changed, "\n")
	}
	t.Report = body
	res := handoff.Next(handoff.Input{Task: t, Report: rep, Checks: role.Checks, MaxRounds: r.C.Cfg.Handoff.MaxRounds, Tasks: tasks})
	applyLocked(r.C, t, tasks, res, t.Role, r.stamp())
	r.event(t, res.Status, fmt.Sprintf("%s：%s", role.Title, res.Summary))
}

// finishResearchLocked 職務研究完成：保存研究報告與角色檔，依設定送核准或直接加入。
func (r *Runner) finishResearchLocked(t *board.Task, tasks []*board.Task, rep *report.Report, out string) {
	if rep.Result != "done" {
		status := board.Blocked
		if rep.Result == "needs-boss" {
			status = board.NeedsBoss
		}
		r.stopLocked(t, tasks, status, rep.Summary+"\n\n"+rep.Body)
		return
	}
	text, ok := report.RoleFile(out)
	if !ok {
		r.stopLocked(t, tasks, board.Blocked, "職務研究的輸出缺少角色檔（"+report.RoleBegin+"）。")
		return
	}
	if err := roster.SaveResearch(r.C.Dir, t.Target, rep.Body); err != nil {
		r.stopLocked(t, tasks, board.Blocked, "無法保存研究報告："+err.Error())
		return
	}
	if err := roster.Propose(r.C.Dir, t.Target, text); err != nil {
		r.stopLocked(t, tasks, board.Blocked, "角色檔不符合格式："+err.Error())
		return
	}
	t.Report = rep.Body
	if r.C.Cfg.Hiring == "auto" {
		if err := roster.Approve(r.C.Dir, t.Target); err != nil {
			r.stopLocked(t, tasks, board.Blocked, err.Error())
			return
		}
		t.Status = board.Done
		r.discussLocked(t, tasks, t.Role, "職務研究完成，已新增成員 "+t.Target)
		board.Save(r.C.Board(), t)
		r.event(t, "role", "職務研究完成，已新增成員 "+t.Target)
		return
	}
	t.Status = board.NeedsBoss
	r.discussLocked(t, tasks, t.Role, "職務研究完成，待核准新增成員 "+t.Target)
	board.Save(r.C.Board(), t)
	r.event(t, "role", "職務研究完成，待核准新增成員 "+t.Target)
}

// Apply 套用移交結果：改狀態、開新任務、記討論。指令（使用者確認、修改）也用這個。
func Apply(c *company.Company, t *board.Task, res handoff.Result, who string) error {
	tasks, _ := board.LoadAll(c.Board())
	if cur := board.Find(tasks, t.ID); cur != nil {
		*cur = *t
		t = cur
	}
	applyLocked(c, t, tasks, res, who, time.Now().Format("2006-01-02 15:04"))
	return nil
}

func applyLocked(c *company.Company, t *board.Task, tasks []*board.Task, res handoff.Result, who, now string) {
	t.Status = res.Status
	head := t
	if h := board.Find(tasks, t.ChainID()); h != nil {
		head = h
	}
	for _, line := range res.Discussion {
		head.AddDiscussion(now, who, line)
	}
	board.Save(c.Board(), t)
	if head != t {
		if st, ok := res.Updates[head.ID]; ok {
			head.Status = st
			delete(res.Updates, head.ID)
		}
		board.Save(c.Board(), head)
	}
	for id, st := range res.Updates {
		if other := board.Find(tasks, id); other != nil && other != t {
			other.Status = st
			board.Save(c.Board(), other)
		}
	}
	for _, nt := range res.NewTasks {
		nt.ID = board.NextID(c.Board())
		nt.Status = board.Todo
		nt.Created = now
		if nt.Round == 0 {
			nt.Round = 1
		}
		board.Save(c.Board(), nt)
		events.Append(c.Log(), events.Event{Task: nt.ID, Project: nt.Project, Role: nt.Role, Kind: "new", Text: fmt.Sprintf("新任務交給 %s：%s", nt.Role, nt.Title)})
	}
}

// Cancel 停掉正在跑的任務。
func (r *Runner) Cancel(id string) {
	r.mu.Lock()
	cancel := r.cancels[id]
	r.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

// Wait 等所有指派的任務結束。
func (r *Runner) Wait() { r.wg.Wait() }

func gitStatus(dir string) map[string]bool {
	if _, err := os.Stat(filepath.Join(dir, ".git")); err != nil {
		return nil
	}
	out, err := exec.Command("git", "-C", dir, "status", "--porcelain").Output()
	if err != nil {
		return nil
	}
	set := map[string]bool{}
	for _, line := range strings.Split(strings.TrimRight(string(out), "\n"), "\n") {
		if line != "" {
			set[line] = true
		}
	}
	return set
}

func diffStatus(before, after map[string]bool) []string {
	var out []string
	for line := range after {
		if !before[line] {
			out = append(out, line)
		}
	}
	sort.Strings(out)
	return out
}
