package runner

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/maimai886/ai-office/internal/board"
	"github.com/maimai886/ai-office/internal/chat"
	"github.com/maimai886/ai-office/internal/config"
	"github.com/maimai886/ai-office/internal/schedule"
)

func at(s string) time.Time {
	t, err := time.ParseInLocation("2006-01-02 15:04", s, time.Local)
	if err != nil {
		panic(err)
	}
	return t
}

func (e *env) saveSchedules(t *testing.T, list ...*schedule.Schedule) {
	t.Helper()
	if err := schedule.Save(e.c.Schedules(), list); err != nil {
		t.Fatal(err)
	}
}

func (e *env) chatText(t *testing.T) string {
	t.Helper()
	msgs, _ := chat.Recent(e.c.Chat(), 100)
	var sb strings.Builder
	for _, m := range msgs {
		sb.WriteString(m.Text + "\n")
	}
	return sb.String()
}

func TestScheduleOpensTaskWhenDue(t *testing.T) {
	e := setup(t)
	e.r.Available = func(config.Engine) bool { return false }
	e.saveSchedules(t, &schedule.Schedule{ID: "S001", Cron: "0 9 * * *", Project: "shop", Role: "engineer",
		Title: "查競品", Body: "看價格", Then: []string{"reviewer"}, LastRun: "2026-11-09 08:00"})
	e.r.Now = func() time.Time { return at("2026-11-09 08:30") }
	e.r.Tick(context.Background())
	if tasks, _ := board.LoadAll(e.c.Board()); len(tasks) != 0 {
		t.Fatal("還沒到點不該開任務")
	}
	e.r.Now = func() time.Time { return at("2026-11-09 09:00") }
	e.r.Tick(context.Background())
	tasks, _ := board.LoadAll(e.c.Board())
	if len(tasks) != 1 {
		t.Fatalf("到點應該開一個任務: %d", len(tasks))
	}
	got := tasks[0]
	if got.CreatedBy != "schedule:S001" || got.Brief != "看價格" || got.Round != 1 || got.Title != "查競品" ||
		len(got.Then) != 1 || got.Then[0] != "reviewer" || got.Created != "2026-11-09 09:00" {
		t.Fatalf("任務欄位不對: %+v", got)
	}
	list, _ := schedule.Load(e.c.Schedules())
	if list[0].LastRun != "2026-11-09 09:00" || list[0].LastTask != got.ID {
		t.Fatalf("排程檔沒更新: %+v", list[0])
	}
	if !strings.Contains(e.chatText(t), "定時任務開工：查競品（"+got.ID+"）") {
		t.Fatalf("聊天室沒有開工訊息:\n%s", e.chatText(t))
	}
	e.r.Tick(context.Background())
	if again, _ := board.LoadAll(e.c.Board()); len(again) != 1 {
		t.Fatal("同一分鐘不該再開")
	}
}

func TestScheduleSkipsWhenLastTaskOpen(t *testing.T) {
	e := setup(t)
	e.r.Available = func(config.Engine) bool { return false }
	e.saveSchedules(t, &schedule.Schedule{ID: "S001", Cron: "0 * * * *", Project: "shop", Role: "engineer",
		Title: "查競品", LastRun: "2026-11-09 08:00"})
	e.r.Now = func() time.Time { return at("2026-11-09 09:00") }
	e.r.Tick(context.Background())
	e.r.Now = func() time.Time { return at("2026-11-09 10:00") }
	e.r.Tick(context.Background())
	tasks, _ := board.LoadAll(e.c.Board())
	if len(tasks) != 1 {
		t.Fatalf("上次沒做完，這次應該跳過: %d 個任務", len(tasks))
	}
	if !strings.Contains(e.chatText(t), "查競品 上次還沒做完，這次跳過") {
		t.Fatalf("聊天室沒有跳過訊息:\n%s", e.chatText(t))
	}
	list, _ := schedule.Load(e.c.Schedules())
	if list[0].LastRun != "2026-11-09 10:00" {
		t.Fatalf("跳過也要更新 LastRun: %s", list[0].LastRun)
	}
	tasks[0].Status = board.Done
	board.Save(e.c.Board(), tasks[0])
	e.r.Now = func() time.Time { return at("2026-11-09 11:00") }
	e.r.Tick(context.Background())
	if tasks, _ = board.LoadAll(e.c.Board()); len(tasks) != 2 {
		t.Fatalf("上次做完了，應該再開: %d", len(tasks))
	}
}

func TestPausedScheduleNeverFires(t *testing.T) {
	e := setup(t)
	e.r.Available = func(config.Engine) bool { return false }
	e.saveSchedules(t, &schedule.Schedule{ID: "S001", Cron: "0 * * * *", Role: "engineer", Title: "x", Paused: true, LastRun: "2026-11-09 08:00"})
	e.r.Now = func() time.Time { return at("2026-11-09 12:00") }
	e.r.Tick(context.Background())
	if tasks, _ := board.LoadAll(e.c.Board()); len(tasks) != 0 {
		t.Fatal("暫停的不該開任務")
	}
}

func TestStartSchedulesReportsMissed(t *testing.T) {
	e := setup(t)
	e.saveSchedules(t, &schedule.Schedule{ID: "S001", Cron: "0 * * * *", Project: "shop", Role: "engineer",
		Title: "查競品", LastRun: "2026-11-09 06:00"})
	e.r.Now = func() time.Time { return at("2026-11-09 09:30") }
	if err := e.r.StartSchedules(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(e.chatText(t), "查競品 錯過 3 次，不補跑") {
		t.Fatalf("聊天室沒有錯過訊息:\n%s", e.chatText(t))
	}
	list, _ := schedule.Load(e.c.Schedules())
	if list[0].LastRun != "2026-11-09 09:00" {
		t.Fatalf("LastRun = %s", list[0].LastRun)
	}
	e.r.Tick(context.Background())
	if tasks, _ := board.LoadAll(e.c.Board()); len(tasks) != 0 {
		t.Fatal("錯過的不補跑")
	}
}

func TestMalformedSchedulesSaysOnce(t *testing.T) {
	e := setup(t)
	os.WriteFile(e.c.Schedules(), []byte("{壞掉"), 0o644)
	e.r.Now = func() time.Time { return at("2026-11-09 09:00") }
	e.r.StartSchedules()
	e.r.Tick(context.Background())
	e.r.Tick(context.Background())
	if n := strings.Count(e.chatText(t), "定時任務檔格式錯誤"); n != 1 {
		t.Fatalf("提示應該只發一次，實際 %d 次", n)
	}
}
