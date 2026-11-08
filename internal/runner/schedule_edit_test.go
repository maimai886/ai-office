package runner

import (
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/maimai886/ai-office/internal/board"
	"github.com/maimai886/ai-office/internal/config"
	"github.com/maimai886/ai-office/internal/schedule"
)

func TestAddSchedule和排程器同時改排程檔不會遺失(t *testing.T) {
	e := setup(t)
	e.r.Available = func(config.Engine) bool { return false }
	var list []*schedule.Schedule
	for i := 1; i <= 20; i++ {
		list = append(list, &schedule.Schedule{ID: fmt.Sprintf("S%03d", i), Cron: "0 9 * * *", Project: "shop",
			Role: "engineer", Title: "定時", LastRun: "2026-11-09 08:00"})
	}
	e.saveSchedules(t, list...)
	e.r.Now = func() time.Time { return at("2026-11-09 09:00") }

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		e.r.mu.Lock()
		defer e.r.mu.Unlock()
		tasks, _ := board.LoadAll(e.c.Board())
		e.r.runSchedulesLocked(tasks)
	}()
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			if _, err := AddSchedule(e.c, NewSchedule{Cron: "0 10 * * *", Role: "engineer", Title: fmt.Sprintf("網頁新增%d", i)}, time.Now()); err != nil {
				t.Error(err)
			}
		}(i)
	}
	wg.Wait()

	got, _ := schedule.Load(e.c.Schedules())
	if len(got) != 30 {
		t.Fatalf("要有 30 筆，拿到 %d 筆", len(got))
	}
	ids := map[string]bool{}
	fired := 0
	for _, s := range got {
		if ids[s.ID] {
			t.Fatalf("編號重複：%s", s.ID)
		}
		ids[s.ID] = true
		if s.LastTask != "" {
			fired++
		}
	}
	if fired != 20 {
		t.Fatalf("到點的 20 筆都要記下開出的任務，只有 %d 筆", fired)
	}
	if tasks, _ := board.LoadAll(e.c.Board()); len(tasks) != 20 {
		t.Fatalf("要開 20 個任務，拿到 %d 個", len(tasks))
	}
}
