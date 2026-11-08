package runner

import (
	"crypto/rand"
	"fmt"
	"strings"

	"github.com/maimai886/ai-office/internal/board"
	"github.com/maimai886/ai-office/internal/chat"
	"github.com/maimai886/ai-office/internal/config"
	"github.com/maimai886/ai-office/internal/engine"
	"github.com/maimai886/ai-office/internal/handoff"
	"github.com/maimai886/ai-office/internal/report"
	"github.com/maimai886/ai-office/internal/roster"
)

// promptLocked 依任務種類組提示，並決定要附加的指令參數。
// 一般任務會在這裡換上新的對話編號或清掉接續記號，呼叫端負責存檔。
func (r *Runner) promptLocked(t *board.Task, tasks []*board.Task, role *roster.Role, eng config.Engine) (prompt string, extra []string, resumed bool) {
	colleagues := r.colleagues(t.Role)
	switch t.Kind {
	case board.KindChatReply:
		return r.chatPrompt(t, role, colleagues), nil, false
	case board.KindQuestion:
		asker, title := "", ""
		if p := board.Find(tasks, t.Parent); p != nil {
			asker, title = p.Role, p.Title
		}
		return engine.BuildQuestionPrompt(role, r.C.Rules(), t, r.relatedTasks(t), asker, title), nil, false
	}
	if t.Resume != "" && t.Session != "" && eng.CanResume() {
		if q, err := board.Load(r.C.Board(), t.Resume); err == nil {
			t.Resume = ""
			return engine.BuildResumePrompt(role, t, q.Report, colleagues), withSession(eng.ResumeArgs, t.Session), true
		}
	}
	t.Resume = ""
	// 每次重新開工都用新的對話編號，同一個編號不能開兩次
	if len(eng.SessionArgs) > 0 {
		t.Session = newSession()
		extra = withSession(eng.SessionArgs, t.Session)
	}
	return engine.BuildPrompt(role, r.C.Rules(), t, r.relatedTasks(t), colleagues), extra, false
}

func withSession(args []string, session string) []string {
	out := make([]string, len(args))
	for i, a := range args {
		out[i] = strings.ReplaceAll(a, "{session}", session)
	}
	return out
}

// newSession 產生 UUID v4，格式 8-4-4-4-12 的小寫十六進位。
func newSession() string {
	var b [16]byte
	rand.Read(b[:])
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// hiredNames 是公司在職成員的代號。
func hiredNames(dir string) []string {
	roles, _ := roster.Hired(dir)
	var out []string
	for _, r := range roles {
		out = append(out, r.Name)
	}
	return out
}

// colleagues 是除了自己以外的同事，格式「代號（中文職稱）」。
func (r *Runner) colleagues(self string) []string {
	roles, _ := roster.Hired(r.C.Dir)
	var out []string
	for _, ro := range roles {
		if ro.Name != self {
			out = append(out, fmt.Sprintf("%s（%s）", ro.Name, ro.Title))
		}
	}
	return out
}

// waitForAnswerLocked 員工發問：原任務等問題任務完成，問題同時貼到聊天室。
func (r *Runner) waitForAnswerLocked(t *board.Task, res handoff.Result, rep *report.Report) {
	var q *board.Task
	for _, nt := range res.NewTasks {
		if nt.Kind == board.KindQuestion {
			q = nt
		}
	}
	if q == nil {
		return
	}
	t.After = append(t.After, q.ID)
	t.Asks++
	t.AskTo = rep.AskTo
	t.Status = board.Waiting
	board.Save(r.C.Board(), t)
	if m, ok := r.say(t.Role, "@"+rep.AskTo+" "+rep.Question, "", t.ID, chat.KindAsk); ok {
		q.ChatMsg = m.ID
		board.Save(r.C.Board(), q)
	}
}

// finishQuestionLocked 問題任務有回報：答案寫回原任務、貼到聊天室，原任務回到待派。
func (r *Runner) finishQuestionLocked(q *board.Task, tasks []*board.Task, rep *report.Report) {
	if rep.Result != "done" {
		q.Status = board.Failed
		board.Save(r.C.Board(), q)
		r.event(q, board.Failed, "沒能回答："+rep.Summary)
		return
	}
	answer := strings.TrimSpace(rep.Summary + "\n\n" + rep.Body)
	q.Report = answer
	q.Status = board.Done
	board.Save(r.C.Board(), q)
	r.event(q, board.Done, q.Role+" 回答了 "+q.Parent+" 的問題")
	parent := board.Find(tasks, q.Parent)
	if parent == nil {
		return
	}
	r.Say(q.Role, answer, q.ChatMsg, parent.ID, chat.KindAnswer)
	r.discussLocked(parent, tasks, "office", fmt.Sprintf("%s 回答：%s", q.Role, strings.ReplaceAll(answer, "\n", "\n  ")))
	if parent.Status == board.Waiting {
		parent.Status = board.Todo
		parent.Resume = q.ID
	}
	board.Save(r.C.Board(), parent)
}

// questionClosedLocked 問題任務沒答出來就結束時，原任務改成等老闆決定，免得一直等下去。
func (r *Runner) questionClosedLocked(q *board.Task, tasks []*board.Task) {
	if q.Status == board.Done || q.Status == board.Todo || q.Status == board.Doing {
		return
	}
	parent := board.Find(tasks, q.Parent)
	if parent == nil || parent.Status != board.Waiting {
		return
	}
	// 拿掉這題，老闆處理完原任務才能再開工
	var after []string
	for _, id := range parent.After {
		if id != q.ID {
			after = append(after, id)
		}
	}
	parent.After = after
	r.stopLocked(parent, tasks, board.NeedsBoss, q.Role+" 沒能回答："+q.Title)
}

// resumeFailedLocked 接續的那次沒印回報：不算失敗，清掉對話下次用完整提示重來。
func (r *Runner) resumeFailedLocked(t *board.Task, tasks []*board.Task) {
	r.attempts[t.ID]--
	t.Session, t.Resume = "", ""
	t.Status = board.Todo
	r.discussLocked(t, tasks, "office", "接續失敗，重新開始")
	board.Save(r.C.Board(), t)
	r.event(t, "retry", "接續失敗，重新開始")
}

// wakeWaitingLocked 等回答的任務，問題都有答案了就放回待派，避免上一步漏掉。
func (r *Runner) wakeWaitingLocked(tasks []*board.Task) {
	for _, t := range tasks {
		if t.Status != board.Waiting || len(t.After) == 0 {
			continue
		}
		// 問題任務在派工時就被擋下或被取消，finish 不會處理，這裡補上交給老闆
		for _, id := range t.After {
			q := board.Find(tasks, id)
			if q != nil && q.Kind == board.KindQuestion && q.Parent == t.ID &&
				(q.Status == board.Failed || q.Status == board.Blocked || q.Status == board.NeedsBoss) {
				r.questionClosedLocked(q, tasks)
				break
			}
		}
		if t.Status != board.Waiting || !afterDone(t, tasks) {
			continue
		}
		t.Status = board.Todo
		if q := board.Find(tasks, t.After[len(t.After)-1]); q != nil && q.Kind == board.KindQuestion {
			t.Resume = q.ID
		}
		board.Save(r.C.Board(), t)
		r.event(t, board.Todo, "問題都有答案了，放回待派")
	}
}
