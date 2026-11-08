package cli

import (
	"strings"
	"testing"

	"github.com/maimai886/ai-office/internal/board"
	"github.com/maimai886/ai-office/internal/company"
	"github.com/maimai886/ai-office/internal/schedule"
)

func scheduleSetup(t *testing.T) *company.Company {
	t.Helper()
	dir := newCompany(t)
	hire(t, dir, "engineer", "researcher")
	if _, e, code := run(t, "", "project", "add", t.TempDir(), "--name", "shop"); code != 0 {
		t.Fatal(e)
	}
	co, err := company.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	return co
}

func addSchedule(t *testing.T, extra ...string) {
	t.Helper()
	args := append([]string{"schedule", "add", "--cron", "0 9 * * 1-5", "--project", "shop", "--role", "researcher", "--title", "查競品", "--body", "看價格"}, extra...)
	if _, e, code := run(t, "", args...); code != 0 {
		t.Fatalf("add 失敗: %s", e)
	}
}

func TestScheduleAddValidation(t *testing.T) {
	scheduleSetup(t)
	cases := [][]string{
		{"--cron", "99 9 * * *", "--project", "shop", "--role", "researcher", "--title", "x"},
		{"--cron", "0 9 * * *", "--project", "nope", "--role", "researcher", "--title", "x"},
		{"--cron", "0 9 * * *", "--project", "shop", "--role", "ghost", "--title", "x"},
		{"--cron", "0 9 * * *", "--project", "shop", "--role", "researcher"},
	}
	for _, c := range cases {
		if _, _, code := run(t, "", append([]string{"schedule", "add"}, c...)...); code == 0 {
			t.Errorf("應該失敗: %v", c)
		}
	}
}

func TestScheduleListShowsNext(t *testing.T) {
	co := scheduleSetup(t)
	addSchedule(t)
	out, _, code := run(t, "", "schedule", "list")
	if code != 0 || !strings.Contains(out, "S001  週一到週五 09:00  shop  ") || !strings.Contains(out, "查競品  下次 ") {
		t.Fatalf("list 輸出不對: %q", out)
	}
	run(t, "", "schedule", "pause", "S001")
	out, _, _ = run(t, "", "schedule", "list")
	if !strings.HasSuffix(strings.TrimSpace(out), "[暫停]") {
		t.Fatalf("暫停要標示: %q", out)
	}
	list, _ := schedule.Load(co.Schedules())
	if !list[0].Paused {
		t.Fatal("pause 沒存")
	}
}

func TestScheduleResumeResetsLastRun(t *testing.T) {
	co := scheduleSetup(t)
	addSchedule(t)
	list, _ := schedule.Load(co.Schedules())
	list[0].Paused, list[0].LastRun = true, "2020-01-01 09:00"
	schedule.Save(co.Schedules(), list)
	run(t, "", "schedule", "resume", "S001")
	list, _ = schedule.Load(co.Schedules())
	if list[0].Paused || list[0].LastRun == "2020-01-01 09:00" {
		t.Fatalf("resume 要取消暫停並把 LastRun 設成現在: %+v", list[0])
	}
}

func TestScheduleRunAndRemove(t *testing.T) {
	co := scheduleSetup(t)
	addSchedule(t, "--then", "engineer")
	before, _ := schedule.Load(co.Schedules())
	if _, e, code := run(t, "", "schedule", "run", "S001"); code != 0 {
		t.Fatal(e)
	}
	tasks, _ := board.LoadAll(co.Board())
	if len(tasks) != 1 || tasks[0].CreatedBy != "schedule:S001" || tasks[0].Brief != "看價格" || len(tasks[0].Then) != 1 {
		t.Fatalf("run 開的任務不對: %+v", tasks)
	}
	after, _ := schedule.Load(co.Schedules())
	if after[0].LastRun != before[0].LastRun || after[0].LastTask != tasks[0].ID {
		t.Fatalf("run 不改 LastRun、要更新 LastTask: %+v", after[0])
	}
	run(t, "", "schedule", "remove", "S001")
	if left, _ := schedule.Load(co.Schedules()); len(left) != 0 {
		t.Fatal("remove 沒移除")
	}
	if _, _, code := run(t, "", "schedule", "remove", "S009"); code == 0 {
		t.Fatal("不存在的編號應該報錯")
	}
}
