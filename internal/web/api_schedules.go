package web

import (
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/maimai886/ai-office/internal/company"
	"github.com/maimai886/ai-office/internal/roster"
	"github.com/maimai886/ai-office/internal/runner"
	"github.com/maimai886/ai-office/internal/schedule"
)

type scheduleView struct {
	*schedule.Schedule
	RoleTitle string `json:"role_title"`
	Describe  string `json:"describe"`
	Next      string `json:"next"` // 暫停中是空字串
}

func viewSchedule(co *company.Company, s *schedule.Schedule, now time.Time) scheduleView {
	v := scheduleView{Schedule: s, RoleTitle: s.Role, Describe: schedule.Describe(s.Cron)}
	if r, err := roster.Get(co.Dir, s.Role); err == nil {
		v.RoleTitle = r.Title
	}
	if cr, err := schedule.ParseCron(s.Cron); err == nil && !s.Paused {
		if n := cr.Next(now); !n.IsZero() {
			v.Next = n.Format("2006-01-02 15:04")
		}
	}
	return v
}

// schedules：GET 列出所有定時任務，POST 新增一筆，檢查和 office schedule add 一樣。
func (a *api) schedules(w http.ResponseWriter, r *http.Request) {
	if !allow(w, r, http.MethodGet, http.MethodPost) {
		return
	}
	if r.Method == http.MethodGet {
		co, ok := a.open(w)
		if !ok {
			return
		}
		list, err := schedule.Load(co.Schedules())
		if err != nil {
			jsonErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		now := time.Now()
		out := []scheduleView{}
		for _, s := range list {
			out = append(out, viewSchedule(co, s, now))
		}
		writeJSON(w, http.StatusOK, out)
		return
	}
	if !post(w, r) {
		return
	}
	var req struct {
		Cron   string `json:"cron"`
		Simple *struct {
			Kind     string `json:"kind"`
			Weekdays []int  `json:"weekdays"`
			Time     string `json:"time"`
		} `json:"simple"`
		Project string   `json:"project"`
		Role    string   `json:"role"`
		Title   string   `json:"title"`
		Body    string   `json:"body"`
		Then    []string `json:"then"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	cron := strings.TrimSpace(req.Cron)
	if req.Simple != nil {
		if cron != "" {
			jsonErr(w, http.StatusBadRequest, "cron 和簡易選法只能擇一")
			return
		}
		c, err := schedule.Simple(req.Simple.Kind, req.Simple.Weekdays, req.Simple.Time)
		if err != nil {
			jsonErr(w, http.StatusBadRequest, err.Error())
			return
		}
		cron = c
	}
	var then []string
	for _, t := range req.Then {
		if t = strings.TrimSpace(t); t != "" {
			then = append(then, t)
		}
	}
	co, ok := a.open(w)
	if !ok {
		return
	}
	now := time.Now()
	s, err := runner.AddSchedule(co, runner.NewSchedule{Cron: cron, Project: strings.TrimSpace(req.Project),
		Role: strings.TrimSpace(req.Role), Title: req.Title, Body: req.Body, Then: then}, now)
	if err != nil {
		jsonErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, viewSchedule(co, s, now))
}

// scheduleAction 是 POST /api/schedules/<編號>/<pause|resume|remove|run>。
func (a *api) scheduleAction(w http.ResponseWriter, r *http.Request) {
	if !post(w, r) {
		return
	}
	action := r.PathValue("action")
	if !slices.Contains(runner.ScheduleActions, action) {
		jsonErr(w, http.StatusBadRequest, "不認得的動作 "+action+"，只能是 "+strings.Join(runner.ScheduleActions, "、"))
		return
	}
	co, ok := a.open(w)
	if !ok {
		return
	}
	s, t, err := runner.ScheduleAction(co, action, r.PathValue("id"), time.Now())
	var nf *runner.ScheduleNotFound
	switch {
	case errors.As(err, &nf):
		jsonErr(w, http.StatusNotFound, err.Error())
		return
	case err != nil:
		jsonErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	out := map[string]string{"id": s.ID, "action": action}
	if t != nil {
		out["task"] = t.ID
	}
	writeJSON(w, http.StatusOK, out)
}
