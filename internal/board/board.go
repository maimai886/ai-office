// Package board 是任務清單：工作區 board/ 底下一個任務一個 Markdown 檔。
package board

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/maimai886/ai-office/internal/atomicfile"
	"github.com/maimai886/ai-office/internal/front"
)

const (
	Todo      = "todo"
	Doing     = "doing"
	Review    = "review"
	NeedsBoss = "needs-boss"
	Blocked   = "blocked"
	Failed    = "failed"
	Done      = "done"
	Waiting   = "waiting"
)

// 任務種類
const (
	KindChatReply = "chat-reply"
	KindQuestion  = "question"
)

// StatusText 是畫面和指令輸出用的中文狀態。
var StatusText = map[string]string{
	Todo: "待派", Doing: "執行中", Review: "移交中", NeedsBoss: "待決策",
	Blocked: "受阻", Failed: "失敗", Done: "完成", Waiting: "等回答",
}

type Task struct {
	ID         string
	Title      string
	Project    string
	Role       string
	Engine     string
	Status     string
	Then       []string
	After      []string
	Parent     string
	Chain      string
	Round      int
	Target     string // 職務研究任務要建立的角色代號
	Kind       string // 空字串是一般任務，chat-reply 是回聊天室，question 是被問的問題
	ChatMsg    string // 觸發這個任務的聊天室訊息編號
	Session    string // 對話代號，接續時使用
	Asks       int    // 這個任務已經發問的次數
	AskTo      string // 等哪個角色回答
	Resume     string // 剛回答完的問題任務編號，下次開工用它接續對話
	Created    string
	CreatedBy  string
	Brief      string
	Discussion string
	Report     string
	Path       string
}

var keys = []string{"id", "title", "project", "role", "engine", "status", "then", "after", "parent", "chain", "round", "target", "kind", "chat_msg", "session", "asks", "ask_to", "resume", "created", "created_by"}

// Open 代表這個任務還沒結束（完成和失敗以外都算）。
func (t *Task) Open() bool { return t.Status != Done && t.Status != Failed }

// ChainID 是整個流程移交的第一個任務編號。
func (t *Task) ChainID() string {
	if t.Chain != "" {
		return t.Chain
	}
	return t.ID
}

func Parse(text, path string) (*Task, error) {
	meta, body, err := front.Parse(text)
	if err != nil {
		return nil, err
	}
	if meta["id"] == "" {
		return nil, errors.New("任務檔缺少 id")
	}
	round, _ := strconv.Atoi(meta["round"])
	if round == 0 {
		round = 1
	}
	t := &Task{
		ID: meta["id"], Title: meta["title"], Project: meta["project"], Role: meta["role"],
		Engine: meta["engine"], Status: meta["status"], Then: front.List(meta["then"]),
		After: front.List(meta["after"]), Parent: meta["parent"], Chain: meta["chain"],
		Round: round, Target: meta["target"], Created: meta["created"], CreatedBy: meta["created_by"], Path: path,
	}
	asks, _ := strconv.Atoi(meta["asks"])
	t.Kind, t.ChatMsg, t.Session, t.Asks, t.AskTo = meta["kind"], meta["chat_msg"], meta["session"], asks, meta["ask_to"]
	t.Resume = meta["resume"]
	if t.Status == "" {
		t.Status = Todo
	}
	sections := splitSections(body)
	t.Brief, t.Discussion, t.Report = sections["交代"], sections["討論"], sections["回報"]
	return t, nil
}

// splitSections 依「## 標題」把內文切開。
func splitSections(body string) map[string]string {
	out := map[string]string{}
	current := ""
	var buf []string
	flush := func() {
		if current != "" {
			out[current] = strings.TrimSpace(strings.Join(buf, "\n"))
		}
	}
	for _, line := range strings.Split(body, "\n") {
		if strings.HasPrefix(line, "## ") {
			flush()
			current, buf = strings.TrimSpace(line[3:]), nil
			continue
		}
		buf = append(buf, line)
	}
	flush()
	return out
}

