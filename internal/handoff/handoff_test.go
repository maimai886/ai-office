package handoff

import (
	"reflect"
	"strings"
	"testing"

	"github.com/maimai886/ai-office/internal/board"
	"github.com/maimai886/ai-office/internal/report"
)

func rep(result string, issues int, has bool) *report.Report {
	return &report.Report{Result: result, Summary: "摘要", Issues: issues, HasIssues: has, Body: "意見內容"}
}

// apply 模擬排程器：套用狀態變更、替新任務編號。
func apply(tasks []*board.Task, cur *board.Task, res Result, next *int) []*board.Task {
	cur.Status = res.Status
	for id, st := range res.Updates {
		board.Find(tasks, id).Status = st
	}
	for _, nt := range res.NewTasks {
		*next++
		nt.ID = "T" + string(rune('0'+*next))
		nt.Status = board.Todo
		tasks = append(tasks, nt)
	}
	return tasks
}

func TestWriterEditorBossChain(t *testing.T) {
	n := 1
	writer := &board.Task{ID: "T1", Project: "wedding", Role: "writer", Then: []string{"editor", "boss"}, Round: 1, Brief: "寫邀請信", Status: board.Doing}
	tasks := []*board.Task{writer}

	res := Next(Input{Task: writer, Report: rep("done", 0, false), Checks: false, MaxRounds: 3, Tasks: tasks})
	if res.Status != board.Review || len(res.NewTasks) != 1 {
		t.Fatalf("寫手完成應該交給編輯: %+v", res)
	}
	ed := res.NewTasks[0]
	if ed.Role != "editor" || !reflect.DeepEqual(ed.Then, []string{"boss"}) || ed.Parent != "T1" || ed.Chain != "T1" || ed.Project != "wedding" {
		t.Fatalf("下一階段不對: %+v", ed)
	}
	tasks = apply(tasks, writer, res, &n)

	ed.Status = board.Doing
	res = Next(Input{Task: ed, Report: rep("done", 2, true), Checks: true, MaxRounds: 3, Tasks: tasks})
	if res.Status != board.Done || len(res.NewTasks) != 1 {
		t.Fatalf("編輯有問題應該退回: %+v", res)
	}
	fix := res.NewTasks[0]
	if fix.Role != "writer" || fix.Round != 2 || !reflect.DeepEqual(fix.Then, []string{"editor", "boss"}) || fix.Chain != "T1" {
		t.Fatalf("修正任務不對: %+v", fix)
	}
	tasks = apply(tasks, ed, res, &n)

	fix.Status = board.Doing
	res = Next(Input{Task: fix, Report: rep("done", 0, false), Checks: false, MaxRounds: 3, Tasks: tasks})
	ed2 := res.NewTasks[0]
	tasks = apply(tasks, fix, res, &n)

	ed2.Status = board.Doing
	res = Next(Input{Task: ed2, Report: rep("done", 0, true), Checks: true, MaxRounds: 3, Tasks: tasks})
	if res.Status != board.NeedsBoss || len(res.NewTasks) != 0 {
		t.Fatalf("編輯通過、下一階段是使用者，應該待決策: %+v", res)
	}
	tasks = apply(tasks, ed2, res, &n)

	res = BossApprove(ed2, tasks)
	if res.Status != board.Done {
		t.Fatalf("使用者確認後應該結束: %+v", res)
	}
	tasks = apply(tasks, ed2, res, &n)
	for _, task := range tasks {
		if task.Status != board.Done {
			t.Errorf("%s 應該 done，現在是 %s", task.ID, task.Status)
		}
	}
}

func TestMissingIssuesCountsAsProblem(t *testing.T) {
	parent := &board.Task{ID: "T1", Role: "engineer", Round: 1}
	rv := &board.Task{ID: "T2", Role: "reviewer", Parent: "T1", Chain: "T1", Round: 1}
	res := Next(Input{Task: rv, Report: rep("done", 0, false), Checks: true, MaxRounds: 3, Tasks: []*board.Task{parent, rv}})
	if len(res.NewTasks) != 1 || res.NewTasks[0].Role != "engineer" {
		t.Fatalf("沒寫 issues 應該當作有問題: %+v", res)
	}
}

