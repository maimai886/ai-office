// Package handoff 決定一階段完成之後的下一步：交給誰、退回誰、還是待決策。
// 這裡只算結果，不碰檔案，所以好測試；真正寫檔由排程器做。
package handoff

import (
	"fmt"
	"strings"

	"github.com/maimai886/ai-office/internal/board"
	"github.com/maimai886/ai-office/internal/report"
)

const Boss = "boss"

type Input struct {
	Task      *board.Task
	Report    *report.Report
	Checks    bool // 這個角色是不是檢查型
	MaxRounds int
	Tasks     []*board.Task
	AskMax    int      // 一個任務最多可以發問幾次，0 視為 3
	Hired     []string // 公司已聘的角色，發問對象必須在裡面
}

type Result struct {
	Status     string            // 這個任務的新狀態
	Summary    string            // 給使用者和畫面看的一句話
	NewTasks   []*board.Task     // 要新開的任務，編號由排程器給
	Updates    map[string]string // 其他任務的新狀態
	Discussion []string          // 要記進整個流程討論的話
	WaitFor    bool              // 排程器要把新問題任務加進原任務的 After，Asks 加一，AskTo 設成對象
}

func Next(in Input) Result {
	t, r := in.Task, in.Report
	res := Result{Updates: map[string]string{}, Summary: r.Summary}
	switch r.Result {
	case "asking":
		return ask(in, res)
	case "blocked":
		res.Status = board.Blocked
		res.Discussion = append(res.Discussion, "受阻："+r.Summary)
		return res
	case "needs-boss":
		res.Status = board.NeedsBoss
		res.Discussion = append(res.Discussion, "需使用者決策："+r.Summary)
		return res
	}
	for _, nt := range r.NewTasks {
		res.NewTasks = append(res.NewTasks, &board.Task{
			Title: nt.Title, Project: t.Project, Role: nt.Role, Parent: t.ID, Round: 1,
			Brief: nt.Body, CreatedBy: t.Role,
		})
		res.Discussion = append(res.Discussion, fmt.Sprintf("請 %s 幫忙：%s", nt.Role, nt.Title))
	}
	if in.Checks && (!r.HasIssues || r.Issues > 0) {
		return sendBack(in, res)
	}
	if in.Checks {
		res.Discussion = append(res.Discussion, "檢查通過："+r.Summary)
	} else {
		res.Discussion = append(res.Discussion, "完成："+r.Summary)
	}
	return forward(t, t.Then, in.Tasks, res)
}

// sendBack 檢查不過：退回上一階段重做，修完再回到這個檢查者。
func sendBack(in Input, res Result) Result {
	t := in.Task
	n := "有問題"
	if in.Report.HasIssues {
		n = fmt.Sprintf("有 %d 個問題", in.Report.Issues)
	}
	parent := board.Find(in.Tasks, t.Parent)
	if parent == nil {
		res.Status = board.NeedsBoss
		res.Summary = n + "，沒有上一階段可以退回，請使用者決策"
		res.Discussion = append(res.Discussion, res.Summary)
		return res
	}
	if in.MaxRounds > 0 && t.Round+1 > in.MaxRounds {
		res.Status = board.NeedsBoss
		res.Summary = fmt.Sprintf("檢查 %d 輪仍有問題，請使用者決策", t.Round)
		res.Discussion = append(res.Discussion, res.Summary)
		return res
	}
	res.Status = board.Done
	res.Discussion = append(res.Discussion, n+"，退回 "+parent.Role)
	brief := fmt.Sprintf("%s 檢查後%s，請依下面的意見修正。\n\n### 檢查意見\n%s\n\n### 原本的交代\n%s",
		t.Role, n, in.Report.Body, headBrief(t, in.Tasks))
	res.NewTasks = append(res.NewTasks, &board.Task{
		Title: "修正：" + stripPrefix(parent.Title), Project: t.Project, Role: parent.Role,
		Then: append([]string{t.Role}, t.Then...), Parent: t.ID, Chain: t.ChainID(),
		Round: t.Round + 1, Brief: brief, CreatedBy: t.Role,
	})
	return res
}

