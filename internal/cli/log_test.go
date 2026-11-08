package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/maimai886/ai-office/internal/board"
	"github.com/maimai886/ai-office/internal/chat"
	"github.com/maimai886/ai-office/internal/company"
	"github.com/maimai886/ai-office/internal/journal"
)

// seedRun 寫一筆已完成的日誌。
func seedRun(t *testing.T, dir, task, role, kind, result string, at time.Time, changed ...string) string {
	t.Helper()
	runs := filepath.Join(dir, "log", "runs")
	p := journal.NewPath(runs, task, role, at)
	w, err := journal.Begin(p, journal.Entry{Task: task, Project: "shop", Role: role, Engine: "claude", Kind: kind, Start: at.Format(journal.TimeLayout)}, "交代 "+task)
	if err != nil {
		t.Fatal(err)
	}
	w.Write([]byte("輸出 " + task + "\n"))
	w.Close()
	if err := journal.Finish(p, at.Add(14*time.Minute), result, changed); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestLogToday(t *testing.T) {
	dir := newCompany(t)
	hire(t, dir, "engineer")
	at := time.Now().Truncate(time.Minute)
	seedRun(t, dir, "T0012", "engineer", "work", "done", at, "a.go", "b.go")
	seedRun(t, dir, "T0013", "engineer", "work", "done", at.AddDate(0, 0, -2))
	o, e, code := run(t, "", "log")
	if code != 0 {
		t.Fatal(e)
	}
	if !strings.Contains(o, "T0012") || strings.Contains(o, "T0013") || !strings.Contains(o, "完成 改了 2 個檔") || !strings.Contains(o, "（claude）") {
		t.Fatalf("今天的日誌不對: %s", o)
	}
	if !strings.Contains(o, at.Format("15:04")+"–"+at.Add(14*time.Minute).Format("15:04")) {
		t.Fatalf("要有時間範圍: %s", o)
	}
	o, _, _ = run(t, "", "log", "--date", at.AddDate(0, 0, -2).Format("2006-01-02"))
	if !strings.Contains(o, "T0013") || strings.Contains(o, "T0012") {
		t.Fatalf("--date 不對: %s", o)
	}
}

func TestLogRoleAndChain(t *testing.T) {
	dir := newCompany(t)
	hire(t, dir, "engineer", "reviewer", "designer")
	at := time.Now().Truncate(time.Second)
	board.Save(filepath.Join(dir, "board"), &board.Task{ID: "T0001", Title: "a", Project: "shop", Role: "engineer"})
	board.Save(filepath.Join(dir, "board"), &board.Task{ID: "T0002", Title: "b", Project: "shop", Role: "reviewer", Chain: "T0001", Parent: "T0001"})
	board.Save(filepath.Join(dir, "board"), &board.Task{ID: "T0003", Title: "c", Project: "shop", Role: "designer", Kind: board.KindQuestion, Parent: "T0001"})
	board.Save(filepath.Join(dir, "board"), &board.Task{ID: "T0009", Title: "z", Project: "shop", Role: "designer"})
	seedRun(t, dir, "T0001", "engineer", "work", "asking", at)
	seedRun(t, dir, "T0003", "designer", "question", "done", at.Add(time.Minute))
	seedRun(t, dir, "T0002", "reviewer", "work", "done", at.Add(2*time.Minute))
	seedRun(t, dir, "T0009", "designer", "work", "done", at.Add(3*time.Minute))
	chat.Append(filepath.Join(dir, "chat"), chat.Message{From: "engineer", Text: "想請教設計", Task: "T0001", Kind: chat.KindChat}, at.Add(30*time.Second))
	chat.Append(filepath.Join(dir, "chat"), chat.Message{From: "boss", Text: "無關的話", Task: "T0009", Kind: chat.KindChat}, at.Add(31*time.Second))

	o, e, code := run(t, "", "log", "T0001")
	if code != 0 {
		t.Fatal(e)
	}
	for _, want := range []string{"T0001", "T0002", "T0003", "想請教設計"} {
		if !strings.Contains(o, want) {
			t.Fatalf("鏈缺少 %q: %s", want, o)
		}
	}
	if strings.Contains(o, "T0009") || strings.Contains(o, "無關的話") {
		t.Fatalf("不該包含別條鏈: %s", o)
	}
	titles := roleTitles(mustOpen(t, dir))
	if !strings.Contains(o, titles["engineer"]+"（claude）") || !strings.Contains(o, titles["reviewer"]+"（claude）") || titles["engineer"] == titles["reviewer"] {
		t.Fatalf("要看得到兩位角色: %s", o)
	}
	if strings.Index(o, "想請教設計") < strings.Index(o, "T0001") || strings.Index(o, "想請教設計") > strings.Index(o, "T0003") {
		t.Fatalf("聊天要依時間插在中間: %s", o)
	}
	o, _, _ = run(t, "", "log", "designer")
	if !strings.Contains(o, "T0003") || !strings.Contains(o, "T0009") || strings.Contains(o, "T0001") {
		t.Fatalf("角色日誌不對: %s", o)
	}
}

func TestLogFull(t *testing.T) {
	dir := newCompany(t)
	p := seedRun(t, dir, "T0012", "engineer", "work", "done", time.Now())
	o, e, code := run(t, "", "log", "--full", filepath.Base(p))
	if code != 0 || !strings.Contains(o, "輸出 T0012") {
		t.Fatalf("用檔名: %s %s", o, e)
	}
	if o, _, code := run(t, "", "log", "--full", p); code != 0 || !strings.Contains(o, "輸出 T0012") {
		t.Fatalf("用完整路徑: %s", o)
	}
	outside := filepath.Join(t.TempDir(), "secret.md")
	os.WriteFile(outside, []byte("機密"), 0o644)
	for _, bad := range []string{outside, filepath.Join(filepath.Dir(p), "..", "..", "..", "office.json"), "../../office.json", "nope.md"} {
		o, _, code := run(t, "", "log", "--full", bad)
		if code == 0 || strings.Contains(o, "機密") {
			t.Fatalf("%q 應該被拒絕: %s", bad, o)
		}
	}
}

func TestPruneDue(t *testing.T) {
	d := func(day int, h, m int) time.Time { return time.Date(2026, 11, day, h, m, 0, 0, time.Local) }
	if pruneDue("2026-11-08", d(8, 23, 0)) {
		t.Error("同一天不用清")
	}
	if pruneDue("2026-11-08", d(9, 0, 4)) {
		t.Error("00:05 之前不清")
	}
	if !pruneDue("2026-11-08", d(9, 0, 5)) {
		t.Error("隔天 00:05 要清")
	}
	if !pruneDue("", d(8, 12, 0)) {
		t.Error("從沒清過要清")
	}
}

func mustOpen(t *testing.T, dir string) *company.Company {
	t.Helper()
	co, err := company.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	return co
}

func TestLogFullSameNameManyDays(t *testing.T) {
	dir := newCompany(t)
	now := time.Now()
	seedRun(t, dir, "T0012", "engineer", "work", "done", now.AddDate(0, 0, -1))
	// 另一天同名檔的輸出不同，用來分辨印的是哪一份
	old := seedRun(t, dir, "T0012", "engineer", "work", "done", now)
	older := filepath.Join(filepath.Dir(filepath.Dir(old)), now.AddDate(0, 0, -1).Format("2006-01-02"), "T0012-engineer-1.md")
	data, _ := os.ReadFile(older)
	os.WriteFile(older, []byte(strings.Replace(string(data), "輸出 T0012", "舊的一份", 1)), 0o644)

	l, _, _ := run(t, "", "log", "engineer")
	if !strings.Contains(l, now.Format("2006-01-02")+"/T0012-engineer-1.md") {
		t.Fatalf("行尾要有日期開頭的路徑: %s", l)
	}
	out, errs, code := run(t, "", "log", "--full", "T0012-engineer-1.md")
	if code != 0 || strings.Contains(out, "舊的一份") || !strings.Contains(out, "輸出 T0012") {
		t.Fatalf("同名要印最新: %s", out)
	}
	if !strings.Contains(errs, now.AddDate(0, 0, -1).Format("2006-01-02")+"/T0012-engineer-1.md") {
		t.Fatalf("要提示其他天: %q", errs)
	}
	out, _, code = run(t, "", "log", "--full", now.AddDate(0, 0, -1).Format("2006-01-02")+"/T0012-engineer-1.md")
	if code != 0 || !strings.Contains(out, "舊的一份") {
		t.Fatalf("日期前綴要印那天的: %s", out)
	}
}
