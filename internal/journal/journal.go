// Package journal 記錄每次執行的完整內容：誰做的、交代了什麼、輸出了什麼、改了哪些檔。
// 每次執行一個檔，放在 runs/YYYY-MM-DD/<任務>-<角色>-<第幾次>.md，檔頭可以不讀內文就列出來。
package journal

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/maimai886/ai-office/internal/board"
	"github.com/maimai886/ai-office/internal/front"
)

// TimeLayout 是檔頭裡 start、end 的格式。
const TimeLayout = "2006-01-02 15:04:05"

const dayLayout = "2006-01-02"

var headerKeys = []string{"task", "project", "role", "engine", "session", "kind", "start", "end", "result", "changed"}

// Entry 是一次執行的檔頭。
type Entry struct {
	Task, Project, Role, Engine, Session, Kind, Result string
	Start, End                                         string
	Changed                                            []string
	Path                                               string // 檔案完整路徑
	Resumed                                            bool   // 只給 Begin 用，決定內文標題是「接續內容」還是「交代」
}

// oneLine 檔頭每個值只能一行。
func oneLine(s string) string {
	return strings.TrimSpace(strings.NewReplacer("\r", " ", "\n", " ").Replace(s))
}

// maxChanged 是檔頭最多記幾個檔名，超過的合成最後一項。
const maxChanged = 50

func capChanged(list []string) []string {
	if len(list) <= maxChanged {
		return list
	}
	out := append([]string(nil), list[:maxChanged]...)
	return append(out, fmt.Sprintf("…共 %d 個", len(list)))
}

func (e Entry) meta() map[string]string {
	return map[string]string{
		"task": oneLine(e.Task), "project": oneLine(e.Project), "role": oneLine(e.Role), "engine": oneLine(e.Engine),
		"session": oneLine(e.Session), "kind": oneLine(e.Kind), "start": e.Start, "end": e.End,
		"result": oneLine(e.Result), "changed": oneLine(strings.Join(capChanged(e.Changed), ", ")),
	}
}

func safeName(s string) string {
	return strings.Map(func(r rune) rune {
		if strings.ContainsRune(`<>:"/\|?*`, r) || r < 32 {
			return '_'
		}
		return r
	}, s)
}

// NewPath 回傳 runs/YYYY-MM-DD/<task>-<role>-<n>.md，n 取該資料夾裡已有的最大號碼加一，重啟也不會覆蓋。
func NewPath(runsDir, task, role string, now time.Time) string {
	dir := filepath.Join(runsDir, now.Format(dayLayout))
	prefix := safeName(task) + "-" + safeName(role) + "-"
	max := 0
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		name := e.Name()
		if !strings.HasPrefix(name, prefix) || !strings.HasSuffix(name, ".md") {
			continue
		}
		if n, err := strconv.Atoi(strings.TrimSuffix(strings.TrimPrefix(name, prefix), ".md")); err == nil && n > max {
			max = n
		}
	}
	return filepath.Join(dir, prefix+strconv.Itoa(max+1)+".md")
}

// Begin 建檔並寫入檔頭（result 先寫 running）與交代段落，回傳的寫入器接著寫完整輸出。
func Begin(path string, e Entry, prompt string) (io.WriteCloser, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return nil, err
	}
	e.Result = "running"
	heading := "交代"
	if e.Resumed {
		heading = "接續內容"
	}
	text := front.Render(headerKeys, e.meta(), "## "+heading+"\n"+strings.TrimRight(prompt, "\n")+"\n\n## 完整輸出\n")
	if _, err := io.WriteString(f, text); err != nil {
		f.Close()
		return nil, err
	}
	return f, nil
}

// splitHeader 把檔案切成檔頭和其餘內容，內容原封不動。
func splitHeader(text string) (header, rest string, ok bool) {
	if !strings.HasPrefix(text, "---\n") {
		return "", text, false
	}
	end := strings.Index(text[4:], "\n---\n")
	if end < 0 {
		return "", text, false
	}
	cut := 4 + end + 5
	return text[:cut], text[cut:], true
}

// Finish 改寫檔頭的 end、result、changed，內文不動。
func Finish(path string, end time.Time, result string, changed []string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	header, rest, ok := splitHeader(string(data))
	if !ok {
		return fmt.Errorf("%s 沒有檔頭", path)
	}
	e := entryFrom(header)
	e.End, e.Result, e.Changed = end.Format(TimeLayout), result, changed
	var b strings.Builder
	b.WriteString(strings.TrimSuffix(front.Render(headerKeys, e.meta(), ""), "\n"))
	b.WriteString(rest)
	tmp, err := os.CreateTemp(filepath.Dir(path), ".finish-*.tmp")
	if err != nil {
		return err
	}
	_, werr := tmp.WriteString(b.String())
	cerr := tmp.Close()
	if werr != nil || cerr != nil {
		os.Remove(tmp.Name())
		if werr != nil {
			return werr
		}
		return cerr
	}
	if err := os.Chmod(tmp.Name(), 0o644); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	return nil
}

