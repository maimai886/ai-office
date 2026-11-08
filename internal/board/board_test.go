package board

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const sample = `---
id: T0007
title: 登入頁加上忘記密碼
project: shop
role: engineer
engine:
status: todo
then: [reviewer, boss]
after: [T0006]
parent: T0005
chain: T0005
round: 2
created: 2026-11-08 10:00
created_by: ceo
---

## 交代
要做什麼。
第二行。

## 討論
- 2026-11-08 10:42 reviewer：有 2 個問題

## 回報
完成了。
`

func TestParseRender(t *testing.T) {
	task, err := Parse(sample, "/x/T0007.md")
	if err != nil {
		t.Fatal(err)
	}
	if task.ID != "T0007" || task.Project != "shop" || task.Round != 2 || task.Chain != "T0005" {
		t.Fatalf("欄位不對: %+v", task)
	}
	if !reflect.DeepEqual(task.Then, []string{"reviewer", "boss"}) || !reflect.DeepEqual(task.After, []string{"T0006"}) {
		t.Fatalf("清單不對: then=%v after=%v", task.Then, task.After)
	}
	if task.Brief != "要做什麼。\n第二行。" || !strings.Contains(task.Discussion, "有 2 個問題") || task.Report != "完成了。" {
		t.Fatalf("區段不對: brief=%q disc=%q report=%q", task.Brief, task.Discussion, task.Report)
	}
	again, err := Parse(task.Render(), "")
	if err != nil {
		t.Fatal(err)
	}
	again.Path = task.Path
	if !reflect.DeepEqual(again, task) {
		t.Fatalf("往返後不一樣:\n%+v\n%+v", again, task)
	}
}

func TestParseRejectsMissingID(t *testing.T) {
	if _, err := Parse("---\ntitle: x\n---\n", ""); err == nil {
		t.Fatal("沒有 id 應該報錯")
	}
}

func TestSaveLoadAllAndNextID(t *testing.T) {
	dir := t.TempDir()
	if NextID(dir) != "T0001" {
		t.Fatal(NextID(dir))
	}
	for _, id := range []string{"T0007", "T0002"} {
		if err := Save(dir, &Task{ID: id, Title: "x", Role: "engineer", Status: Todo}); err != nil {
			t.Fatal(err)
		}
	}
	os.WriteFile(filepath.Join(dir, "T0009.md"), []byte("---\nbroken"), 0o644)
	tasks, errs := LoadAll(dir)
	if len(tasks) != 2 || tasks[0].ID != "T0002" || tasks[1].ID != "T0007" {
		t.Fatalf("排序或數量不對: %v", tasks)
	}
	if len(errs) != 1 {
		t.Fatalf("壞檔應該回報一個錯誤，得到 %v", errs)
	}
	if NextID(dir) != "T0010" {
		t.Fatalf("NextID 應該跳過壞檔編號，得到 %s", NextID(dir))
	}
	if Find(tasks, "T0007") == nil || Find(tasks, "T9999") != nil {
		t.Fatal("Find 不對")
	}
}

func TestAddDiscussion(t *testing.T) {
	task := &Task{ID: "T0001"}
	task.AddDiscussion("10:42", "reviewer", "有 2 個問題")
	task.AddDiscussion("10:55", "engineer", "已修正")
	if task.Discussion != "- 10:42 reviewer：有 2 個問題\n- 10:55 engineer：已修正" {
		t.Fatalf("%q", task.Discussion)
	}
}

func TestIsOpen(t *testing.T) {
	for s, want := range map[string]bool{Todo: true, Doing: true, Review: true, NeedsBoss: true, Blocked: true, Failed: false, Done: false} {
		if (&Task{Status: s}).Open() != want {
			t.Errorf("%s Open 應該是 %v", s, want)
		}
	}
}

func TestParseRenderCollabFields(t *testing.T) {
	text := "---\nid: T0010\ntitle: 問設計\nproject: shop\nrole: engineer\nengine:\nstatus: waiting\nkind: question\nchat_msg: M0003\nsession: abc-123\nasks: 2\nask_to: designer\ncreated: 2026-11-08 10:00\ncreated_by: ceo\n---\n\n## 交代\nx\n\n## 討論\n\n## 回報\n"
	task, err := Parse(text, "")
	if err != nil {
		t.Fatal(err)
	}
	if task.Kind != KindQuestion || task.ChatMsg != "M0003" || task.Session != "abc-123" || task.Asks != 2 || task.AskTo != "designer" || task.Status != Waiting {
		t.Fatalf("欄位不對: %+v", task)
	}
	again, err := Parse(task.Render(), "")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(again, task) {
		t.Fatalf("往返後不一樣:\n%+v\n%+v", again, task)
	}
	if StatusText["waiting"] != "等回答" || KindChatReply != "chat-reply" || !task.Open() {
		t.Fatal("waiting 常數或文字不對")
	}
	zero := &Task{ID: "T0011", Status: Todo}
	if strings.Contains(zero.Render(), "asks: 0") {
		t.Fatal("Asks 為 0 不該寫出")
	}
}

func TestParseRenderResume(t *testing.T) {
	task := &Task{ID: "T0012", Title: "x", Role: "engineer", Status: Todo, Round: 1, Session: "s-1", Resume: "T0013"}
	again, err := Parse(task.Render(), "")
	if err != nil {
		t.Fatal(err)
	}
	if again.Resume != "T0013" || !strings.Contains(task.Render(), "resume: T0013") {
		t.Fatalf("resume 往返不對: %+v", again)
	}
}
