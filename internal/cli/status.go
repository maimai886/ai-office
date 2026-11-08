package cli

import (
	"fmt"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/maimai886/ai-office/internal/board"
	"github.com/maimai886/ai-office/internal/company"
	"github.com/maimai886/ai-office/internal/roster"
	"github.com/maimai886/ai-office/internal/runner"
)

// ProjectLine 是一個專案現在的狀況，status 指令和網頁共用。
type ProjectLine struct {
	Project string
	State   string
	Now     string
	Next    string
}

func projectLines(co *company.Company, tasks []*board.Task, running []runner.RunInfo) []ProjectLine {
	titles := map[string]string{}
	if hired, err := roster.Hired(co.Dir); err == nil {
		for _, r := range hired {
			titles[r.Name] = r.Title
		}
	}
	var out []ProjectLine
	for _, p := range co.Cfg.Projects {
		line := ProjectLine{Project: p.Name, State: "閒置", Now: "—", Next: "—"}
		for _, ri := range running {
			if ri.Project == p.Name {
				line.State = "執行中"
				line.Now = fmt.Sprintf("%s（%s）：%s，%s", or(titles[ri.Role], ri.Role), ri.Engine, ri.Title, since(ri.Since))
			}
		}
		for _, t := range tasks {
			if t.Project != p.Name || !t.Open() {
				continue
			}
			switch t.Status {
			case board.NeedsBoss:
				line.State = "待決策"
				line.Next = fmt.Sprintf("%s：%s", t.ID, firstLine(t.Report, t.Title))
			case board.Blocked:
				if line.State != "待決策" {
					line.State = "受阻"
					line.Next = fmt.Sprintf("%s：%s", t.ID, firstLine(t.Report, t.Title))
				}
			case board.Waiting:
				if line.State == "閒置" {
					line.State = "等回答"
					line.Now = fmt.Sprintf("%s 等 %s 回答", or(titles[t.Role], t.Role), or(titles[t.AskTo], t.AskTo))
				}
			case board.Todo:
				if line.State == "閒置" {
					line.State = "佇列中"
					line.Now = fmt.Sprintf("%s 等候 %s", t.ID, or(titles[t.Role], t.Role))
				}
			}
		}
		out = append(out, line)
	}
	return out
}

func or(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func since(t time.Time) string {
	m := int(time.Since(t).Minutes())
	if m < 1 {
		return "剛開始執行"
	}
	return fmt.Sprintf("已執行 %d 分鐘", m)
}

func firstLine(s, fallback string) string {
	for _, line := range splitLines(s) {
		if line != "" {
			if len([]rune(line)) > 40 {
				return string([]rune(line)[:40]) + "…"
			}
			return line
		}
	}
	return fallback
}

func cmdStatus(c *ctx, co *company.Company, args []string) error {
	c.printf("%s", StatusText(co))
	return nil
}

// StatusText 是 office status 的內容，指令和 Telegram 機器人共用。
func StatusText(co *company.Company) string {
	var sb strings.Builder
	tasks, _ := board.LoadAll(co.Board())
	lines := projectLines(co, tasks, runner.ReadRunning(co))
	if len(lines) == 0 {
		fmt.Fprintf(&sb, "尚未登記任何專案。請使用 office project add <資料夾>。\n")
	} else {
		w := tabwriter.NewWriter(&sb, 0, 2, 2, ' ', 0)
		fmt.Fprintln(w, "專案\t狀態\t目前作業\t待決策事項")
		for _, l := range lines {
			fmt.Fprintf(w, "%s\t%s\t%s\t%s\n", l.Project, l.State, l.Now, l.Next)
		}
		w.Flush()
	}
	var waiting []*board.Task
	for _, t := range tasks {
		if t.Status == board.NeedsBoss {
			waiting = append(waiting, t)
		}
	}
	if len(waiting) > 0 {
		fmt.Fprintf(&sb, "\n待決策事項：\n")
		for _, t := range waiting {
			how := "office task reply " + t.ID + " <回答>"
			if len(t.Then) > 0 && t.Then[0] == "boss" {
				how = "office task approve " + t.ID + "，或 office task reply " + t.ID + " <要改的地方>"
			}
			fmt.Fprintf(&sb, "  %s（%s）%s\n    %s\n    → %s\n", t.ID, t.Project, t.Title, firstLine(t.Report, ""), how)
		}
	}
	if len(runner.ReadRunning(co)) == 0 && hasTodo(tasks) {
		fmt.Fprintf(&sb, "\n注意：佇列中有任務，但排程器未啟動。請執行 office run。\n")
	}
	return sb.String()
}

func hasTodo(tasks []*board.Task) bool {
	for _, t := range tasks {
		if t.Status == board.Todo {
			return true
		}
	}
	return false
}
