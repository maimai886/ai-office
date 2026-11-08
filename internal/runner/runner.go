// Package runner 是排程器：看任務清單、指派、收回報、照流程順序開下一階段。
package runner

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/maimai886/ai-office/internal/board"
	"github.com/maimai886/ai-office/internal/chat"
	"github.com/maimai886/ai-office/internal/company"
	"github.com/maimai886/ai-office/internal/config"
	"github.com/maimai886/ai-office/internal/engine"
	"github.com/maimai886/ai-office/internal/events"
	"github.com/maimai886/ai-office/internal/handoff"
	"github.com/maimai886/ai-office/internal/journal"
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
	Kind     string    `json:"kind,omitempty"`
	Resumed  bool      `json:"resumed,omitempty"` // 這次是接續上次的對話
}

type Runner struct {
	C *company.Company
	// Timeout 不是零時取代設定檔的任務時限，測試用。
	Timeout   time.Duration
	Available func(config.Engine) bool
	Now       func() time.Time

	mu       sync.Mutex // 保護 running、attempts、聊天游標，也讓寫任務清單一次只有一個人
	running  map[string]*RunInfo
	cancels  map[string]context.CancelFunc
	attempts map[string]int // 算重試次數
	wg       sync.WaitGroup

	chatSeen     string          // 聊天室已經看過的最後一則訊息編號
	chatLoaded   bool            // chatSeen 讀過檔了沒
	capNoted     map[string]bool // 已經說過上限的對話串，避免重複發系統訊息
	schedBadSaid bool            // 定時任務檔格式錯誤的提示發過了沒
}

func New(c *company.Company) *Runner {
	return &Runner{
		C: c, Available: engine.Available, Now: time.Now,
		running: map[string]*RunInfo{}, cancels: map[string]context.CancelFunc{}, attempts: map[string]int{},
		capNoted: map[string]bool{},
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
			r.save(t)
		}
	}
	r.saveRunningLocked()
	return nil
}

// tickLoadedHook 測試用，在 Tick 讀完任務清單後呼叫。
var tickLoadedHook func(r *Runner)

// Tick 掃一次任務清單，把可以開始的任務指派，不等它們完成。
func (r *Runner) Tick(ctx context.Context) error {
	// 讀設定和任務清單都要在鎖裡，不然 finish 剛存的結果會被這份舊清單蓋掉
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.C.Reload(); err != nil {
		return err
	}
	cfg := r.C.Cfg
	tasks, _ := board.LoadAll(r.C.Board())
	if tickLoadedHook != nil {
		tickLoadedHook(r)
	}
	priority := map[string]int{}
	for _, p := range cfg.Projects {
		if p.Priority == "high" {
			priority[p.Name] = 1
		}
	}
	// 使用者用指令取消或改掉的任務：停掉正在做的成員
	for id, cancel := range r.cancels {
		if t := board.Find(tasks, id); t == nil || t.Status != board.Doing {
			cancel()
		}
	}
	r.wakeWaitingLocked(tasks)
	tasks = r.dispatchChatLocked(tasks)
	tasks = r.runSchedulesLocked(tasks)

	var todo []*board.Task
	for _, t := range tasks {
		// 存成「進行中」失敗時任務檔還是待派，正在跑的就別再派一次
		if t.Status == board.Todo && r.running[t.ID] == nil {
			todo = append(todo, t)
		}
	}
	sort.SliceStable(todo, func(i, j int) bool {
		if priority[todo[i].Project] != priority[todo[j].Project] {
			return priority[todo[i].Project] > priority[todo[j].Project]
		}
		return todo[i].ID < todo[j].ID
	})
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
		// 聊天回覆不跟專案裡的任務搶位置
		if t.Kind != board.KindChatReply && r.projectBusyLocked(t.Project, readOnly(t, role)) {
			continue
		}
		dir, err := r.workDir(t)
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
		r.startLocked(ctx, t, tasks, role, name, eng, dir)
	}
	return nil
}

