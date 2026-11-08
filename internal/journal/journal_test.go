package journal

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/maimai886/ai-office/internal/board"
)

var t0 = time.Date(2026, 11, 8, 9, 0, 12, 0, time.Local)

func TestNewPathIncrements(t *testing.T) {
	runs := t.TempDir()
	p1 := NewPath(runs, "T0012", "engineer", t0)
	if filepath.Base(p1) != "T0012-engineer-1.md" || filepath.Base(filepath.Dir(p1)) != "2026-11-08" {
		t.Fatalf("路徑不對: %s", p1)
	}
	w, err := Begin(p1, Entry{Task: "T0012", Role: "engineer", Start: t0.Format(TimeLayout)}, "做登入頁")
	if err != nil {
		t.Fatal(err)
	}
	w.Close()
	if p2 := NewPath(runs, "T0012", "engineer", t0); filepath.Base(p2) != "T0012-engineer-2.md" {
		t.Fatalf("第二次要是 -2: %s", p2)
	}
	if p3 := NewPath(runs, "T0012", "reviewer", t0); filepath.Base(p3) != "T0012-reviewer-1.md" {
		t.Fatalf("不同角色重新算: %s", p3)
	}
}

func begin(t *testing.T, runs, task, role, kind string, at time.Time) string {
	t.Helper()
	p := NewPath(runs, task, role, at)
	w, err := Begin(p, Entry{Task: task, Project: "shop", Role: role, Engine: "claude", Session: "s1", Kind: kind, Start: at.Format(TimeLayout)}, "交代內容")
	if err != nil {
		t.Fatal(err)
	}
	w.Write([]byte("引擎輸出一行\r\n第二行\n"))
	w.Close()
	return p
}

func TestBeginFinishList(t *testing.T) {
	runs := t.TempDir()
	p := begin(t, runs, "T0012", "engineer", "work", t0)
	es, _ := List(runs, time.Time{}, time.Time{}, nil)
	if len(es) != 1 || es[0].Result != "running" {
		t.Fatalf("剛開始要是 running: %+v", es)
	}
	if err := Finish(p, t0.Add(14*time.Minute), "asking", []string{"src/a.ts", "src/b.ts"}); err != nil {
		t.Fatal(err)
	}
	es, err := List(runs, time.Time{}, time.Time{}, nil)
	if err != nil || len(es) != 1 {
		t.Fatalf("%v %+v", err, es)
	}
	e := es[0]
	if e.Result != "asking" || e.End != "2026-11-08 09:14:12" || len(e.Changed) != 2 || e.Changed[1] != "src/b.ts" ||
		e.Task != "T0012" || e.Session != "s1" || e.Kind != "work" || e.Path != p {
		t.Fatalf("檔頭不對: %+v", e)
	}
	data, _ := os.ReadFile(p)
	s := string(data)
	if !strings.Contains(s, "## 交代\n交代內容") || !strings.Contains(s, "## 完整輸出\n") || !strings.Contains(s, "引擎輸出一行\r\n第二行\n") {
		t.Fatalf("內文被改壞: %q", s)
	}
}

func TestResumedHeading(t *testing.T) {
	p := filepath.Join(t.TempDir(), "x.md")
	w, _ := Begin(p, Entry{Task: "T1", Role: "a", Start: t0.Format(TimeLayout), Resumed: true}, "答案")
	w.Close()
	data, _ := os.ReadFile(p)
	if !strings.Contains(string(data), "## 接續內容\n答案") {
		t.Fatalf("接續要用接續內容標題: %q", data)
	}
}

func TestListRangeAndFilter(t *testing.T) {
	runs := t.TempDir()
	begin(t, runs, "T1", "engineer", "work", t0)
	begin(t, runs, "T2", "writer", "work", t0.Add(time.Hour))
	begin(t, runs, "T3", "engineer", "work", t0.AddDate(0, 0, -3))
	es, _ := List(runs, t0, t0, nil)
	if len(es) != 2 || es[0].Task != "T1" || es[1].Task != "T2" {
		t.Fatalf("單日要依時間排: %+v", es)
	}
	es, _ = List(runs, t0.AddDate(0, 0, -7), t0, func(e Entry) bool { return e.Role == "engineer" })
	if len(es) != 2 || es[0].Task != "T3" {
		t.Fatalf("篩選不對: %+v", es)
	}
}

