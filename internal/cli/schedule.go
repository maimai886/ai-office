package cli

import (
	"fmt"
	"strings"
	"time"

	"github.com/maimai886/ai-office/internal/company"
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
	nowMin := truncMinute(time.Now())
	switch args[0] {
	case "add":
		return scheduleAdd(c, co, flags, nowMin)
	case "list":
		list, err := schedule.Load(co.Schedules())
		if err != nil {
			return err
		}
		c.printf("%s\n", scheduleText(co, list, nowMin))
		return nil
	case "pause", "resume", "remove", "run":
	default:
		return usageError{scheduleUsage}
	}
	if len(pos) < 1 {
		return usageError{"請提供定時任務編號，例如 S001"}
	}
	s, t, err := runner.ScheduleAction(co, args[0], pos[0], time.Now())
	if err != nil {
		return err
	}
	switch args[0] {
	case "pause":
		c.printf("已暫停 %s：%s\n", s.ID, s.Title)
	case "resume":
		c.printf("已恢復 %s：%s\n", s.ID, s.Title)
	case "remove":
		c.printf("已移除 %s：%s\n", s.ID, s.Title)
	case "run":
		c.printf("已建立 %s：%s，來自定時任務 %s\n", t.ID, t.Title, s.ID)
	}
	return nil
}

func truncMinute(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), 0, 0, t.Location())
}

func scheduleAdd(c *ctx, co *company.Company, flags map[string]string, nowMin time.Time) error {
	if strings.TrimSpace(flags["cron"]) == "" || strings.TrimSpace(flags["title"]) == "" || flags["role"] == "" {
		return usageError{"用法：office schedule add --cron \"0 9 * * 1-5\" --project P --role R --title T [--body 內容 | --body-file 檔案或 -] [--then a,b]"}
	}
	body, err := readBody(c, flags)
	if err != nil {
		return err
	}
	s, err := runner.AddSchedule(co, runner.NewSchedule{Cron: flags["cron"], Project: flags["project"], Role: flags["role"],
		Title: flags["title"], Body: body, Then: splitList(flags["then"])}, nowMin)
	if err != nil {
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
		return "還沒有定時任務，用 office schedule add 新增"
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
