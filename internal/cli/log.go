package cli

import (
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/maimai886/ai-office/internal/board"
	"github.com/maimai886/ai-office/internal/chat"
	"github.com/maimai886/ai-office/internal/company"
	"github.com/maimai886/ai-office/internal/journal"
)

var taskIDRe = regexp.MustCompile(`^[Tt]\d+$`)

// resultText 是日誌檔頭 result 的中文。
var resultText = map[string]string{
	"running": "執行中", "done": "完成", "review": "移交", "needs-boss": "待決策", "blocked": "受阻",
	"failed": "失敗", "asking": "發問", "retry": "重試", "stopped": "已中止", "removed": "任務已移除", "waiting": "等回答",
}

// cmdLog 查工作日誌：今天全公司、某位員工最近 7 天、某個任務整條鏈，或印出單一檔案。
func cmdLog(c *ctx, co *company.Company, args []string) error {
	flags, pos := parse(args)
	if _, ok := flags["full"]; ok {
		name := flags["full"]
		if name == "" && len(pos) > 0 {
			name = pos[0]
		}
		if name == "" {
			return usageError{"--full 後面要接檔名或路徑"}
		}
		return printFullLog(c, co, name)
	}
	if len(pos) > 1 {
		return usageError{"用法：office log [角色代號 | 任務編號] [--date YYYY-MM-DD] [--full 檔名]"}
	}
	day := time.Now()
	dated := false
	if v, ok := flags["date"]; ok {
		d, err := time.ParseInLocation("2006-01-02", v, time.Local)
		if err != nil {
			return usageError{"--date 要寫成 YYYY-MM-DD，例如 2026-11-07"}
		}
		day, dated = d, true
	}
	text, err := logText(co, pos, day, dated)
	if err != nil {
		return err
	}
	c.printf("%s", text)
	return nil
}

// LogText 是 office log 的內容，Telegram 機器人用；arg 空字串是今天全公司，超過 max 字就截斷並提示用電腦看。
func LogText(co *company.Company, arg string, max int) string {
	var pos []string
	if a := strings.TrimSpace(arg); a != "" {
		pos = []string{a}
	}
	text, err := logText(co, pos, time.Now(), false)
	if err != nil {
		text = err.Error()
	}
	text = strings.TrimRight(text, "\n")
	if r := []rune(text); max > 0 && len(r) > max {
		text = string(r[:max]) + "\n……內容太長已截斷，完整內容請在電腦上用 office log 查看"
	}
	return text
}

// logText 依參數產生日誌文字：沒參數是當天全公司、任務編號是整條鏈、其他當成員工代號。
func logText(co *company.Company, pos []string, day time.Time, dated bool) (string, error) {
	var sb strings.Builder
	titles := roleTitles(co)
	runs := co.Runs()

	switch {
	case len(pos) == 0:
		es, err := journal.List(runs, day, day, nil)
		if err != nil {
			return "", err
		}
		if len(es) == 0 {
			fmt.Fprintf(&sb, "%s 沒有執行紀錄。\n", day.Format("2006-01-02"))
			return sb.String(), nil
		}
		for _, e := range es {
			fmt.Fprintf(&sb, "%s\n", logLine(e, titles, false))
		}
	case taskIDRe.MatchString(pos[0]):
		if err := printChain(&sb, co, strings.ToUpper(pos[0]), titles); err != nil {
			return "", err
		}
	default:
		role := pos[0]
		from := day.AddDate(0, 0, -6)
		if dated {
			from = day
		}
		es, err := journal.List(runs, from, day, func(e journal.Entry) bool { return e.Role == role })
		if err != nil {
			return "", err
		}
		if len(es) == 0 {
			fmt.Fprintf(&sb, "%s 沒有執行紀錄。\n", role)
			return sb.String(), nil
		}
		for _, e := range es {
			fmt.Fprintf(&sb, "%s\n", logLine(e, titles, true))
		}
	}
	return sb.String(), nil
}

// logLine 一次執行一行：09:00–09:14 T0012 工程師（claude）完成 改了 2 個檔。
func logLine(e journal.Entry, titles map[string]string, withDate bool) string {
	clock := func(s string) string {
		if len(s) >= 16 {
			return s[11:16]
		}
		return ""
	}
	span := clock(e.Start) + "–" + clock(e.End)
	prefix := ""
	if withDate && len(e.Start) >= 10 {
		prefix = e.Start[:10] + " "
	}
	result := or(resultText[e.Result], e.Result)
	tail := ""
	if len(e.Changed) > 0 {
		tail = fmt.Sprintf(" 改了 %d 個檔", len(e.Changed))
	}
	kind := ""
	switch e.Kind {
	case board.KindQuestion:
		kind = "［回答問題］"
	case board.KindChatReply:
		kind = "［聊天回覆］"
	}
	return fmt.Sprintf("%s%s %s %s%s（%s）%s%s  → %s", prefix, span, e.Task, kind, or(titles[e.Role], e.Role), e.Engine, result, tail, filepath.Base(filepath.Dir(e.Path))+"/"+filepath.Base(e.Path))
}

