// Package chat 是公司聊天室的儲存。
// 一天一個檔，檔名 YYYY-MM-DD.jsonl，一行一則 JSON 訊息。
package chat

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	KindChat   = "chat"
	KindSystem = "system"
	KindAsk    = "ask"
	KindAnswer = "answer"
)

const (
	dayLayout = "2006-01-02"
	tsLayout  = "2006-01-02 15:04:05"
	// 往前最多找幾天的檔案
	maxFiles = 31
)

type Message struct {
	ID      string `json:"id"`
	TS      string `json:"ts"`
	From    string `json:"from"`
	Text    string `json:"text"`
	ReplyTo string `json:"reply_to,omitempty"`
	Thread  string `json:"thread"`
	Task    string `json:"task,omitempty"`
	Kind    string `json:"kind"`
}

var mu sync.Mutex

const (
	lockName  = ".lock"
	lockRetry = 20 * time.Millisecond
	lockWait  = 2 * time.Second
	lockStale = 10 * time.Second
)

// acquireFileLock 用 .lock 檔擋住其他程序同時寫入，超過 10 秒的鎖視為遺留並清掉。
func acquireFileLock(dir string) (func(), error) {
	path := filepath.Join(dir, lockName)
	deadline := time.Now().Add(lockWait)
	for {
		f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		if err == nil {
			f.Close()
			return func() { os.Remove(path) }, nil
		}
		if !os.IsExist(err) {
			return nil, err
		}
		if st, serr := os.Stat(path); serr == nil && time.Since(st.ModTime()) > lockStale {
			os.Remove(path)
			continue
		}
		if time.Now().After(deadline) {
			return nil, fmt.Errorf("等不到聊天室鎖: %s", path)
		}
		time.Sleep(lockRetry)
	}
}

func dayFile(dir, day string) string { return filepath.Join(dir, day+".jsonl") }

// idDay 把 ID 前面的 YYYYMMDD 轉成 YYYY-MM-DD，格式不對回空字串。
func idDay(id string) string {
	if len(id) < 8 {
		return ""
	}
	t, err := time.Parse("20060102", id[:8])
	if err != nil {
		return ""
	}
	return t.Format(dayLayout)
}

// days 回傳資料夾裡所有日期檔的日期，從舊排到新。
func days(dir string) []string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".jsonl") {
			continue
		}
		day := strings.TrimSuffix(name, ".jsonl")
		if _, err := time.Parse(dayLayout, day); err != nil {
			continue
		}
		out = append(out, day)
	}
	sort.Strings(out)
	return out
}

// readDay 讀一天的訊息，壞行跳過，檔案不存在回空。
func readDay(dir, day string) []Message {
	f, err := os.Open(dayFile(dir, day))
	if err != nil {
		return nil
	}
	defer f.Close()
	var out []Message
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64*1024), 4*1024*1024)
	for sc.Scan() {
		var m Message
		if json.Unmarshal(sc.Bytes(), &m) == nil && m.ID != "" {
			out = append(out, m)
		}
	}
	return out
}

// countLines 數檔案裡的非空行，壞行也算，這樣流水號不會重複。
func countLines(path string) int {
	f, err := os.Open(path)
	if err != nil {
		return 0
	}
	defer f.Close()
	n := 0
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64*1024), 4*1024*1024)
	for sc.Scan() {
		if strings.TrimSpace(sc.Text()) != "" {
			n++
		}
	}
	return n
}

// Append 補上 ID、TS、Thread 後寫進 now 那天的檔案。
// 老闆的訊息永遠自己開新串，其他人有 ReplyTo 時沿用被回覆訊息的串。
func Append(dir string, m Message, now time.Time) (Message, error) {
	mu.Lock()
	defer mu.Unlock()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return m, err
	}
	unlock, err := acquireFileLock(dir)
	if err != nil {
		return m, err
	}
	defer unlock()
	day := now.Format(dayLayout)
	path := dayFile(dir, day)
	m.ID = fmt.Sprintf("%s-%04d", now.Format("20060102"), countLines(path)+1)
	m.TS = now.Format(tsLayout)
	if m.Kind == "" {
		m.Kind = KindChat
	}
	m.Thread = m.ID
	if m.From != "boss" && m.ReplyTo != "" {
		if parent, ok := Get(dir, m.ReplyTo); ok && parent.Thread != "" {
			m.Thread = parent.Thread
		}
	}
	data, err := json.Marshal(m)
	if err != nil {
		return m, err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return m, err
	}
	defer f.Close()
	if _, err := f.Write(append(data, '\n')); err != nil {
		return m, err
	}
	return m, nil
}

