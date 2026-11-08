package cli

import (
	"fmt"
	"strings"
	"time"

	"github.com/maimai886/ai-office/internal/company"
	"github.com/maimai886/ai-office/internal/handoff"
	"github.com/maimai886/ai-office/internal/roster"
	"github.com/maimai886/ai-office/internal/runner"
	"github.com/maimai886/ai-office/internal/schedule"
)

const scheduleUsage = "用法：office schedule add|list|pause|resume|remove|run"

func cmdSchedule(c *ctx, co *company.Company, args []string) error {
	if len(args) == 0 {
		return usageError{scheduleUsage}
	}
	flags, pos := parse(args[1:])
	path := co.Schedules()
	list, err := schedule.Load(path)
	if err != nil {
		return err
	}
	find := func() (*schedule.Schedule, error) {
		if len(pos) < 1 {
			return nil, usageError{"請提供定時任務編號，例如 S001"}
		}
		id := strings.ToUpper(pos[0])
		for _, s := range list {
			if s.ID == id {
				return s, nil
			}
		}
		return nil, fmt.Errorf("找不到定時任務 %s，執行 office schedule list 查看", id)
	}
	nowMin := truncMinute(time.Now())
	switch args[0] {
	case "add":
		return scheduleAdd(c, co, list, flags, nowMin)
	case "list":
		c.printf("%s\n", scheduleText(co, list, nowMin))
		return nil
	case "pause":
		s, err := find()
		if err != nil {
			return err
		}
		s.Paused = true
		c.printf("已暫停 %s：%s\n", s.ID, s.Title)
	case "resume":
		s, err := find()
		if err != nil {
			return err
		}
		s.Paused = false
		s.LastRun = nowMin.Format("2006-01-02 15:04") // 暫停期間錯過的不補跑
		c.printf("已恢復 %s：%s\n", s.ID, s.Title)
	case "remove":
		s, err := find()
		if err != nil {
			return err
		}
		var kept []*schedule.Schedule
		for _, x := range list {
			if x != s {
				kept = append(kept, x)
			}
		}
		list = kept
		c.printf("已移除 %s：%s\n", s.ID, s.Title)
	case "run":
		s, err := find()
		if err != nil {
			return err
		}
		t, err := runner.OpenScheduleTask(co, s, time.Now())
		if err != nil {
			return err
		}
		s.LastTask = t.ID
		c.printf("已建立 %s：%s（%s）\n", t.ID, t.Title, s.ID)
	default:
		return usageError{scheduleUsage}
	}
	return schedule.Save(path, list)
}

func truncMinute(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), 0, 0, t.Location())
}

func scheduleAdd(c *ctx, co *company.Company, list []*schedule.Schedule, flags map[string]string, nowMin time.Time) error {
	cron := strings.TrimSpace(flags["cron"])
	title := strings.TrimSpace(flags["title"])
	role := flags["role"]
	if cron == "" || title == "" || role == "" {
		return usageError{"用法：office schedule add --cron \"0 9 * * 1-5\" --project P --role R --title T [--body 內容 | --body-file 檔案或 -] [--then a,b]"}
	}
	if _, err := schedule.ParseCron(cron); err != nil {
		return err
	}
	then := splitList(flags["then"])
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
	body, err := readBody(c, flags)
	if err != nil {
		return err
	}
	s := &schedule.Schedule{
		ID: schedule.NextID(list), Cron: cron, Project: flags["project"], Role: role, Title: title,
		Body: strings.TrimSpace(body), Then: then, LastRun: nowMin.Format("2006-01-02 15:04"),
	}
	list = append(list, s)
	if err := schedule.Save(co.Schedules(), list); err != nil {
		return err
	}
	c.printf("已新增 %s\n%s\n", s.ID, scheduleLine(co, s, nowMin))
	return nil
}

// ScheduleText 是 office schedule list 的內容，指令和 Telegram 機器人共用。
func ScheduleText(co *company.Company) string {
	list, err := schedule.Load(co.Schedules())
	if err != nil {
		return "讀定時任務失敗：" + err.Error()
	}
	return scheduleText(co, list, truncMinute(time.Now()))
}

func scheduleText(co *company.Company, list []*schedule.Schedule, nowMin time.Time) string {
	if len(list) == 0 {
		return "（還沒有定時任務；用 office schedule add 新增）"
	}
	var lines []string
	for _, s := range list {
		lines = append(lines, scheduleLine(co, s, nowMin))
	}
	return strings.Join(lines, "\n")
}

// scheduleLine 一行一筆：編號、頻率、專案、角色、標題、下次時間。
func scheduleLine(co *company.Company, s *schedule.Schedule, now time.Time) string {
	title := s.Role
	if r, err := roster.Get(co.Dir, s.Role); err == nil {
		title = r.Title
	}
	next := "-"
	if cr, err := schedule.ParseCron(s.Cron); err == nil {
		if n := cr.Next(now); !n.IsZero() {
			next = n.Format("01/02 15:04")
		}
	}
	line := fmt.Sprintf("%s  %s  %s  %s  %s  下次 %s", s.ID, schedule.Describe(s.Cron), s.Project, title, s.Title, next)
	if s.Paused {
		line += "  [暫停]"
	}
	return line
}