func TestMaxRounds(t *testing.T) {
	parent := &board.Task{ID: "T1", Role: "engineer", Round: 3}
	rv := &board.Task{ID: "T2", Role: "reviewer", Parent: "T1", Chain: "T1", Round: 3}
	res := Next(Input{Task: rv, Report: rep("done", 1, true), Checks: true, MaxRounds: 3, Tasks: []*board.Task{parent, rv}})
	if res.Status != board.NeedsBoss || len(res.NewTasks) != 0 {
		t.Fatalf("超過上限應該待決策: %+v", res)
	}
}

func TestCheckerWithoutParentGoesToBoss(t *testing.T) {
	rv := &board.Task{ID: "T1", Role: "reviewer", Round: 1}
	res := Next(Input{Task: rv, Report: rep("done", 1, true), Checks: true, MaxRounds: 3, Tasks: []*board.Task{rv}})
	if res.Status != board.NeedsBoss {
		t.Fatalf("沒有上一階段可以退回，應該待決策: %+v", res)
	}
}

func TestEmptyThenFinishesChain(t *testing.T) {
	head := &board.Task{ID: "T1", Role: "engineer", Status: board.Review, Round: 1}
	rv := &board.Task{ID: "T2", Role: "reviewer", Parent: "T1", Chain: "T1", Round: 1}
	res := Next(Input{Task: rv, Report: rep("done", 0, true), Checks: true, MaxRounds: 3, Tasks: []*board.Task{head, rv}})
	if res.Status != board.Done || res.Updates["T1"] != board.Done {
		t.Fatalf("移交走完應該整個流程 done: %+v", res)
	}
}

func TestBlockedAndNeedsBoss(t *testing.T) {
	task := &board.Task{ID: "T1", Role: "engineer", Then: []string{"reviewer"}}
	if r := Next(Input{Task: task, Report: rep("blocked", 0, false)}); r.Status != board.Blocked || len(r.NewTasks) != 0 {
		t.Fatalf("%+v", r)
	}
	if r := Next(Input{Task: task, Report: rep("needs-boss", 0, false)}); r.Status != board.NeedsBoss {
		t.Fatalf("%+v", r)
	}
}

func TestNewTaskRequests(t *testing.T) {
	task := &board.Task{ID: "T1", Project: "shop", Role: "engineer"}
	r := rep("done", 0, false)
	r.NewTasks = []report.Task{{Role: "researcher", Title: "查退款規則", Body: "比較"}}
	res := Next(Input{Task: task, Report: r, MaxRounds: 3, Tasks: []*board.Task{task}})
	if len(res.NewTasks) != 1 || res.NewTasks[0].Role != "researcher" || res.NewTasks[0].Parent != "T1" || res.NewTasks[0].Project != "shop" || len(res.NewTasks[0].Then) != 0 {
		t.Fatalf("%+v", res.NewTasks)
	}
}

func TestBossRevise(t *testing.T) {
	writer := &board.Task{ID: "T1", Role: "writer", Round: 1, Brief: "寫信"}
	ed := &board.Task{ID: "T2", Role: "editor", Parent: "T1", Chain: "T1", Then: []string{"boss"}, Round: 1, Status: board.NeedsBoss}
	res := BossRevise(ed, []*board.Task{writer, ed}, "語氣再輕鬆一點", true, 3)
	if len(res.NewTasks) != 1 {
		t.Fatalf("%+v", res)
	}
	fix := res.NewTasks[0]
	if fix.Role != "writer" || !reflect.DeepEqual(fix.Then, []string{"editor", "boss"}) || fix.Round != 2 {
		t.Fatalf("%+v", fix)
	}
	designer := &board.Task{ID: "T3", Role: "designer", Then: []string{"boss"}, Round: 1, Status: board.NeedsBoss}
	res = BossRevise(designer, []*board.Task{designer}, "換成藍色", false, 3)
	if res.NewTasks[0].Role != "designer" || !reflect.DeepEqual(res.NewTasks[0].Then, []string{"boss"}) {
		t.Fatalf("%+v", res.NewTasks[0])
	}
}

