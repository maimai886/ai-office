// Package schedule 處理定時任務：cron 解析、排程檔讀寫、判斷哪些排程該觸發。
package schedule

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Cron 是解析好的五個欄位，每個欄位用 bitset 記錄允許的值。
type Cron struct {
	min, hour, dom, month, dow uint64
	domStar, dowStar           bool
}

const formatHelp = "格式是五個欄位「分 時 日 月 週」，用空白隔開，例如 0 9 * * 1-5 代表週一到週五早上 9 點"

func cronErr(format string, args ...any) error {
	return fmt.Errorf("%s。%s", fmt.Sprintf(format, args...), formatHelp)
}

// ParseCron 解析五欄位 cron，支援 *、n、a-b、a,b、*/n、a-b/n。
func ParseCron(s string) (*Cron, error) {
	f := strings.Fields(s)
	if len(f) != 5 {
		return nil, cronErr("排程需要 5 個欄位，現在有 %d 個", len(f))
	}
	var c Cron
	var err error
	if c.min, err = parseField(f[0], 0, 59, "分"); err != nil {
		return nil, err
	}
	if c.hour, err = parseField(f[1], 0, 23, "時"); err != nil {
		return nil, err
	}
	if c.dom, err = parseField(f[2], 1, 31, "日"); err != nil {
		return nil, err
	}
	if c.month, err = parseField(f[3], 1, 12, "月"); err != nil {
		return nil, err
	}
	if c.dow, err = parseField(f[4], 0, 7, "週"); err != nil {
		return nil, err
	}
	// 週日可以寫 0 或 7，統一成 0。
	if c.dow&(1<<7) != 0 {
		c.dow = c.dow&^(1<<7) | 1
	}
	c.domStar = strings.HasPrefix(f[2], "*")
	c.dowStar = strings.HasPrefix(f[4], "*")
	return &c, nil
}

func parseField(s string, lo, hi int, name string) (uint64, error) {
	var bits uint64
	for _, part := range strings.Split(s, ",") {
		rng, stepStr, hasStep := strings.Cut(part, "/")
		step := 1
		if hasStep {
			n, err := strconv.Atoi(stepStr)
			if err != nil || n < 1 {
				return 0, cronErr("「%s」欄位的間隔 %q 不對", name, stepStr)
			}
			step = n
		}
		var a, b int
		switch {
		case rng == "*":
			a, b = lo, hi
			if name == "週" {
				b = 6
			}
		case strings.Contains(rng, "-"):
			x, y, _ := strings.Cut(rng, "-")
			var err1, err2 error
			a, err1 = strconv.Atoi(x)
			b, err2 = strconv.Atoi(y)
			if err1 != nil || err2 != nil {
				return 0, cronErr("「%s」欄位的範圍 %q 看不懂", name, rng)
			}
		default:
			n, err := strconv.Atoi(rng)
			if err != nil {
				return 0, cronErr("「%s」欄位的值 %q 不是數字", name, rng)
			}
			a, b = n, n
			if hasStep {
				b = hi
			}
		}
		if a < lo || b > hi || a > b {
			return 0, cronErr("「%s」欄位的 %q 超出 %d 到 %d", name, part, lo, hi)
		}
		for v := a; v <= b; v += step {
			bits |= 1 << uint(v)
		}
	}
	return bits, nil
}

func has(bits uint64, v int) bool { return bits&(1<<uint(v)) != 0 }

func (c *Cron) dayMatch(t time.Time) bool {
	d := has(c.dom, t.Day())
	w := has(c.dow, int(t.Weekday()))
	if c.domStar || c.dowStar {
		return d && w
	}
	return d || w
}

// Match 判斷這一分鐘是否到點。
func (c *Cron) Match(t time.Time) bool {
	return has(c.min, t.Minute()) && has(c.hour, t.Hour()) &&
		has(c.month, int(t.Month())) && c.dayMatch(t)
}

