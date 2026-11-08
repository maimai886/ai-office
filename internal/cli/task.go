package cli

import (
	"fmt"
	"os"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/maimai886/ai-office/internal/board"
	"github.com/maimai886/ai-office/internal/company"
	"github.com/maimai886/ai-office/internal/events"
	"github.com/maimai886/ai-office/internal/handoff"
	"github.com/maimai886/ai-office/internal/roster"
	"github.com/maimai886/ai-office/internal/runner"
)

func now() string { return time.Now().Format("2006-01-02 15:04") }

// checkSteps 流程順序裡的每個角色都要在成員名單裡（boss 除外）。
func checkSteps(co *company.Company, steps []string) error {
	for _, s := range steps {
		if s == handoff.Boss {
			continue
		}
		if _, err := roster.Get(co.Dir, s); err != nil {
			return fmt.Errorf("%s 不在成員名單中（目前成員：%s）。請先執行 office role add %s", s, hiredNames(co), s)
		}
	}
	return nil
}

func hiredNames(co *company.Company) string {
	hired, _ := roster.Hired(co.Dir)
	var names []string
	for _, r := range hired {
		names = append(names, r.Name)
	}
	return strings.Join(names, "、")
}

func cmdTask(c *ctx, co *company.Company, args []string) error {
	if len(args) == 0 {
		return usageError{"用法：office task add|list|show|reply|approve|retry|cancel"}
	}
	flags, pos := parse(args[1:], "all")
	load := func() (*board.Task, error) {
		if len(pos) < 1 {
			return nil, usageError{"請提供任務編號，例如 T0007"}
		}
		return board.Load(co.Board(), strings.ToUpper(pos[0]))
	}
	switch args[0] {
	case "add":
		return taskAdd(c, co, flags)
	case "list":
		tasks, errs := board.LoadAll(co.Board())
		w := tabwriter.NewWriter(c.out, 0, 2, 2, ' ', 0)
		fmt.Fprintln(w, "編號\t狀態\t專案\t角色\t標題")
		n := 0
		for _, t := range tasks {
			if (flags["project"] != "" && t.Project != flags["project"]) || (flags["status"] != "" && t.Status != flags["status"]) {
				continue
			}
			if flags["all"] != "true" && flags["status"] == "" && !t.Open() {
				continue
			}
			n++
			fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\n", t.ID, board.StatusText[t.Status], t.Project, t.Role, t.Title)
		}
		w.Flush()
		if n == 0 {
			c.printf("（沒有符合條件的任務；已完成的任務需加上 --all 才會列出）\n")
		}
		for _, e := range errs {
			c.printf("格式錯誤：%v\n", e)
		}
	case "show":
		t, err := load()
		if err != nil {
			return err
		}
		data, err := os.ReadFile(t.Path)
		if err != nil {
			return err
		}
		c.printf("%s", data)
	case "reply":
		if len(pos) < 1 {
			return usageError{"請提供任務編號，例如 T0007"}
		}
		if _, err := load(); err != nil {
			return err
		}
		text := strings.TrimSpace(strings.Join(pos[1:], " "))
		if text == "" {
			var err error
			if text, err = readBody(c, flags); err != nil || strings.TrimSpace(text) == "" {
				return usageError{"用法：office task reply <編號> <使用者的回答或修改意見>"}
			}
		}
		msg, err := TaskAction(co, "reply", pos[0], text)
		if err != nil {
			return err
		}
		c.printf("%s\n", msg)
	case "approve", "retry", "cancel":
		if len(pos) < 1 {
			return usageError{"請提供任務編號，例如 T0007"}
		}
		msg, err := TaskAction(co, args[0], pos[0], "")
		if err != nil {
			return err
		}
		c.printf("%s\n", msg)
	default:
		return usageError{"用法：office task add|list|show|reply|approve|retry|cancel"}
	}
	return nil
}

func nextHint(res handoff.Result) string {
	if len(res.NewTasks) > 0 {
		return "交給 " + res.NewTasks[0].Role + " 繼續。"
	}
	if res.Status == board.Done {
		return "流程完成。"
	}
	return ""
}

// addDiscussion 記到整個流程第一個任務，然後存檔。
func addDiscussion(co *company.Company, t *board.Task, who, text string) {
	head := t
	if t.ChainID() != t.ID {
		if h, err := board.Load(co.Board(), t.ChainID()); err == nil {
			head = h
		}
	}
	head.AddDiscussion(now(), who, text)
	if head != t {
		board.Save(co.Board(), head)
	}
	board.Save(co.Board(), t)
	events.Append(co.Log(), events.Event{Task: t.ID, Project: t.Project, Role: who, Kind: "boss", Text: text})
}