func entryFrom(header string) Entry {
	meta, _, _ := front.Parse(header)
	return Entry{
		Task: meta["task"], Project: meta["project"], Role: meta["role"], Engine: meta["engine"],
		Session: meta["session"], Kind: meta["kind"], Result: meta["result"],
		Start: meta["start"], End: meta["end"], Changed: front.List(meta["changed"]),
	}
}

// readEntry 只讀檔頭。
func readEntry(path string) (Entry, bool) {
	f, err := os.Open(path)
	if err != nil {
		return Entry{}, false
	}
	defer f.Close()
	// 檔頭讀到結尾的 --- 為止，最多讀 256KB。
	const maxHeader = 256 * 1024
	var buf []byte
	chunk := make([]byte, 16*1024)
	var header string
	for {
		n, err := f.Read(chunk)
		buf = append(buf, chunk[:n]...)
		if h, _, ok := splitHeader(string(buf)); ok {
			header = h
			break
		}
		if err != nil || len(buf) >= maxHeader {
			return Entry{}, false
		}
	}
	e := entryFrom(header)
	e.Path = path
	return e, true
}

var dayRe = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)

func isDay(name string) bool {
	if !dayRe.MatchString(name) {
		return false
	}
	_, err := time.Parse(dayLayout, name)
	return err == nil
}

// List 讀 runs 底下所有檔頭，依 Start 排序。from、to 是零值代表不設限，只比日期。filter 為 nil 代表全部。
func List(runsDir string, from, to time.Time, filter func(Entry) bool) ([]Entry, error) {
	days, err := os.ReadDir(runsDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	lo, hi := "", ""
	if !from.IsZero() {
		lo = from.Format(dayLayout)
	}
	if !to.IsZero() {
		hi = to.Format(dayLayout)
	}
	var out []Entry
	for _, d := range days {
		name := d.Name()
		if !d.IsDir() || !isDay(name) || (lo != "" && name < lo) || (hi != "" && name > hi) {
			continue
		}
		files, _ := os.ReadDir(filepath.Join(runsDir, name))
		for _, f := range files {
			if f.IsDir() || !strings.HasSuffix(f.Name(), ".md") {
				continue
			}
			e, ok := readEntry(filepath.Join(runsDir, name, f.Name()))
			if ok && (filter == nil || filter(e)) {
				out = append(out, e)
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Start != out[j].Start {
			return out[i].Start < out[j].Start
		}
		return out[i].Path < out[j].Path
	})
	return out, nil
}

// ChainTasks 回傳某任務整條交接鏈的任務編號：同一個流程起點的所有任務，
// 加上 Parent 在其中的問題任務與聊天回覆任務。找不到任務回傳錯誤。
func ChainTasks(tasks []*board.Task, id string) (map[string]bool, error) {
	t := board.Find(tasks, id)
	if t == nil {
		return nil, fmt.Errorf("找不到任務 %s", id)
	}
	head := t.ChainID()
	set := map[string]bool{}
	for _, x := range tasks {
		if x.ChainID() == head {
			set[x.ID] = true
		}
	}
	set[head] = true
	for _, x := range tasks {
		if (x.Kind == board.KindQuestion || x.Kind == board.KindChatReply) && set[x.Parent] {
			set[x.ID] = true
		}
	}
	return set, nil
}

// Chain 回傳某任務整條交接鏈，加上它的問題、聊天回覆任務的所有 Entry。
func Chain(runsDir string, tasks []*board.Task, id string) ([]Entry, error) {
	set, err := ChainTasks(tasks, id)
	if err != nil {
		return nil, err
	}
	return List(runsDir, time.Time{}, time.Time{}, func(e Entry) bool { return set[e.Task] })
}

// Prune 刪掉超過 days 天的日期資料夾。
func Prune(runsDir string, days int, now time.Time) error {
	entries, err := os.ReadDir(runsDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	cutoff := now.AddDate(0, 0, -days).Format(dayLayout)
	for _, e := range entries {
		if e.IsDir() && isDay(e.Name()) && e.Name() < cutoff {
			if err := os.RemoveAll(filepath.Join(runsDir, e.Name())); err != nil {
				return err
			}
		}
	}
	return nil
}
