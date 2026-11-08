package runner

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/maimai886/ai-office/internal/board"
	"github.com/maimai886/ai-office/internal/company"
	"github.com/maimai886/ai-office/internal/handoff"
	"github.com/maimai886/ai-office/internal/roster"
	"github.com/maimai886/ai-office/internal/schedule"
)

// CheckSteps 流程順序裡的每個角色都要在成員名單裡，boss 不用。指令和網頁共用。
func CheckSteps(co *company.Company, steps []string) error {
	for _, s := range steps {
		if s == handoff.Boss {
			continue
		}
		if _, err := roster.Get(co.Dir, s); err != nil {
			return fmt.Errorf("%s 不在成員名單中（目前成員：%s）。請先執行 office role add %s", s, HiredNames(co), s)
		}
	}
	return nil
}

// HiredNames 回傳成員代號，用頓號隔開。
func HiredNames(co *company.Company) string {
	hired, _ := roster.Hired(co.Dir)
	var names []string
	for _, r := range hired {
		names = append(names, r.Name)
	}
	return strings.Join(names, "、")
}

// NewSchedule 是新增定時任務要填的內容。
type NewSchedule struct {
	Cron, Project, Role, Title, Body string
	Then                             []string
}

// AddSchedule 檢查內容後新增一筆定時任務並存檔。office schedule add 和網頁共用同一套檢查。
func AddSchedule(co *company.Company, in NewSchedule, now time.Time) (*schedule.Schedule, error) {
	in.Cron, in.Title = strings.TrimSpace(in.Cron), strings.TrimSpace(in.Title)
	if in.Cron == "" || in.Title == "" || in.Role == "" {
		return nil, errors.New("時間、角色、標題都要填")
	}
	if _, err := schedule.ParseCron(in.Cron); err != nil {
		return nil, err
	}
	if err := CheckSteps(co, append([]string{in.Role}, in.Then...)); err != nil {
		return nil, err
	}
	if in.Role == handoff.Boss {
		return nil, fmt.Errorf("第一階段不能是 boss（使用者確認）")
	}
	if in.Project != "" {
		if _, ok := co.Cfg.Project(in.Project); !ok {
			var names []string
			for _, pr := range co.Cfg.Projects {
				names = append(names, pr.Name)
			}
			return nil, fmt.Errorf("專案 %s 尚未登記（已登記：%s）", in.Project, strings.Join(names, "、"))
		}
	}
	scheduleMu.Lock()
	defer scheduleMu.Unlock()
	list, err := schedule.Load(co.Schedules())
	if err != nil {
		return nil, err
	}
	s := &schedule.Schedule{
		ID: schedule.NextID(list), Cron: in.Cron, Project: in.Project, Role: in.Role, Title: in.Title,
		Body: strings.TrimSpace(in.Body), Then: in.Then, LastRun: truncMinute(now).Format(scheduleLayout),
	}
	if err := schedule.Save(co.Schedules(), append(list, s)); err != nil {
		return nil, err
	}
	return s, nil
}

func truncMinute(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), 0, 0, t.Location())
}

// ScheduleNotFound 代表找不到這個編號的定時任務。
type ScheduleNotFound struct{ ID string }

func (e *ScheduleNotFound) Error() string {
	return fmt.Sprintf("找不到定時任務 %s，執行 office schedule list 查看", e.ID)
}

// ScheduleActions 是 ScheduleAction 認得的動作。
var ScheduleActions = []string{"pause", "resume", "remove", "run"}

// ScheduleAction 對一筆定時任務做 pause、resume、remove 或 run 並存檔。
// run 會回傳開出來的任務；remove 回傳的是被刪掉的那筆。
func ScheduleAction(co *company.Company, action, id string, now time.Time) (*schedule.Schedule, *board.Task, error) {
	known := false
	for _, a := range ScheduleActions {
		known = known || a == action
	}
	if !known {
		return nil, nil, fmt.Errorf("不認得的動作 %s，只能是 %s", action, strings.Join(ScheduleActions, "、"))
	}
	scheduleMu.Lock()
	defer scheduleMu.Unlock()
	list, err := schedule.Load(co.Schedules())
	if err != nil {
		return nil, nil, err
	}
	id = strings.ToUpper(strings.TrimSpace(id))
	var s *schedule.Schedule
	for _, x := range list {
		if x.ID == id {
			s = x
		}
	}
	if s == nil {
		return nil, nil, &ScheduleNotFound{ID: id}
	}
	var task *board.Task
	switch action {
	case "pause":
		s.Paused = true
	case "resume":
		s.Paused = false
		s.LastRun = truncMinute(now).Format(scheduleLayout) // 暫停期間錯過的不補跑
	case "remove":
		var kept []*schedule.Schedule
		for _, x := range list {
			if x != s {
				kept = append(kept, x)
			}
		}
		list = kept
	case "run":
		if task, err = OpenScheduleTask(co, s, now); err != nil {
			return nil, nil, err
		}
		s.LastTask = task.ID
	}
	if err := schedule.Save(co.Schedules(), list); err != nil {
		return nil, nil, err
	}
	return s, task, nil
}
