package report

import "testing"

func TestParseFull(t *testing.T) {
	out := `我先讀了檔案……
===OFFICE-REPORT===
result: done
summary: 忘記密碼完成
issues: 0
---
做了 A、B。
沒驗到 C。
===NEW-TASK===
role: tester
title: 實際測試忘記密碼
---
請用測試帳號跑一次。
===NEW-TASK===
role: researcher
title: 查寄信服務
---
比較兩家。
===END===
`
	r, ok := Parse(out)
	if !ok {
		t.Fatal("應該找到回報")
	}
	if r.Result != "done" || r.Summary != "忘記密碼完成" || !r.HasIssues || r.Issues != 0 {
		t.Fatalf("%+v", r)
	}
	if r.Body != "做了 A、B。\n沒驗到 C。" {
		t.Fatalf("body=%q", r.Body)
	}
	if len(r.NewTasks) != 2 || r.NewTasks[0].Role != "tester" || r.NewTasks[1].Body != "比較兩家。" {
		t.Fatalf("new tasks %+v", r.NewTasks)
	}
}

func TestParseTakesLastReport(t *testing.T) {
	out := "===OFFICE-REPORT===\nresult: blocked\nsummary: 舊的\n---\nx\n===END===\n雜訊\n===OFFICE-REPORT===\nresult: done\nsummary: 新的\nissues: 2\n---\ny\n===END==="
	r, ok := Parse(out)
	if !ok || r.Summary != "新的" || r.Issues != 2 {
		t.Fatalf("%+v", r)
	}
}

func TestParseMissing(t *testing.T) {
	if _, ok := Parse("什麼都沒有"); ok {
		t.Fatal("沒有區塊應該回傳 false")
	}
}

func TestParseNoIssuesAndBadResult(t *testing.T) {
	r, ok := Parse("===OFFICE-REPORT===\nresult: maybe\nsummary: x\n---\n內容")
	if !ok || r.Result != "blocked" || r.HasIssues {
		t.Fatalf("%+v", r)
	}
}

func TestTail(t *testing.T) {
	if Tail("a\nb\nc\nd", 2) != "c\nd" || Tail("a", 5) != "a" {
		t.Fatal(Tail("a\nb\nc\nd", 2))
	}
}
