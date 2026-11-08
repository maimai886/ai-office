package schedule

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Schedule 是一筆定時任務。
type Schedule struct {
	ID       string   `json:"id"` // S001
	Cron     string   `json:"cron"`
	Project  string   `json:"project"`
	Role     string   `json:"role"`
	Title    string   `json:"title"`
	Body     string   `json:"body"`
	Then     []string `json:"then,omitempty"`
	Paused   bool     `json:"paused"`
	LastRun  string   `json:"last_run"` // 2006-01-02 15:04
	LastTask string   `json:"last_task"`
}

const timeLayout = "2006-01-02 15:04"

// Load 讀排程檔，檔案不存在就回空清單。
func Load(path string) ([]*Schedule, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return []*Schedule{}, nil
	}
	if err != nil {
		return nil, err
	}
	list := []*Schedule{}
	if len(strings.TrimSpace(string(data))) == 0 {
		return list, nil
	}
	if err := json.Unmarshal(data, &list); err != nil {
		return nil, fmt.Errorf("排程檔 %s 讀不懂：%w", path, err)
	}
	return list, nil
}

// Save 先寫暫存檔再改名，寫到一半當機也不會弄壞排程檔。
func Save(path string, list []*Schedule) error {
	if list == nil {
		list = []*Schedule{}
	}
	data, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(data, '\n'), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// NextID 回傳下一個編號，例如已有 S007 就回 S008。
func NextID(list []*Schedule) string {
	max := 0
	for _, s := range list {
		if n, err := strconv.Atoi(strings.TrimPrefix(s.ID, "S")); err == nil && strings.HasPrefix(s.ID, "S") && n > max {
			max = n
		}
	}
	return fmt.Sprintf("S%03d", max+1)
}

// Due 回傳現在該觸發的排程。LastRun 之後到 now 之間有到點、沒暫停才算，
// 錯過好幾次也只回一次，因為一次只開一個任務。LastRun 是空的不算到點。
func Due(list []*Schedule, now time.Time) []*Schedule {
	var out []*Schedule
	for _, s := range list {
		if s.Paused || s.LastRun == "" {
			continue
		}
		c, err := ParseCron(s.Cron)
		if err != nil {
			continue
		}
		last, err := time.ParseInLocation(timeLayout, s.LastRun, now.Location())
		if err != nil {
			continue
		}
		if next := c.Next(last); !next.IsZero() && !next.After(now) {
			out = append(out, s)
		}
	}
	return out
}

// latestBefore 找 now 以前最近一次到點的分鐘，往回找五年，找不到回零值。
func latestBefore(c *Cron, now time.Time) time.Time {
	t := truncMinute(now)
	for i := 0; i < 5*366*24*60; i++ {
		if c.Match(t) {
			return t
		}
		t = t.Add(-time.Minute)
	}
	return time.Time{}
}

func truncMinute(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), 0, 0, t.Location())
}

// SkipMissed 啟動時呼叫：把每個排程的 LastRun 設成 now 以前最近的到點時間，
// 回傳各排程在 LastRun 之後錯過了幾次，上限數到 10000。
func SkipMissed(list []*Schedule, now time.Time) map[string]int {
	missed := map[string]int{}
	for _, s := range list {
		c, err := ParseCron(s.Cron)
		if err != nil {
			continue
		}
		count := 0
		if s.LastRun != "" {
			if last, err := time.ParseInLocation(timeLayout, s.LastRun, now.Location()); err == nil {
				for t := c.Next(last); !t.IsZero() && !t.After(now) && count < 10000; t = c.Next(t) {
					count++
				}
			}
		}
		latest := latestBefore(c, now)
		if latest.IsZero() {
			latest = truncMinute(now)
		}
		s.LastRun = latest.Format(timeLayout)
		missed[s.ID] = count
	}
	return missed
}
