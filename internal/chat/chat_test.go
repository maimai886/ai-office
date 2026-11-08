package chat

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

var t0 = time.Date(2026, 11, 8, 10, 0, 0, 0, time.Local)

func mustAppend(t *testing.T, dir string, m Message, now time.Time) Message {
	t.Helper()
	out, err := Append(dir, m, now)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestAppendIDAndThread(t *testing.T) {
	dir := t.TempDir()
	a := mustAppend(t, dir, Message{From: "designer", Text: "一"}, t0)
	b := mustAppend(t, dir, Message{From: "engineer", Text: "二"}, t0)
	c := mustAppend(t, dir, Message{From: "designer", Text: "三", ReplyTo: b.ID}, t0)
	if a.ID != "20261108-0001" || b.ID != "20261108-0002" || c.ID != "20261108-0003" {
		t.Fatalf("ID 錯: %s %s %s", a.ID, b.ID, c.ID)
	}
	if a.Thread != a.ID || b.Thread != b.ID {
		t.Fatalf("沒有 ReplyTo 時 Thread 應為自己的 ID")
	}
	if c.Thread != b.Thread {
		t.Fatalf("Thread 應沿用被回覆訊息: %s", c.Thread)
	}
	if a.Kind != KindChat || a.TS != "2026-11-08 10:00:00" {
		t.Fatalf("Kind 或 TS 錯: %+v", a)
	}
}

func TestBossAlwaysStartsNewThread(t *testing.T) {
	dir := t.TempDir()
	a := mustAppend(t, dir, Message{From: "designer", Text: "x"}, t0)
	b := mustAppend(t, dir, Message{From: "boss", Text: "y", ReplyTo: a.ID}, t0)
	if b.Thread != b.ID {
		t.Fatalf("老闆的訊息 Thread 應為自己的 ID: %s", b.Thread)
	}
}

func TestRecentAndCrossDay(t *testing.T) {
	dir := t.TempDir()
	yesterday := t0.AddDate(0, 0, -1)
	mustAppend(t, dir, Message{From: "a", Text: "1"}, yesterday)
	mustAppend(t, dir, Message{From: "a", Text: "2"}, yesterday)
	mustAppend(t, dir, Message{From: "a", Text: "3"}, t0)
	got, err := Recent(dir, 3)
	if err != nil || len(got) != 3 {
		t.Fatalf("got %v %v", got, err)
	}
	if got[0].Text != "1" || got[1].Text != "2" || got[2].Text != "3" {
		t.Fatalf("順序錯: %+v", got)
	}
	got, _ = Recent(dir, 2)
	if len(got) != 2 || got[0].Text != "2" || got[1].Text != "3" {
		t.Fatalf("Recent(2) 錯: %+v", got)
	}
}

func TestAfter(t *testing.T) {
	dir := t.TempDir()
	for _, s := range []string{"1", "2", "3"} {
		mustAppend(t, dir, Message{From: "a", Text: s}, t0)
	}
	got, err := After(dir, "20261108-0001")
	if err != nil || len(got) != 2 || got[0].Text != "2" || got[1].Text != "3" {
		t.Fatalf("got %+v %v", got, err)
	}
	all, _ := After(dir, "")
	if len(all) != 3 {
		t.Fatalf("空 afterID 應回全部: %+v", all)
	}
}

func TestBadLineSkipped(t *testing.T) {
	dir := t.TempDir()
	mustAppend(t, dir, Message{From: "a", Text: "1"}, t0)
	f, _ := os.OpenFile(filepath.Join(dir, "2026-11-08.jsonl"), os.O_APPEND|os.O_WRONLY, 0o644)
	f.WriteString("{壞掉\n")
	f.Close()
	mustAppend(t, dir, Message{From: "a", Text: "2"}, t0)
	got, err := Recent(dir, 10)
	if err != nil || len(got) != 2 {
		t.Fatalf("got %+v %v", got, err)
	}
}

func TestGetAndThread(t *testing.T) {
	dir := t.TempDir()
	a := mustAppend(t, dir, Message{From: "a", Text: "1"}, t0)
	mustAppend(t, dir, Message{From: "b", Text: "other"}, t0)
	mustAppend(t, dir, Message{From: "b", Text: "re", ReplyTo: a.ID}, t0.AddDate(0, 0, 1))
	g, ok := Get(dir, a.ID)
	if !ok || g.Text != "1" {
		t.Fatalf("Get 失敗")
	}
	if _, ok := Get(dir, "20261108-0099"); ok {
		t.Fatalf("不存在的 ID 不該找到")
	}
	th, err := Thread(dir, a.ID)
	if err != nil || len(th) != 2 || th[1].Text != "re" {
		t.Fatalf("Thread 錯: %+v %v", th, err)
	}
}

func TestMentions(t *testing.T) {
	got := Mentions("@designer 和 @ghost，a@b.com @designer", []string{"designer", "engineer"})
	if !reflect.DeepEqual(got, []string{"designer"}) {
		t.Fatalf("got %v", got)
	}
}

func TestPrune(t *testing.T) {
	dir := t.TempDir()
	old := filepath.Join(dir, "2026-09-29.jsonl")
	keep := filepath.Join(dir, "2026-11-07.jsonl")
	os.WriteFile(old, []byte("{}\n"), 0o644)
	os.WriteFile(keep, []byte("{}\n"), 0o644)
	if err := Prune(dir, 30, t0); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Fatalf("舊檔應被刪")
	}
	if _, err := os.Stat(keep); err != nil {
		t.Fatalf("昨天的檔應保留")
	}
}
