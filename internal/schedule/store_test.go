package schedule

import (
	"path/filepath"
	"reflect"
	"testing"
)

func TestLoadMissing(t *testing.T) {
	list, err := Load(filepath.Join(t.TempDir(), "none.json"))
	if err != nil || list == nil || len(list) != 0 {
		t.Errorf("不存在的檔要回空清單：%v %v", list, err)
	}
}

func TestSaveLoadRoundTrip(t *testing.T) {
	p := filepath.Join(t.TempDir(), "sub", "schedules.json")
	in := []*Schedule{
		{ID: "S001", Cron: "0 9 * * 1-5", Project: "p", Role: "r", Title: "日報", Body: "寫日報", Then: []string{"a"}, LastRun: "2026-11-06 09:00", LastTask: "T1"},
		{ID: "S002", Cron: "0 * * * *", Paused: true},
	}
	if err := Save(p, in); err != nil {
		t.Fatal(err)
	}
	out, err := Load(p)
	if err != nil || !reflect.DeepEqual(in, out) {
		t.Errorf("往返不一致：%v %v", out, err)
	}
}

func TestNextID(t *testing.T) {
	if got := NextID(nil); got != "S001" {
		t.Errorf("空清單得到 %s", got)
	}
	list := []*Schedule{{ID: "S001"}, {ID: "S007"}, {ID: "亂"}}
	if got := NextID(list); got != "S008" {
		t.Errorf("得到 %s", got)
	}
}