// Recent 回傳最近 n 則，從最舊排到最新，最多往前找 31 個日期檔。
func Recent(dir string, n int) ([]Message, error) {
	if n <= 0 {
		return []Message{}, nil
	}
	ds := days(dir)
	if len(ds) > maxFiles {
		ds = ds[len(ds)-maxFiles:]
	}
	var rev [][]Message
	total := 0
	for i := len(ds) - 1; i >= 0 && total < n; i-- {
		msgs := readDay(dir, ds[i])
		rev = append(rev, msgs)
		total += len(msgs)
	}
	var all []Message
	for i := len(rev) - 1; i >= 0; i-- {
		all = append(all, rev[i]...)
	}
	if len(all) > n {
		all = all[len(all)-n:]
	}
	if all == nil {
		all = []Message{}
	}
	return all, nil
}

// idRe 是合法訊息 ID 的格式。
var idRe = regexp.MustCompile(`^\d{8}-\d{4,}$`)

// After 回傳 ID 大於 afterID 的所有訊息，從 afterID 那天的檔案一路讀到最新，由舊到新。
// afterID 格式不對時回傳錯誤。
// afterID 空字串只回最新一個日期檔的全部訊息，想從現在開始看的呼叫端要先用 Recent(1) 取得游標。
func After(dir, afterID string) ([]Message, error) {
	ds := days(dir)
	out := []Message{}
	if afterID == "" {
		if len(ds) > 0 {
			out = append(out, readDay(dir, ds[len(ds)-1])...)
		}
		return out, nil
	}
	from := idDay(afterID)
	if !idRe.MatchString(afterID) || from == "" {
		return nil, fmt.Errorf("afterID 格式不對: %q", afterID)
	}
	for _, d := range ds {
		if d < from {
			continue
		}
		for _, m := range readDay(dir, d) {
			if m.ID > afterID {
				out = append(out, m)
			}
		}
	}
	return out, nil
}

// Get 依 ID 找一則，ID 前綴的日期決定去哪個檔找。
func Get(dir, id string) (Message, bool) {
	day := idDay(id)
	if day == "" {
		return Message{}, false
	}
	for _, m := range readDay(dir, day) {
		if m.ID == id {
			return m, true
		}
	}
	return Message{}, false
}

// Thread 回傳同一串的所有訊息，從串的起始日往後找。
func Thread(dir, thread string) ([]Message, error) {
	start := idDay(thread)
	out := []Message{}
	if start == "" {
		return out, nil
	}
	n := 0
	for _, d := range days(dir) {
		if d < start {
			continue
		}
		if n++; n > maxFiles {
			break
		}
		for _, m := range readDay(dir, d) {
			if m.Thread == thread {
				out = append(out, m)
			}
		}
	}
	return out, nil
}

var mentionRe = regexp.MustCompile(`@([a-z0-9-]+)`)

// Mentions 取出文字裡的 @代號，只留 known 裡有的，去重並保留出現順序。
// @ 前一個字元是英數字時不算，避免誤抓 email。
func Mentions(text string, known []string) []string {
	ok := map[string]bool{}
	for _, k := range known {
		ok[k] = true
	}
	out := []string{}
	seen := map[string]bool{}
	for _, loc := range mentionRe.FindAllStringSubmatchIndex(text, -1) {
		if loc[0] > 0 {
			prev := text[loc[0]-1]
			if prev >= 'a' && prev <= 'z' || prev >= 'A' && prev <= 'Z' || prev >= '0' && prev <= '9' {
				continue
			}
		}
		name := text[loc[2]:loc[3]]
		if ok[name] && !seen[name] {
			seen[name] = true
			out = append(out, name)
		}
	}
	return out
}

// Prune 刪掉早於 now 減 keepDays 天的日期檔。
func Prune(dir string, keepDays int, now time.Time) error {
	cutoff := now.AddDate(0, 0, -keepDays).Format(dayLayout)
	for _, d := range days(dir) {
		if d < cutoff {
			if err := os.Remove(dayFile(dir, d)); err != nil && !os.IsNotExist(err) {
				return err
			}
		}
	}
	return nil
}
