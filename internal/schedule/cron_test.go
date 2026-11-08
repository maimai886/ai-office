package schedule

import (
	"strings"
	"testing"
	"time"
)

func at(s string) time.Time {
	t, err := time.ParseInLocation("2006-01-02 15:04", s, time.UTC)
	if err != nil {
		panic(err)
	}
	return t
}

func TestNext(t *testing.T) {
	cases := []struct{ cron, after, want string }{
		{"0 9 * * 1-5", "2026-11-06 09:00", "2026-11-09 09:00"},
		{"*/15 * * * *", "2026-11-06 10:07", "2026-11-06 10:15"},
		{"*/15 * * * *", "2026-11-06 10:15", "2026-11-06 10:30"},
		{"0 0 1 * 0", "2026-11-01 00:00", "2026-11-08 00:00"},
		{"0 0 1 * 0", "2026-11-29 00:00", "2026-12-01 00:00"},
		{"0 9 * * 7", "2026-11-06 09:00", "2026-11-08 09:00"},
		{"0 9 * * *", "2026-11-06 09:00", "2026-11-07 09:00"},
		{"30 8-10/2 * * *", "2026-11-06 08:30", "2026-11-06 10:30"},
		{"0 0 29 2 *", "2026-01-01 00:00", "2028-02-29 00:00"},
		{"0 0 30 2 *", "2026-01-01 00:00", ""},
	}
	for _, c := range cases {
		cr, err := ParseCron(c.cron)
		if err != nil {
			t.Fatalf("%s: %v", c.cron, err)
		}
		got := cr.Next(at(c.after))
		if c.want == "" {
			if !got.IsZero() {
				t.Errorf("%s 應回零值，得到 %v", c.cron, got)
			}
			continue
		}
		if !got.Equal(at(c.want)) {
			t.Errorf("%s 從 %s：要 %s，得到 %s", c.cron, c.after, c.want, got.Format("2006-01-02 15:04"))
		}
	}
}

func TestNextSkipsNonexistentDST(t *testing.T) {
	loc, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Skip("沒有時區資料")
	}
	cr, _ := ParseCron("30 2 * * *")
	after := time.Date(2026, 3, 7, 12, 0, 0, 0, loc)
	got := cr.Next(after)
	if got.Day() != 9 || got.Hour() != 2 || got.Minute() != 30 {
		t.Errorf("不存在的時間要跳過，得到 %v", got)
	}
}

func TestMatch(t *testing.T) {
	cr, _ := ParseCron("0 0 1 * 0")
	if !cr.Match(at("2026-12-01 00:00")) || !cr.Match(at("2026-11-08 00:00")) {
		t.Error("每月 1 號或每週日都該符合")
	}
	if cr.Match(at("2026-11-10 00:00")) {
		t.Error("11/10 不該符合")
	}
}

func TestParseCronErrors(t *testing.T) {
	for _, s := range []string{"60 * * * *", "* * *", "a b c d e", "* 24 * * *", "* * 0 * *", "* * * 13 *", "* * * * 8", "5-1 * * * *", "*/0 * * * *", ""} {
		_, err := ParseCron(s)
		if err == nil {
			t.Errorf("%q 應該錯誤", s)
			continue
		}
		if !strings.Contains(err.Error(), "分 時 日 月 週") || !strings.Contains(err.Error(), "0 9 * * 1-5") {
			t.Errorf("%q 錯誤訊息缺格式說明：%v", s, err)
		}
	}
}

func TestSimple(t *testing.T) {
	cases := []struct {
		kind string
		days []int
		hhmm string
		want string
		bad  bool
	}{
		{"daily", nil, "09:00", "0 9 * * *", false},
		{"weekly", []int{5, 1, 3, 1}, "09:30", "30 9 * * 1,3,5", false},
		{"hourly", nil, "07:15", "15 * * * *", false},
		{"weekly", nil, "09:00", "", true},
		{"weekly", []int{7}, "09:00", "", true},
		{"daily", nil, "25:00", "", true},
		{"daily", nil, "abc", "", true},
		{"monthly", nil, "09:00", "", true},
	}
	for _, c := range cases {
		got, err := Simple(c.kind, c.days, c.hhmm)
		if c.bad {
			if err == nil {
				t.Errorf("%v 應該錯誤", c)
			}
			continue
		}
		if err != nil || got != c.want {
			t.Errorf("%v：得到 %q %v", c, got, err)
		}
	}
}

func TestDescribe(t *testing.T) {
	cases := map[string]string{
		"0 9 * * 1-5":    "週一到週五 09:00",
		"30 9 * * 1,3,5": "週一、三、五 09:30",
		"0 9 * * *":      "每天 09:00",
		"0 * * * *":      "每小時整點",
		"*/15 * * * *":   "每 15 分鐘",
		"0 9 1 * *":      "0 9 1 * *",
		"壞掉":             "壞掉",
	}
	for in, want := range cases {
		if got := Describe(in); got != want {
			t.Errorf("Describe(%q)=%q 要 %q", in, got, want)
		}
	}
}

func TestDue(t *testing.T) {
	list := []*Schedule{
		{ID: "S001", Cron: "0 * * * *", LastRun: "2026-11-06 08:00"},
		{ID: "S002", Cron: "0 * * * *", LastRun: "2026-11-06 08:00", Paused: true},
		{ID: "S003", Cron: "0 * * * *", LastRun: "2026-11-06 10:00"},
		{ID: "S004", Cron: "0 * * * *", LastRun: ""},
		{ID: "S005", Cron: "壞", LastRun: "2026-11-06 08:00"},
	}
	due := Due(list, at("2026-11-06 10:30"))
	if len(due) != 1 || due[0].ID != "S001" {
		t.Errorf("只有 S001 該觸發（漏了兩次也只回一次），得到 %v", due)
	}
}

func TestSkipMissed(t *testing.T) {
	list := []*Schedule{
		{ID: "S001", Cron: "0 9 * * *", LastRun: "2026-11-03 09:00"},
		{ID: "S002", Cron: "0 9 * * *", LastRun: ""},
		{ID: "S003", Cron: "0 12 * * *", LastRun: "2026-11-06 10:00"},
	}
	got := SkipMissed(list, at("2026-11-06 10:00"))
	if got["S001"] != 3 || list[0].LastRun != "2026-11-06 09:00" {
		t.Errorf("S001：%v %q", got, list[0].LastRun)
	}
	if got["S002"] != 0 || list[1].LastRun != "2026-11-06 09:00" {
		t.Errorf("S002：%v %q", got, list[1].LastRun)
	}
	if got["S003"] != 0 || list[2].LastRun != "2026-11-05 12:00" {
		t.Errorf("S003：%v %q", got, list[2].LastRun)
	}
}