func (t *Task) Render() string {
	meta := map[string]string{
		"id": t.ID, "title": t.Title, "project": t.Project, "role": t.Role, "engine": t.Engine,
		"status": t.Status, "then": front.FormatList(t.Then), "after": front.FormatList(t.After),
		"parent": t.Parent, "chain": t.Chain, "round": strconv.Itoa(t.Round), "target": t.Target,
		"created": t.Created, "created_by": t.CreatedBy,
		"kind": t.Kind, "chat_msg": t.ChatMsg, "session": t.Session, "ask_to": t.AskTo, "resume": t.Resume,
	}
	if t.Asks > 0 {
		meta["asks"] = strconv.Itoa(t.Asks)
	}
	if t.Round == 0 {
		meta["round"] = "1"
	}
	body := fmt.Sprintf("## 交代\n%s\n\n## 討論\n%s\n\n## 回報\n%s\n", t.Brief, t.Discussion, t.Report)
	return front.Render(keys, meta, body)
}

func (t *Task) AddDiscussion(when, who, text string) {
	line := fmt.Sprintf("- %s %s：%s", when, who, text)
	if t.Discussion == "" {
		t.Discussion = line
	} else {
		t.Discussion += "\n" + line
	}
}

func fileFor(dir, id string) string { return filepath.Join(dir, id+".md") }

// Save 先寫暫存檔再改名，排程器和網頁同時讀也不會讀到寫一半的檔。
func Save(dir string, t *Task) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	path := fileFor(dir, t.ID)
	if err := atomicfile.Write(path, []byte(t.Render()), 0o644); err != nil {
		return err
	}
	t.Path = path
	return nil
}

// createMu 讓同一個程式裡同時建立任務時一個一個來。
var createMu sync.Mutex

// createHook 測試用，在搶編號之前呼叫，模擬別的程式剛好先佔走。
var createHook func(path string)

// Create 建立新任務：自己取編號，用不會覆蓋的方式建檔。
// 別的程式剛好先佔走這個編號時換下一個，最多試 50 次。更新已有的任務用 Save。
func Create(dir string, t *Task) error {
	createMu.Lock()
	defer createMu.Unlock()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, "new-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	tmp.Close()
	defer os.Remove(tmpPath)
	for i := 0; i < 50; i++ {
		t.ID = NextID(dir)
		path := fileFor(dir, t.ID)
		if err := os.WriteFile(tmpPath, []byte(t.Render()), 0o644); err != nil {
			return err
		}
		if createHook != nil {
			createHook(path)
		}
		// 硬連結碰到已存在的檔會失敗，不會蓋掉；成功時新檔一出現就是完整內容
		err := os.Link(tmpPath, path)
		if err == nil {
			t.Path = path
			return nil
		}
		if errors.Is(err, fs.ErrExist) {
			continue
		}
		// 不支援硬連結的磁碟改用只建新檔的方式
		f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if errors.Is(err, fs.ErrExist) {
			continue
		}
		if err != nil {
			return err
		}
		_, werr := f.WriteString(t.Render())
		if cerr := f.Close(); werr == nil {
			werr = cerr
		}
		if werr != nil {
			return werr
		}
		t.Path = path
		return nil
	}
	return fmt.Errorf("試了 50 個編號都被佔走，無法建立任務")
}

func Load(dir, id string) (*Task, error) {
	data, err := os.ReadFile(fileFor(dir, id))
	if err != nil {
		return nil, err
	}
	return Parse(string(data), fileFor(dir, id))
}

// LoadAll 讀出全部任務，照編號排序；壞掉的檔不中斷，另外回報。
func LoadAll(dir string) ([]*Task, []error) {
	files, _ := filepath.Glob(filepath.Join(dir, "T*.md"))
	var tasks []*Task
	var errs []error
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err == nil {
			var t *Task
			if t, err = Parse(string(data), f); err == nil {
				tasks = append(tasks, t)
				continue
			}
		}
		errs = append(errs, fmt.Errorf("%s：%w", filepath.Base(f), err))
	}
	sort.Slice(tasks, func(i, j int) bool { return tasks[i].ID < tasks[j].ID })
	return tasks, errs
}

// NextID 取下一個編號；壞掉的檔也佔編號，避免蓋掉。
func NextID(dir string) string {
	files, _ := filepath.Glob(filepath.Join(dir, "T*.md"))
	max := 0
	for _, f := range files {
		n, err := strconv.Atoi(strings.TrimSuffix(strings.TrimPrefix(filepath.Base(f), "T"), ".md"))
		if err == nil && n > max {
			max = n
		}
	}
	return fmt.Sprintf("T%04d", max+1)
}

func Find(tasks []*Task, id string) *Task {
	for _, t := range tasks {
		if t.ID == id {
			return t
		}
	}
	return nil
}
