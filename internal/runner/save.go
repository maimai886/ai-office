package runner

import (
	"github.com/maimai886/ai-office/internal/board"
	"github.com/maimai886/ai-office/internal/company"
	"github.com/maimai886/ai-office/internal/events"
)

// saveTask 存任務檔，失敗時記一筆 save-error 事件，活動紀錄看得到。
func saveTask(c *company.Company, t *board.Task) {
	if err := board.Save(c.Board(), t); err != nil {
		events.Append(c.Log(), events.Event{Task: t.ID, Project: t.Project, Role: t.Role, Kind: "save-error", Text: "無法存任務檔：" + err.Error()})
	}
}

func (r *Runner) save(t *board.Task) { saveTask(r.C, t) }
