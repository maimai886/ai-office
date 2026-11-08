package board

import (
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func TestCreate同時建立編號不重複(t *testing.T) {
	dir := t.TempDir()
	var wg sync.WaitGroup
	ids := make([]string, 20)
	errs := make([]error, 20)
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			tk := &Task{Title: "同時", Role: "engineer", Status: Todo, Round: 1}
			errs[i] = Create(dir, tk)
			ids[i] = tk.ID
		}(i)
	}
	wg.Wait()
	seen := map[string]bool{}
	for i, id := range ids {
		if errs[i] != nil || id == "" || seen[id] {
			t.Fatalf("第 %d 個：%q %v", i, id, errs[i])
		}
		seen[id] = true
	}
	files, _ := filepath.Glob(filepath.Join(dir, "T*.md"))
	tasks, bad := LoadAll(dir)
	if len(files) != 20 || len(tasks) != 20 || len(bad) != 0 {
		t.Fatalf("檔案 %d 個，讀得到 %d 個，壞的 %v", len(files), len(tasks), bad)
	}
}

func TestCreate別的程式先佔走編號就換下一個(t *testing.T) {
	dir := t.TempDir()
	createHook = func(path string) {
		if filepath.Base(path) == "T0001.md" {
			os.WriteFile(path, []byte("別的程式寫的"), 0o644)
		}
	}
	t.Cleanup(func() { createHook = nil })
	tk := &Task{Title: "a", Role: "engineer", Status: Todo, Round: 1}
	if err := Create(dir, tk); err != nil || tk.ID != "T0002" || tk.Path != filepath.Join(dir, "T0002.md") {
		t.Fatalf("%v %+v", err, tk)
	}
	if data, _ := os.ReadFile(filepath.Join(dir, "T0001.md")); string(data) != "別的程式寫的" {
		t.Fatal("不能蓋掉別人的檔")
	}
	loaded, err := Load(dir, "T0002")
	if err != nil || loaded.Title != "a" {
		t.Fatalf("%v %+v", err, loaded)
	}
	left, _ := filepath.Glob(filepath.Join(dir, "*tmp*"))
	if len(left) != 0 {
		t.Fatalf("暫存檔要清掉：%v", left)
	}
}
