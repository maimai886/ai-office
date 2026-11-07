package events

import "testing"

func TestAppendRecent(t *testing.T) {
	dir := t.TempDir()
	for _, s := range []string{"一", "二", "三"} {
		if err := Append(dir, Event{Task: "T1", Kind: "done", Text: s}); err != nil {
			t.Fatal(err)
		}
	}
	got := Recent(dir, 2)
	if len(got) != 2 || got[0].Text != "三" || got[1].Text != "二" || got[0].TS == "" {
		t.Fatalf("應該新的在前、自動補時間: %+v", got)
	}
	if len(Recent(t.TempDir(), 5)) != 0 {
		t.Fatal("沒有紀錄時回傳空的")
	}
}