// Next 回傳嚴格晚於 after 的下一個到點整分鐘，五年內找不到就回零值。
// 時間用 after 所在的時區算，遇到夏令時間不存在的分鐘會跳過。
func (c *Cron) Next(after time.Time) time.Time {
	loc := after.Location()
	t := time.Date(after.Year(), after.Month(), after.Day(), after.Hour(), after.Minute(), 0, 0, loc).Add(time.Minute)
	limit := after.Year() + 5
	// 迴圈上限只是保險，正常五年內遠用不到。
	for i := 0; i < 200000; i++ {
		if t.Year() > limit {
			return time.Time{}
		}
		y, m, d := t.Year(), t.Month(), t.Day()
		h, mi := t.Hour(), t.Minute()
		var nt time.Time
		switch {
		case !has(c.month, int(m)):
			nt = time.Date(y, m+1, 1, 0, 0, 0, 0, loc)
		case !c.dayMatch(t):
			nt = time.Date(y, m, d+1, 0, 0, 0, 0, loc)
		case !has(c.hour, h):
			nt = time.Date(y, m, d, h+1, 0, 0, 0, loc)
		case !has(c.min, mi):
			nt = time.Date(y, m, d, h, mi+1, 0, 0, loc)
		default:
			return t
		}
		// 夏令切換時 Date 可能退回去，強制往前走才不會卡住。
		if !nt.After(t) {
			nt = t.Add(time.Minute)
		}
		t = nt
	}
	return time.Time{}
}

func parseHHMM(s string) (int, int, error) {
	h, m, ok := strings.Cut(s, ":")
	hh, err1 := strconv.Atoi(h)
	mm, err2 := strconv.Atoi(m)
	if !ok || err1 != nil || err2 != nil || hh < 0 || hh > 23 || mm < 0 || mm > 59 {
		return 0, 0, fmt.Errorf("時間 %q 格式不對，要像 09:00", s)
	}
	return hh, mm, nil
}

// Simple 把網頁的簡易選法轉成 cron。kind 是 daily、weekly、hourly。
func Simple(kind string, weekdays []int, hhmm string) (string, error) {
	h, m, err := parseHHMM(hhmm)
	if err != nil {
		return "", err
	}
	switch kind {
	case "daily":
		return fmt.Sprintf("%d %d * * *", m, h), nil
	case "hourly":
		return fmt.Sprintf("%d * * * *", m), nil
	case "weekly":
		seen := map[int]bool{}
		var ds []int
		for _, d := range weekdays {
			if d < 0 || d > 6 {
				return "", fmt.Errorf("星期 %d 不對，要 0 到 6，0 是週日", d)
			}
			if !seen[d] {
				seen[d] = true
				ds = append(ds, d)
			}
		}
		if len(ds) == 0 {
			return "", fmt.Errorf("每週重複至少要選一天")
		}
		sort.Ints(ds)
		strs := make([]string, len(ds))
		for i, d := range ds {
			strs[i] = strconv.Itoa(d)
		}
		return fmt.Sprintf("%d %d * * %s", m, h, strings.Join(strs, ",")), nil
	}
	return "", fmt.Errorf("重複方式 %q 不認得，只能是 daily、weekly、hourly", kind)
}

var weekdayNames = []string{"日", "一", "二", "三", "四", "五", "六"}

// Describe 把常見的 cron 轉成中文，看不懂的格式就回原字串。
func Describe(cron string) string {
	if _, err := ParseCron(cron); err != nil {
		return cron
	}
	f := strings.Fields(cron)
	if strings.HasPrefix(f[0], "*/") && f[1] == "*" && f[2] == "*" && f[3] == "*" && f[4] == "*" {
		if n, err := strconv.Atoi(f[0][2:]); err == nil {
			return fmt.Sprintf("每 %d 分鐘", n)
		}
		return cron
	}
	m, errM := strconv.Atoi(f[0])
	if errM != nil || f[2] != "*" || f[3] != "*" {
		return cron
	}
	if f[1] == "*" && f[4] == "*" && m == 0 {
		return "每小時整點"
	}
	h, errH := strconv.Atoi(f[1])
	if errH != nil {
		return cron
	}
	clock := fmt.Sprintf("%02d:%02d", h, m)
	if f[4] == "*" {
		return "每天 " + clock
	}
	if days := describeDays(f[4]); days != "" {
		return days + " " + clock
	}
	return cron
}

func weekdayName(s string) (string, bool) {
	n, err := strconv.Atoi(s)
	if err != nil || n < 0 || n > 7 {
		return "", false
	}
	return weekdayNames[n%7], true
}

func describeDays(s string) string {
	if a, b, ok := strings.Cut(s, "-"); ok && !strings.Contains(s, ",") {
		x, ok1 := weekdayName(a)
		y, ok2 := weekdayName(b)
		if !ok1 || !ok2 {
			return ""
		}
		return "週" + x + "到週" + y
	}
	var names []string
	for _, p := range strings.Split(s, ",") {
		n, ok := weekdayName(p)
		if !ok {
			return ""
		}
		names = append(names, n)
	}
	return "週" + strings.Join(names, "、")
}