// forward 照 then 往下交：下一個角色、使用者確認、或整個流程結束。
func forward(t *board.Task, then []string, tasks []*board.Task, res Result) Result {
	if len(then) == 0 {
		res.Status = board.Done
		for _, other := range tasks {
			if other.ID != t.ID && other.ChainID() == t.ChainID() && (other.Status == board.Review || other.Status == board.NeedsBoss) {
				res.Updates[other.ID] = board.Done
			}
		}
		if t.Chain != "" {
			res.Updates[t.Chain] = board.Done
		}
		res.Discussion = append(res.Discussion, "流程完成")
		return res
	}
	if then[0] == Boss {
		res.Status = board.NeedsBoss
		res.Summary = "請使用者確認：" + res.Summary
		res.Discussion = append(res.Discussion, "待使用者確認")
		return res
	}
	res.Status = board.Review
	res.NewTasks = append(res.NewTasks, &board.Task{
		Title: stripPrefix(t.Title), Project: t.Project, Role: then[0], Then: append([]string(nil), then[1:]...),
		Parent: t.ID, Chain: t.ChainID(), Round: t.Round, CreatedBy: t.Role,
		Brief: fmt.Sprintf("接手 %s 的 %s。前一階段的回報會附在下面。\n\n### 原本的交代\n%s", t.ID, t.Role, headBrief(t, tasks)),
	})
	res.Discussion = append(res.Discussion, "交給 "+then[0])
	return res
}

// BossApprove 使用者已確認，照剩下的順序繼續。
func BossApprove(t *board.Task, tasks []*board.Task) Result {
	then := t.Then
	if len(then) > 0 && then[0] == Boss {
		then = then[1:]
	}
	res := Result{Updates: map[string]string{}, Summary: "使用者已確認"}
	res.Discussion = append(res.Discussion, "使用者已確認")
	return forward(t, then, tasks, res)
}

// BossRevise 使用者要求修改：退回做東西的那一階段，帶著使用者意見。
func BossRevise(t *board.Task, tasks []*board.Task, note string, checks bool, maxRounds int) Result {
	res := Result{Updates: map[string]string{}, Summary: "使用者要求修改：" + note}
	maker, then := t, t.Then
	if checks {
		if p := board.Find(tasks, t.Parent); p != nil {
			maker, then = p, append([]string{t.Role}, t.Then...)
		}
	}
	res.Status = board.Done
	res.Discussion = append(res.Discussion, "使用者要求修改："+note)
	res.NewTasks = append(res.NewTasks, &board.Task{
		Title: "修正：" + stripPrefix(maker.Title), Project: t.Project, Role: maker.Role,
		Then: then, Parent: t.ID, Chain: t.ChainID(), Round: t.Round + 1, CreatedBy: "boss",
		Brief: fmt.Sprintf("使用者檢視後要求修改。\n\n### 使用者意見\n%s\n\n### 原本的交代\n%s", note, headBrief(t, tasks)),
	})
	return res
}

// headBrief 找整個流程第一個任務的交代，讓每一階段都知道原本要做什麼。
func headBrief(t *board.Task, tasks []*board.Task) string {
	if head := board.Find(tasks, t.ChainID()); head != nil {
		return head.Brief
	}
	return t.Brief
}

func stripPrefix(title string) string { return strings.TrimPrefix(title, "修正：") }

// ask 員工發問：開一個問題任務給對方，原任務改成等回答。這裡不改原任務，只回報要做什麼。
func ask(in Input, res Result) Result {
	t, r := in.Task, in.Report
	to, q := r.AskTo, r.Question
	max := in.AskMax
	if max <= 0 {
		max = 3
	}
	if to == t.Role {
		return askStop(res, "不能問自己："+q)
	}
	hired := false
	for _, h := range in.Hired {
		if h == to {
			hired = true
		}
	}
	if !hired {
		return askStop(res, "想問 "+to+"，但公司沒有這個角色")
	}
	if t.Asks+1 > max {
		return askStop(res, fmt.Sprintf("已問了 %d 題還沒解決：%s", t.Asks, q))
	}
	first := strings.SplitN(q, "\n", 2)[0]
	if rs := []rune(first); len(rs) > 30 {
		first = string(rs[:30]) + "…"
	}
	res.Status = board.Waiting
	res.WaitFor = true
	res.NewTasks = append(res.NewTasks, &board.Task{
		Kind: board.KindQuestion, Role: to, Project: t.Project, Parent: t.ID,
		Title: "回答 " + t.Role + " 的問題：" + first, Brief: q, CreatedBy: t.Role, Round: 1,
	})
	res.Discussion = append(res.Discussion, fmt.Sprintf("%s 問 %s：%s", t.Role, to, q))
	return res
}

func askStop(res Result, summary string) Result {
	res.Status = board.NeedsBoss
	res.Summary = summary
	res.Discussion = append(res.Discussion, "需使用者決策："+summary)
	return res
}