// workDir 決定成員在哪個資料夾工作。聊天回覆用 log/chat-work 這個空資料夾，
// 提示裡已經有它需要的一切，也不讓唯讀的 AI 讀到公司資料夾裡的 secrets.json。
func (r *Runner) workDir(t *board.Task) (string, error) {
	if t.Kind != board.KindChatReply {
		return r.C.ProjectDir(t.Project)
	}
	dir := filepath.Join(r.C.Log(), "chat-work")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("無法建立聊天回覆的工作資料夾：%v", err)
	}
	return dir, nil
}

// readOnly 聊天回覆和回答問題一律只讀。
func readOnly(t *board.Task, role *roster.Role) bool {
	return role.Mode == "readonly" || t.Kind == board.KindChatReply || t.Kind == board.KindQuestion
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
		if ri.Project != project || ri.Kind == board.KindChatReply {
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
	r.save(t)
	r.event(t, status, why)
	if t.Kind != board.KindChatReply {
		first, _, _ := strings.Cut(strings.TrimSpace(why), "\n")
		r.Say("system", fmt.Sprintf("%s 的任務「%s」%s：%s", t.Role, t.Title, board.StatusText[status], first), "", t.ID, chat.KindSystem)
	}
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
		r.save(head)
		if inList := board.Find(tasks, head.ID); inList != nil {
			inList.Discussion = head.Discussion
		}
	}
}

func (r *Runner) startLocked(ctx context.Context, t *board.Task, tasks []*board.Task, role *roster.Role, engName string, eng config.Engine, dir string) {
	readonly := readOnly(t, role)
	timeout := r.C.Cfg.Limits.TaskTimeoutMinutes
	switch t.Kind {
	case board.KindChatReply:
		timeout = 5
	case board.KindQuestion:
		timeout = 10
	}
	limit := time.Duration(timeout) * time.Minute
	if r.Timeout != 0 {
		limit = r.Timeout
	}
	prompt, extra, resumed := r.promptLocked(t, tasks, role, eng)

	t.Status = board.Doing
	r.save(t)
	r.attempts[t.ID]++
	r.running[t.ID] = &RunInfo{TaskID: t.ID, Project: t.Project, Role: t.Role, Engine: engName, Title: t.Title, ReadOnly: readonly, Since: r.Now(), Kind: t.Kind, Resumed: resumed}
	tctx, cancel := context.WithTimeout(ctx, limit)
	r.cancels[t.ID] = cancel
	r.saveRunningLocked()
	r.event(t, "start", fmt.Sprintf("%s（%s）開始：%s", role.Title, engName, t.Title))
	if t.Kind != board.KindChatReply {
		r.Say("system", fmt.Sprintf("%s開始：%s", role.Title, t.Title), "", t.ID, chat.KindSystem)
	}

	started := r.Now()
	kind := t.Kind
	if kind == "" {
		kind = "work"
	}
	logPath := journal.NewPath(r.C.Runs(), t.ID, t.Role, started)
	var logw io.Writer = io.Discard
	var logFile io.WriteCloser
	head := journal.Entry{Task: t.ID, Project: t.Project, Role: t.Role, Engine: engName, Session: t.Session,
		Kind: kind, Start: started.Format(journal.TimeLayout), Resumed: resumed}
	if f, err := journal.Begin(logPath, head, prompt); err != nil {
		r.event(t, "log-error", "無法建立工作日誌："+err.Error())
	} else {
		logFile, logw = f, f
	}
	r.wg.Add(1)
	go func() {
		defer r.wg.Done()
		defer cancel()
		before := gitStatus(dir)
		out, err := engine.Run(tctx, eng, readonly, prompt, dir, logw, extra)
		if logFile != nil {
			logFile.Close()
		}
		changed := diffStatus(before, gitStatus(dir))
		r.finish(ctx, t.ID, role, out, err, tctx.Err(), changed, limit)
		if logFile != nil {
			if err := journal.Finish(logPath, r.Now(), r.resultOf(t.ID), changedFiles(changed)); err != nil {
				r.event(t, "log-error", "無法更新工作日誌："+err.Error())
			}
		}
	}()
}

