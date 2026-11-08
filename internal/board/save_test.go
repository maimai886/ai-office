package board

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestSave同時存同一張任務都成功(t *testing.T) {
	dir := t.TempDir()
	var wg sync.WaitGroup
	errs := make(chan error, 40)
	for i := 0; i < 40; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			task, _ := Parse(sample, "")
			errs <- Save(dir, task)
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("同時存檔失敗: %v", err)
		}
	}
	left, _ := filepath.Glob(filepath.Join(dir, "*"))
	if len(left) != 1 || filepath.Base(left[0]) != "T0007.md" {
		t.Errorf("不該留下暫存檔: %v", left)
	}
}

func TestSave有人開著檔案時改名會重試(t *testing.T) {
	dir := t.TempDir()
	task, _ := Parse(sample, "")
	if err := Save(dir, task); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(filepath.Join(dir, "T0007.md"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	task.Title = "改過的標題"
	if err := Save(dir, task); err != nil {
		t.Fatalf("有人讀著檔案時也要存得進去: %v", err)
	}
	data, _ := os.ReadFile(filepath.Join(dir, "T0007.md"))
	if !strings.Contains(string(data), "改過的標題") {
		t.Errorf("沒存進去: %s", data)
	}
}