func askRep(to, q string) *report.Report {
	return &report.Report{Result: "asking", Summary: "要問", AskTo: to, Question: q}
}

func TestAskCreatesQuestionTask(t *testing.T) {
	cur := &board.Task{ID: "T1", Project: "p", Role: "writer", Then: []string{"editor"}, Status: board.Doing}
	res := Next(Input{Task: cur, Report: askRep("designer", "按鈕顏色？\n第二行"), AskMax: 3, Hired: []string{"designer"}, Tasks: []*board.Task{cur}})
	if res.Status != board.Waiting || !res.WaitFor || len(res.NewTasks) != 1 {
		t.Fatalf("應該等回答: %+v", res)
	}
	q := res.NewTasks[0]
	if q.Kind != board.KindQuestion || q.Role != "designer" || q.Project != "p" || q.Parent != "T1" ||
		q.Title != "回答 writer 的問題：按鈕顏色？" || q.Brief != "按鈕顏色？\n第二行" || q.CreatedBy != "writer" || q.Round != 1 {
		t.Fatalf("問題任務不對: %+v", q)
	}
	if len(res.Discussion) != 1 || res.Discussion[0] != "writer 問 designer：按鈕顏色？\n第二行" {
		t.Fatalf("討論不對: %v", res.Discussion)
	}
}

func TestAskTitleTruncatesByRune(t *testing.T) {
	cur := &board.Task{ID: "T1", Role: "writer"}
	q30 := strings.Repeat("字", 30)
	res := Next(Input{Task: cur, Report: askRep("designer", q30), AskMax: 3, Hired: []string{"designer"}})
	if res.NewTasks[0].Title != "回答 writer 的問題："+q30 {
		t.Fatalf("剛好 30 字不該截: %q", res.NewTasks[0].Title)
	}
	res = Next(Input{Task: cur, Report: askRep("designer", q30+"字"), AskMax: 3, Hired: []string{"designer"}})
	if res.NewTasks[0].Title != "回答 writer 的問題："+q30+"…" {
		t.Fatalf("31 字要截: %q", res.NewTasks[0].Title)
	}
}

func TestAskNotHiredNeedsBoss(t *testing.T) {
	cur := &board.Task{ID: "T1", Role: "writer"}
	res := Next(Input{Task: cur, Report: askRep("ghost", "誰在？"), AskMax: 3, Hired: []string{"designer"}})
	if res.Status != board.NeedsBoss || res.Summary != "想問 ghost，但公司沒有這個角色" || len(res.NewTasks) != 0 || res.WaitFor {
		t.Fatalf("沒聘的角色: %+v", res)
	}
}

func TestAskOverLimitNeedsBoss(t *testing.T) {
	cur := &board.Task{ID: "T1", Role: "writer", Asks: 3}
	res := Next(Input{Task: cur, Report: askRep("designer", "又問"), AskMax: 3, Hired: []string{"designer"}})
	if res.Status != board.NeedsBoss || res.Summary != "已問了 3 題還沒解決：又問" || len(res.NewTasks) != 0 || res.WaitFor {
		t.Fatalf("超過次數: %+v", res)
	}
}

func TestAskMaxZeroDefaultsToThree(t *testing.T) {
	cur := &board.Task{ID: "T1", Role: "writer", Asks: 2}
	res := Next(Input{Task: cur, Report: askRep("designer", "問"), Hired: []string{"designer"}})
	if res.Status != board.Waiting {
		t.Fatalf("AskMax 0 應視為 3: %+v", res)
	}
}

func TestAskSelfNeedsBoss(t *testing.T) {
	cur := &board.Task{ID: "T1", Role: "writer"}
	res := Next(Input{Task: cur, Report: askRep("writer", "我自己"), AskMax: 3, Hired: []string{"writer"}})
	if res.Status != board.NeedsBoss || res.Summary != "不能問自己：我自己" || len(res.NewTasks) != 0 {
		t.Fatalf("問自己: %+v", res)
	}
}
