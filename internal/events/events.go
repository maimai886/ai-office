// Package events 記公司裡發生的事，給辦公室畫面的「今天的動態」和除錯用。
// 一行一筆 JSON，寫在工作區 log/events.jsonl。
package events

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"
)

type Event struct {
	TS      string `json:"ts"`
	Task    string `json:"task,omitempty"`
	Project string `json:"project,omitempty"`
	Role    string `json:"role,omitempty"`
	Kind    string `json:"kind"`
	Text    string `json:"text"`
}

var mu sync.Mutex

func file(dir string) string { return filepath.Join(dir, "events.jsonl") }

func Append(dir string, e Event) error {
	if e.TS == "" {
		e.TS = time.Now().Format("2006-01-02 15:04:05")
	}
	data, err := json.Marshal(e)
	if err != nil {
		return err
	}
	mu.Lock()
	defer mu.Unlock()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(file(dir), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = f.Write(append(data, '\n'))
	return err
}

// Recent 取最新的 n 筆，新的在前。
func Recent(dir string, n int) []Event {
	f, err := os.Open(file(dir))
	if err != nil {
		return nil
	}
	defer f.Close()
	var all []Event
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	for sc.Scan() {
		var e Event
		if json.Unmarshal(sc.Bytes(), &e) == nil {
			all = append(all, e)
		}
	}
	out := []Event{}
	for i := len(all) - 1; i >= 0 && len(out) < n; i-- {
		out = append(out, all[i])
	}
	return out
}