// resultOf 讀任務現在的狀態，當作這次執行寫進日誌的結果。
func (r *Runner) resultOf(id string) string {
	r.mu.Lock()
	defer r.mu.Unlock()
	t, err := board.Load(r.C.Board(), id)
	if err != nil {
		return "removed"
	}
	switch t.Status {
	case board.Waiting:
		return "asking"
	case board.Todo:
		return "retry"
	case board.Doing:
		return "stopped"
	}
	return t.Status
}

// changedFiles 把 git status --porcelain 的行縮成檔名。
func changedFiles(lines []string) []string {
	var out []string
	for _, l := range lines {
		if len(l) > 3 {
			l = l[3:]
		}
		out = append(out, strings.TrimSpace(l))
	}
	return out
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
	var ri RunInfo
	if p := r.running[id]; p != nil {
		ri = *p
	}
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
		r.save(t)
		return
	}
	if t.Kind == board.KindChatReply {
		r.finishChatLocked(t, role, out)
		return
	}
	if t.Kind == board.KindQuestion {
		defer r.questionClosedLocked(t, tasks)
	}
	retry := func(why string) {
		if r.attempts[id] <= r.C.Cfg.Limits.RetryOnCrash {
			t.Status = board.Todo
			r.discussLocked(t, tasks, "office", why+"，自動重試")
			r.save(t)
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
	if !ok && ri.Resumed {
		r.resumeFailedLocked(t, tasks)
		return
	}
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
	if t.Kind == board.KindQuestion {
		r.finishQuestionLocked(t, tasks, rep)
		return
	}
	cfg := r.C.Cfg
	res := handoff.Next(handoff.Input{Task: t, Report: rep, Checks: role.Checks, MaxRounds: cfg.Handoff.MaxRounds, Tasks: tasks,
		AskMax: cfg.Chat.AskMax, Hired: hiredNames(r.C.Dir)})
	applyLocked(r.C, t, tasks, res, t.Role, r.stamp())
	r.event(t, res.Status, fmt.Sprintf("%s：%s", role.Title, res.Summary))
	if res.WaitFor {
		r.waitForAnswerLocked(t, res, rep)
		return
	}
	r.announceLocked(t, role, res)
}

// announceLocked 任務結束後在聊天室寫一則系統通知。
func (r *Runner) announceLocked(t *board.Task, role *roster.Role, res handoff.Result) {
	var text string
	switch res.Status {
	case board.Done:
		text = fmt.Sprintf("%s完成：%s", role.Title, t.Title)
	case board.Review:
		next := ""
		for _, nt := range res.NewTasks {
			next = nt.Role
		}
		text = fmt.Sprintf("%s完成：%s，交給 %s", role.Title, t.Title, next)
	case board.Blocked:
		text = fmt.Sprintf("%s受阻：%s", role.Title, res.Summary)
	case board.NeedsBoss:
		text = fmt.Sprintf("%s等老闆決定：%s", role.Title, res.Summary)
	default:
		return
	}
	r.Say("system", text, "", t.ID, chat.KindSystem)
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
		r.save(t)
		r.event(t, "role", "職務研究完成，已新增成員 "+t.Target)
		return
	}
	t.Status = board.NeedsBoss
	r.discussLocked(t, tasks, t.Role, "職務研究完成，待核准新增成員 "+t.Target)
	r.save(t)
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
	saveTask(c, t)
	if head != t {
		if st, ok := res.Updates[head.ID]; ok {
			head.Status = st
			delete(res.Updates, head.ID)
		}
		saveTask(c, head)
	}
	for id, st := range res.Updates {
		if other := board.Find(tasks, id); other != nil && other != t {
			other.Status = st
			saveTask(c, other)
		}
	}
	for _, nt := range res.NewTasks {
		nt.Status = board.Todo
		nt.Created = now
		if nt.Round == 0 {
			nt.Round = 1
		}
		if err := board.Create(c.Board(), nt); err != nil {
			events.Append(c.Log(), events.Event{Project: nt.Project, Role: nt.Role, Kind: "error", Text: "無法建立新任務：" + err.Error()})
			continue
		}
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
