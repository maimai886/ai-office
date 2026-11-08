package report

import (
	"strings"
	"testing"
)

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

func TestParseAsk(t *testing.T) {
	out := "===OFFICE-REPORT===\nresult: asking\nsummary: 要問設計\n---\n內文\n===ASK===\nto: designer\n按鈕顏色？\n第二行\n===NEW-TASK===\nrole: tester\ntitle: 測\n---\n請測\n===END===\n"
	r, ok := Parse(out)
	if !ok || r.Result != "asking" || r.AskTo != "designer" || r.Question != "按鈕顏色？\n第二行" {
		t.Fatalf("發問解析不對: %+v", r)
	}
	if len(r.NewTasks) != 1 || r.NewTasks[0].Role != "tester" || r.Body != "內文" {
		t.Fatalf("新任務或內文不對: %+v", r)
	}
	// 新任務在前、發問在後
	out2 := "===OFFICE-REPORT===\nresult: asking\nsummary: s\n---\n內文\n===NEW-TASK===\nrole: tester\ntitle: 測\n---\n請測\n===ASK===\nto: designer\n問題\n===END===\n"
	r2, _ := Parse(out2)
	if r2.AskTo != "designer" || r2.Question != "問題" || len(r2.NewTasks) != 1 || r2.NewTasks[0].Body != "請測" {
		t.Fatalf("順序顛倒解析不對: %+v", r2)
	}
}

func TestParseAskingIncomplete(t *testing.T) {
	r, _ := Parse("===OFFICE-REPORT===\nresult: asking\nsummary: 問\n---\nx\n===END===\n")
	if r.Result != "blocked" || !strings.Contains(r.Summary, "發問格式不完整") {
		t.Fatalf("沒有 ASK 應轉 blocked: %+v", r)
	}
	r, _ = Parse("===OFFICE-REPORT===\nresult: asking\nsummary: 問\n---\nx\n===ASK===\n沒有收件人\n===END===\n")
	if r.Result != "blocked" {
		t.Fatalf("沒有 to 應轉 blocked: %+v", r)
	}
}

func TestParseChat(t *testing.T) {
	out := "===OFFICE-CHAT===\n舊的\n===END===\n中間\n===OFFICE-CHAT===\n  新的回覆\n第二行  \n===END===\n"
	got, ok := ParseChat(out)
	if !ok || got != "新的回覆\n第二行" {
		t.Fatalf("got %q %v", got, ok)
	}
	if _, ok := ParseChat("沒有區塊"); ok {
		t.Fatal("沒有區塊應回 false")
	}
}