type logRow struct {
	key  string
	line string
}

// printChain 印出任務整條鏈的執行與相關聊天，依時間排序。
func printChain(w io.Writer, co *company.Company, id string, titles map[string]string) error {
	tasks, _ := board.LoadAll(co.Board())
	set, err := journal.ChainTasks(tasks, id)
	if err != nil {
		return err
	}
	entries, err := journal.Chain(co.Runs(), tasks, id)
	if err != nil {
		return err
	}
	var rows []logRow
	for _, e := range entries {
		rows = append(rows, logRow{e.Start, logLine(e, titles, true)})
	}
	msgs, err := chat.After(co.Chat(), "00010101-0000")
	if err != nil {
		return err
	}
	for _, m := range msgs {
		if m.Task != "" && set[m.Task] {
			rows = append(rows, logRow{m.TS, "· " + m.TS[:min(len(m.TS), 10)] + " " + chatLine(m, titles)})
		}
	}
	if len(rows) == 0 {
		fmt.Fprintf(w, "%s 這條鏈沒有執行紀錄。\n", id)
		return nil
	}
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].key < rows[j].key })
	for _, r := range rows {
		fmt.Fprintf(w, "%s\n", r.line)
	}
	return nil
}

// printFullLog 印出一份日誌。只認 log/runs 底下的檔案：純檔名會在裡面找，路徑必須落在裡面。
func printFullLog(c *ctx, co *company.Company, name string) error {
	root, err := filepath.EvalSymlinks(co.Runs())
	if err != nil {
		return fmt.Errorf("找不到日誌資料夾 %s", co.Runs())
	}
	var target string
	if !strings.ContainsAny(name, `/\`) {
		var found []string
		for _, n := range []string{name, name + ".md"} {
			filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
				if err == nil && !d.IsDir() && d.Name() == n {
					found = append(found, p)
				}
				return nil
			})
			if len(found) > 0 {
				break
			}
		}
		// 每天編號重新算，同名檔取最新的一天，其他天提示完整寫法
		sort.Strings(found)
		if len(found) > 0 {
			target = found[len(found)-1]
		}
		if len(found) > 1 {
			var others []string
			for _, p := range found[:len(found)-1] {
				others = append(others, filepath.Base(filepath.Dir(p))+"/"+filepath.Base(p))
			}
			fmt.Fprintf(c.err, "另外 %d 天也有同名檔，印的是最新的；要看其他天請寫 %s\n", len(others), strings.Join(others, "、"))
		}
	} else {
		cands := []string{name}
		if !filepath.IsAbs(name) {
			cands = append(cands, filepath.Join(root, name))
		}
		for _, cand := range cands {
			if st, err := os.Stat(cand); err == nil && !st.IsDir() {
				target = cand
				break
			}
		}
	}
	if target == "" {
		return fmt.Errorf("找不到日誌 %s", name)
	}
	real, err := filepath.EvalSymlinks(target)
	if err != nil {
		return fmt.Errorf("找不到日誌 %s", name)
	}
	if abs, err := filepath.Abs(real); err == nil {
		real = abs
	}
	rel, err := filepath.Rel(root, real)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return fmt.Errorf("只能查看 %s 底下的日誌", co.Runs())
	}
	data, err := os.ReadFile(real)
	if err != nil {
		return err
	}
	c.printf("%s", data)
	if !strings.HasSuffix(string(data), "\n") {
		c.printf("\n")
	}
	return nil
}

// pruneDue 判斷該不該清舊紀錄：本地日期和上次清的日期不同，而且已過 00:05。
func pruneDue(last string, now time.Time) bool {
	if last == now.Format("2006-01-02") {
		return false
	}
	return last == "" || now.Hour() > 0 || now.Minute() >= 5
}

// pruneOld 刪掉超過 log_days 的日誌與聊天紀錄。
func pruneOld(co *company.Company, now time.Time) error {
	days := co.Cfg.LogDays
	if days <= 0 {
		return nil
	}
	if err := journal.Prune(co.Runs(), days, now); err != nil {
		return err
	}
	return chat.Prune(co.Chat(), days, now)
}