func taskAdd(c *ctx, co *company.Company, flags map[string]string) error {
	role := flags["role"]
	then := splitList(flags["then"])
	if wf := flags["workflow"]; wf != "" {
		w, err := roster.GetWorkflow(co.Dir, wf)
		if err != nil {
			return err
		}
		if role == "" {
			role = w.Steps[0]
			if _, ok := flags["then"]; !ok {
				then = w.Steps[1:]
			}
		} else if _, ok := flags["then"]; !ok {
			then = w.Steps
			if len(then) > 0 && then[0] == role {
				then = then[1:]
			}
		}
	}
	title := strings.TrimSpace(flags["title"])
	if role == "" || title == "" {
		return usageError{"用法：office task add --project P --role R --title T [--then a,b] [--workflow W] [--body 內容 | --body-file 檔案或 -]"}
	}
	if err := checkSteps(co, append([]string{role}, then...)); err != nil {
		return err
	}
	if role == handoff.Boss {
		return fmt.Errorf("第一階段不能是 boss（使用者確認）")
	}
	if p := flags["project"]; p != "" {
		if _, ok := co.Cfg.Project(p); !ok {
			var names []string
			for _, pr := range co.Cfg.Projects {
				names = append(names, pr.Name)
			}
			return fmt.Errorf("專案 %s 尚未登記（已登記：%s）", p, strings.Join(names, "、"))
		}
	}
	tasks, _ := board.LoadAll(co.Board())
	after := splitList(strings.ToUpper(flags["after"]))
	for _, id := range after {
		if board.Find(tasks, id) == nil {
			return fmt.Errorf("--after 指定的任務 %s 不存在", id)
		}
	}
	body, err := readBody(c, flags)
	if err != nil {
		return err
	}
	by := flags["by"]
	if by == "" {
		by = "ceo"
	}
	t := &board.Task{
		ID: board.NextID(co.Board()), Title: title, Project: flags["project"], Role: role, Engine: flags["engine"],
		Status: board.Todo, Then: then, After: after, Round: 1, Created: now(), CreatedBy: by, Brief: strings.TrimSpace(body),
	}
	if err := board.Save(co.Board(), t); err != nil {
		return err
	}
	events.Append(co.Log(), events.Event{Task: t.ID, Project: t.Project, Role: role, Kind: "new", Text: fmt.Sprintf("新任務交給 %s：%s", role, title)})
	chain := role
	if len(then) > 0 {
		chain += " → " + strings.Join(then, " → ")
	}
	c.printf("已建立 %s：%s（%s）\n", t.ID, title, chain)
	return nil
}

// TaskAction 是 reply、approve、retry、cancel 的共用邏輯，指令和 Telegram 機器人都用它，回傳要給使用者看的結果。
func TaskAction(co *company.Company, action, id, text string) (string, error) {
	t, err := board.Load(co.Board(), strings.ToUpper(strings.TrimSpace(id)))
	if err != nil {
		return "", err
	}
	switch action {
	case "reply":
		if strings.TrimSpace(text) == "" {
			return "", usageError{"用法：office task reply <編號> <使用者的回答或修改意見>"}
		}
		return taskReply(co, t, text)
	case "approve":
		if t.Status != board.NeedsBoss || len(t.Then) == 0 || t.Then[0] != handoff.Boss {
			return "", fmt.Errorf("%s 目前不是待確認狀態（目前狀態：%s）。回覆問題請使用 office task reply", t.ID, board.StatusText[t.Status])
		}
		tasks, _ := board.LoadAll(co.Board())
		res := handoff.BossApprove(t, tasks)
		runner.Apply(co, t, res, "boss")
		return fmt.Sprintf("%s 已確認。%s", t.ID, nextHint(res)), nil
	case "retry":
		if t.Status != board.Blocked && t.Status != board.Failed {
			return "", fmt.Errorf("%s 目前狀態為「%s」，僅受阻或失敗的任務可以重新執行", t.ID, board.StatusText[t.Status])
		}
		t.Status = board.Todo
		addDiscussion(co, t, "boss", "使用者要求重新執行")
		return fmt.Sprintf("%s 已重新排入佇列", t.ID), nil
	case "cancel":
		if !t.Open() {
			return "", fmt.Errorf("%s 已結束", t.ID)
		}
		t.Status = board.Failed
		t.Report = "使用者已取消"
		addDiscussion(co, t, "boss", "使用者已取消此任務")
		return fmt.Sprintf("已取消 %s（執行中的程序將在數秒內停止）", t.ID), nil
	}
	return "", usageError{"不認得的動作：" + action + "，可用 reply、approve、retry、cancel"}
}

func taskReply(co *company.Company, t *board.Task, text string) (string, error) {
	if t.Status == board.NeedsBoss && len(t.Then) > 0 && t.Then[0] == handoff.Boss {
		role, _ := roster.Get(co.Dir, t.Role)
		checks := role != nil && role.Checks
		tasks, _ := board.LoadAll(co.Board())
		res := handoff.BossRevise(t, tasks, text, checks, co.Cfg.Handoff.MaxRounds+1)
		runner.Apply(co, t, res, "boss")
		return fmt.Sprintf("已將修改意見移交給 %s（%s）", res.NewTasks[0].Role, res.NewTasks[0].Title), nil
	}
	if !t.Open() {
		return "", fmt.Errorf("%s 已結束", t.ID)
	}
	t.Brief = strings.TrimSpace(t.Brief) + "\n\n### 使用者回覆（" + now() + "）\n" + text
	if t.Status == board.NeedsBoss || t.Status == board.Blocked {
		t.Status = board.Todo
	}
	addDiscussion(co, t, "boss", "使用者回覆："+text)
	return fmt.Sprintf("已記錄回覆至 %s，%s", t.ID, map[bool]string{true: "任務已重新排入佇列", false: "將於下次執行時提供給成員"}[t.Status == board.Todo]), nil
}