func TestChainIncludesQuestions(t *testing.T) {
	runs := t.TempDir()
	begin(t, runs, "T0001", "engineer", "work", t0)
	begin(t, runs, "T0002", "reviewer", "work", t0.Add(time.Minute))
	begin(t, runs, "T0003", "designer", "question", t0.Add(2*time.Minute))
	begin(t, runs, "T0004", "writer", "work", t0.Add(3*time.Minute))
	tasks := []*board.Task{
		{ID: "T0001"},
		{ID: "T0002", Chain: "T0001", Parent: "T0001"},
		{ID: "T0003", Kind: board.KindQuestion, Parent: "T0001"},
		{ID: "T0004"},
	}
	es, err := Chain(runs, tasks, "T0002")
	if err != nil || len(es) != 3 || es[2].Task != "T0003" {
		t.Fatalf("鏈要含問題任務: %v %+v", err, es)
	}
	if _, err := Chain(runs, tasks, "T9999"); err == nil {
		t.Fatal("找不到任務要回錯誤")
	}
}

func TestPrune(t *testing.T) {
	runs := t.TempDir()
	begin(t, runs, "T1", "a", "work", t0.AddDate(0, 0, -40))
	begin(t, runs, "T2", "a", "work", t0.AddDate(0, 0, -5))
	os.MkdirAll(filepath.Join(runs, "notes"), 0o755)
	if err := Prune(runs, 30, t0); err != nil {
		t.Fatal(err)
	}
	es, _ := List(runs, time.Time{}, time.Time{}, nil)
	if len(es) != 1 || es[0].Task != "T2" {
		t.Fatalf("40 天前的要被刪: %+v", es)
	}
	if _, err := os.Stat(filepath.Join(runs, "notes")); err != nil {
		t.Fatal("非日期資料夾不能刪")
	}
}

func TestManyChangedStillListed(t *testing.T) {
	runs := t.TempDir()
	p := begin(t, runs, "T1", "engineer", "work", t0)
	var many []string
	for i := 0; i < 500; i++ {
		many = append(many, fmt.Sprintf("src/很長的資料夾名稱/子資料夾/檔案%04d.go", i))
	}
	if err := Finish(p, t0.Add(time.Minute), "done", many); err != nil {
		t.Fatal(err)
	}
	es, _ := List(runs, time.Time{}, time.Time{}, nil)
	if len(es) != 1 || len(es[0].Changed) != 51 || es[0].Changed[50] != "…共 500 個" || es[0].Result != "done" {
		t.Fatalf("檔頭超過上限也要列得出來: %+v", es)
	}
	data, _ := os.ReadFile(p)
	if !strings.Contains(string(data), "引擎輸出一行\r\n第二行\n") {
		t.Fatal("內文被改壞")
	}
	left, _ := filepath.Glob(filepath.Join(filepath.Dir(p), ".finish-*"))
	if len(left) != 0 {
		t.Fatalf("暫存檔沒清掉: %v", left)
	}
}

func TestLargeHeaderRead(t *testing.T) {
	runs := t.TempDir()
	p := filepath.Join(runs, "2026-11-08", "T1-a-1.md")
	os.MkdirAll(filepath.Dir(p), 0o755)
	big := strings.Repeat("x", 40*1024)
	os.WriteFile(p, []byte("---\ntask: T1\nrole: a\nstart: 2026-11-08 09:00:00\nchanged: "+big+"\n---\n\n## 交代\n"), 0o644)
	es, _ := List(runs, time.Time{}, time.Time{}, nil)
	if len(es) != 1 || es[0].Task != "T1" {
		t.Fatalf("40KB 檔頭要讀得到: %+v", es)
	}
}
