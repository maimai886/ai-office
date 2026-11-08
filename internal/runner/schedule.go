package runner

import (
	"fmt"
	"sync"
	"time"

	"github.com/maimai886/ai-office/internal/board"
	"github.com/maimai886/ai-office/internal/chat"
	"github.com/maimai886/ai-office/internal/company"
	"github.com/maimai886/ai-office/internal/events"
	"github.com/maimai886/ai-office/internal/schedule"
)

const scheduleLayout = "2006-01-02 15:04"

// scheduleMu 保護排程檔的讀改寫，排程器和網頁在同一個程式裡時不會互相蓋掉。
// 排程器先拿 r.mu 再拿這個；網頁和指令只拿這個，不碰 r.mu。
var scheduleMu sync.Mutex

// OpenScheduleTask 依定時任務開一個一般任務並存檔，排程器到點和 office schedule run 都用它。
func OpenScheduleTask(c *company.Company, s *schedule.Schedule, now time.Time) (*board.Task, error) {
	t := &board.Task{
		Title: s.Title, Project: s.Project, Role: s.Role,
		Status: board.Todo, Then: append([]string(nil), s.Then...), Round: 1,
		Created: now.Format(scheduleLayout), CreatedBy: "schedule:" + s.ID, Brief: s.Body,
	}
	if err := board.Create(c.Board(), t); err != nil {
		return nil, err
	}
	events.Append(c.Log(), events.Event{Task: t.ID, Project: t.Project, Role: t.Role, Kind: "new", Text: fmt.Sprintf("定時任務 %s 開了新任務交給 %s：%s", s.ID, t.Role, t.Title)})
	return t, nil
}

// loadSchedulesLocked 讀排程檔。檔案壞掉時每個排程器程序只在聊天室提示一次。
func (r *Runner) loadSchedulesLocked() ([]*schedule.Schedule, bool) {
	list, err := schedule.Load(r.C.Schedules())
	if err != nil {
		if !r.schedBadSaid {
			r.schedBadSaid = true
			r.Say("system", "定時任務檔格式錯誤，修好之前不會排程："+err.Error(), "", "", chat.KindSystem)
		}
		return nil, false
	}
	r.schedBadSaid = false
	return list, true
}

// StartSchedules 排程器啟動時呼叫一次：錯過的時間不補跑，只記錄錯過幾次。
func (r *Runner) StartSchedules() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	scheduleMu.Lock()
	defer scheduleMu.Unlock()
	list, ok := r.loadSchedulesLocked()
	if !ok || len(list) == 0 {
		return nil
	}
	missed := schedule.SkipMissed(list, r.Now())
	for _, s := range list {
		if n := missed[s.ID]; n > 0 && !s.Paused {
			text := fmt.Sprintf("%s 錯過 %d 次，不補跑", s.Title, n)
			events.Append(r.C.Log(), events.Event{Project: s.Project, Role: s.Role, Kind: "schedule-missed", Text: s.ID + " " + text})
			r.Say("system", text, "", "", chat.KindSystem)
		}
	}
	return schedule.Save(r.C.Schedules(), list)
}

// runSchedulesLocked 每次 Tick 檢查有沒有到點的定時任務，回傳加上新任務後的清單。
func (r *Runner) runSchedulesLocked(tasks []*board.Task) []*board.Task {
	scheduleMu.Lock()
	defer scheduleMu.Unlock()
	list, ok := r.loadSchedulesLocked()
	if !ok {
		return tasks
	}
	now := r.Now()
	due := schedule.Due(list, now)
	if len(due) == 0 {
		return tasks
	}
	for _, s := range due {
		s.LastRun = time.Date(now.Year(), now.Month(), now.Day(), now.Hour(), now.Minute(), 0, 0, now.Location()).Format(scheduleLayout)
		if prev := board.Find(tasks, s.LastTask); prev != nil && prev.Open() {
			text := fmt.Sprintf("%s 上次還沒做完，這次跳過", s.Title)
			events.Append(r.C.Log(), events.Event{Task: prev.ID, Project: s.Project, Role: s.Role, Kind: "schedule-skip", Text: s.ID + " " + text})
			r.Say("system", text, "", prev.ID, chat.KindSystem)
			continue
		}
		t, err := OpenScheduleTask(r.C, s, now)
		if err != nil {
			events.Append(r.C.Log(), events.Event{Kind: "schedule-error", Text: s.ID + " 無法開任務：" + err.Error()})
			continue
		}
		s.LastTask = t.ID
		tasks = append(tasks, t)
		r.Say("system", fmt.Sprintf("定時任務開工：%s（%s）", s.Title, t.ID), "", t.ID, chat.KindSystem)
	}
	if err := schedule.Save(r.C.Schedules(), list); err != nil {
		events.Append(r.C.Log(), events.Event{Kind: "schedule-error", Text: "無法存定時任務檔：" + err.Error()})
	}
	return tasks
}
