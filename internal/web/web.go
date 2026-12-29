// Package web 是辦公室網頁：3D 畫面加上 /api/state。
// 只聽本機。網頁可以加、移除專案；指派和回覆待決策還是透過 CEO 或 office 指令。
package web

import (
	"encoding/json"
	"io/fs"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/maimai886/ai-office/assets"
	"github.com/maimai886/ai-office/internal/board"
	"github.com/maimai886/ai-office/internal/company"
	"github.com/maimai886/ai-office/internal/config"
	"github.com/maimai886/ai-office/internal/events"
	"github.com/maimai886/ai-office/internal/roster"
	"github.com/maimai886/ai-office/internal/runner"
)

type Current struct {
	ID     string   `json:"id"`
	Role   string   `json:"role"`
	Title  string   `json:"title"`
	Engine string   `json:"engine"`
	Since  string   `json:"since"`
	Chain  []string `json:"chain"` // 整個流程流程順序，例如 engineer, reviewer, boss
	Step   int      `json:"step"`  // 現在在第幾棒
}

// Member 是專案區裡的一位成員：working 正在執行、waiting 等候下一階段、done 已完成此階段。
type Member struct {
	Role   string `json:"role"`
	Title  string `json:"title"`
	Status string `json:"status"`
}

type Project struct {
	Name     string         `json:"name"`
	Priority string         `json:"priority"`
	Path     string         `json:"path"`
	State    string         `json:"state"` // working、waiting、blocked、queued、idle
	Current  *Current       `json:"current,omitempty"`
	Bubble   string         `json:"bubble,omitempty"`
	Counts   map[string]int `json:"counts"`
	Team     []Member       `json:"team"`
}

type Staff struct {
	Name    string `json:"name"`
	Title   string `json:"title"`
	Engine  string `json:"engine"`
	Checks  bool   `json:"checks"`
	Summary string `json:"summary"`
	BusyIn  string `json:"busy_in,omitempty"`
	WaitIn  string `json:"wait_in,omitempty"`
	TaskID  string `json:"task_id,omitempty"`
	Bubble  string `json:"bubble,omitempty"`
}

type Waiting struct {
	ID      string `json:"id"`
	Project string `json:"project"`
	Title   string `json:"title"`
	Summary string `json:"summary"`
	Confirm bool   `json:"confirm"` // true 代表是流程順序裡的使用者確認
}

type State struct {
	Now       string            `json:"now"`
	Company   string            `json:"company"`
	Projects  []Project         `json:"projects"`
	Staff     []Staff           `json:"staff"`
	Proposed  []Staff           `json:"proposed"`
	NeedsBoss []Waiting         `json:"needs_boss"`
	Events    []events.Event    `json:"events"`
	Runner    bool              `json:"runner"`
	Settings  map[string]string `json:"settings"`
}

func firstLine(s string) string {
	for _, l := range strings.Split(s, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			if r := []rune(l); len(r) > 36 {
				return string(r[:36]) + "…"
			}
			return l
		}
	}
	return ""
}

// lastSummary 從整個流程第一個任務的討論區取最後一句，給泡泡用。
func lastSummary(head *board.Task) string {
	lines := strings.Split(strings.TrimSpace(head.Discussion), "\n")
	if len(lines) == 0 || lines[len(lines)-1] == "" {
		return ""
	}
	l := lines[len(lines)-1]
	if i := strings.Index(l, "："); i >= 0 {
		l = l[i+len("："):]
	}
	if r := []rune(l); len(r) > 24 {
		l = string(r[:24]) + "…"
	}
	return l
}

// team 依流程順序列出專案區的成員，加上並行模式下同時執行的成員。
func team(pr Project, running []runner.RunInfo, hired []*roster.Role) []Member {
	title := map[string]string{}
	for _, r := range hired {
		title[r.Name] = r.Title
	}
	busy := map[string]bool{}
	for _, ri := range running {
		if ri.Project == pr.Name {
			busy[ri.Role] = true
		}
	}
	out := []Member{}
	seen := map[string]bool{}
	if pr.Current != nil {
		for i, role := range pr.Current.Chain {
			if role == "boss" || seen[role] {
				continue
			}
			seen[role] = true
			st := "waiting"
			if busy[role] {
				st = "working"
			} else if i < pr.Current.Step {
				st = "done"
			}
			out = append(out, Member{Role: role, Title: title[role], Status: st})
		}
	}
	for role := range busy {
		if !seen[role] {
			out = append(out, Member{Role: role, Title: title[role], Status: "working"})
		}
	}
	return out
}

// titled 把泡泡裡的角色代號換成中文名稱，例如「交給 reviewer」變成「交給 審查員」。
func titled(s string, hired []*roster.Role) string {
	for _, r := range hired {
		s = strings.ReplaceAll(s, " "+r.Name, " "+r.Title)
		s = strings.ReplaceAll(s, "退回 "+r.Name, "退回 "+r.Title)
	}
	return s
}

// chainOf 推出整個流程的流程順序和現在第幾棒。
func chainOf(t *board.Task, tasks []*board.Task) ([]string, int) {
	var done []string
	for cur := t; cur != nil && cur.Parent != ""; {
		p := board.Find(tasks, cur.Parent)
		if p == nil || p.ChainID() != t.ChainID() {
			break
		}
		done = append([]string{p.Role}, done...)
		cur = p
	}
	// 退回修正會讓同一個角色出現多次，畫面只要顯示不重複的順序
	seen := map[string]bool{}
	var chain []string
	for _, r := range append(append(done, t.Role), t.Then...) {
		if !seen[r] {
			seen[r] = true
			chain = append(chain, r)
		}
	}
	step := 0
	for i, r := range chain {
		if r == t.Role {
			step = i
		}
	}
	return chain, step
}

func BuildState(c *company.Company, running []runner.RunInfo, runnerUp bool, now time.Time) (*State, error) {
	if err := c.Reload(); err != nil {
		return nil, err
	}
	tasks, _ := board.LoadAll(c.Board())
	hired, _ := roster.Hired(c.Dir)
	st := &State{Now: now.Format("2006-01-02 15:04:05"), Company: c.Cfg.CompanyName, Runner: runnerUp,
		Projects: []Project{}, Staff: []Staff{}, Proposed: []Staff{}, NeedsBoss: []Waiting{}}
	busy := map[string]runner.RunInfo{}
	for _, ri := range running {
		busy[ri.Role+"|"+ri.Project] = ri
	}
	for _, p := range c.Cfg.Projects {
		pr := Project{Name: p.Name, Priority: p.Priority, Path: p.Path, State: "idle", Counts: map[string]int{}}
		var focus *board.Task
		for _, t := range tasks {
			if t.Project != p.Name {
				continue
			}
			pr.Counts[t.Status]++
			switch {
			case t.Status == board.Doing:
				focus = t
				pr.State = "working"
			case t.Status == board.NeedsBoss && pr.State != "working":
				focus, pr.State = t, "waiting"
			case t.Status == board.Blocked && (pr.State == "idle" || pr.State == "queued"):
				focus, pr.State = t, "blocked"
			case t.Status == board.Todo && pr.State == "idle":
				focus, pr.State = t, "queued"
			}
		}
		if focus != nil {
			chain, step := chainOf(focus, tasks)
			cur := &Current{ID: focus.ID, Role: focus.Role, Title: focus.Title, Chain: chain, Step: step}
			for _, ri := range running {
				if ri.TaskID == focus.ID {
					cur.Engine, cur.Since = ri.Engine, ri.Since.Format("15:04")
				}
			}
			pr.Current = cur
			if head := board.Find(tasks, focus.ChainID()); head != nil {
				pr.Bubble = lastSummary(head)
			}
			if pr.State == "waiting" || pr.State == "blocked" {
				pr.Bubble = firstLine(focus.Report)
			}
		}
		pr.Bubble = titled(pr.Bubble, hired)
		pr.Team = team(pr, running, hired)
		st.Projects = append(st.Projects, pr)
	}
	for _, r := range hired {
		s := Staff{Name: r.Name, Title: r.Title, Engine: c.Cfg.EngineFor(r.Engine, ""), Checks: r.Checks, Summary: r.Summary}
		for _, ri := range running {
			if ri.Role == r.Name {
				s.BusyIn, s.TaskID, s.Engine = ri.Project, ri.TaskID, ri.Engine
			}
		}
		st.Staff = append(st.Staff, s)
	}
	// 沒在執行、但在某個專案流程裡等候的成員，站到那個專案區
	for i := range st.Staff {
		if st.Staff[i].BusyIn != "" {
			continue
		}
		for _, pr := range st.Projects {
			for _, m := range pr.Team {
				if m.Role == st.Staff[i].Name && st.Staff[i].WaitIn == "" {
					st.Staff[i].WaitIn = pr.Name
				}
			}
		}
	}
	if prop, _ := roster.Proposed(c.Dir); prop != nil {
		for _, r := range prop {
			st.Proposed = append(st.Proposed, Staff{Name: r.Name, Title: r.Title, Summary: r.Summary})
			st.NeedsBoss = append(st.NeedsBoss, Waiting{ID: "role:" + r.Name, Title: "新角色提案：" + r.Title, Summary: r.Summary})
		}
	}
	for _, t := range tasks {
		if t.Status == board.NeedsBoss {
			st.NeedsBoss = append(st.NeedsBoss, Waiting{ID: t.ID, Project: t.Project, Title: t.Title,
				Summary: firstLine(t.Report), Confirm: len(t.Then) > 0 && t.Then[0] == "boss"})
		}
	}
	sort.SliceStable(st.NeedsBoss, func(i, j int) bool { return st.NeedsBoss[i].ID < st.NeedsBoss[j].ID })
	st.Settings = map[string]string{}
	for _, s := range config.Settings {
		st.Settings[s.Key], _ = c.Cfg.Get(s.Key)
	}
	st.Events = events.Recent(c.Log(), 40)
	if st.Events == nil {
		st.Events = []events.Event{}
	}
	return st, nil
}

// TelegramStatus 是網頁看到的 Telegram 狀態，只有遮住的 token。
type TelegramStatus struct {
	Configured  bool   `json:"configured"`
	Bound       bool   `json:"bound"`
	State       string `json:"state"` // 未設定、等待綁定、已綁定
	BotName     string `json:"bot_name"`
	TokenMasked string `json:"token_masked"`
	UserName    string `json:"user_name"` // 綁定的帳號名稱，沒綁定是空字串
	Notify      string `json:"notify"`
	Daily       string `json:"daily"`
}

// TelegramAPI 由 cli 實作：設定時會先停掉正在跑的機器人，綁定完再啟動。
type TelegramAPI interface {
	Setup(token string) (botName string, err error)
	Status() TelegramStatus
	Test() error
	Unbind() error
}

// ServiceAPI 由 cli 實作，結果和 office service 指令相同。
type ServiceAPI interface {
	Install() error
	Uninstall() error
	Status() (installed, running bool, detail string)
}

// Deps 是網頁需要、但由外面提供的功能。沒提供的 Telegram 或背景服務 API 回 503。
type Deps struct {
	Running  func() []runner.RunInfo
	Telegram TelegramAPI
	Service  ServiceAPI
}

// Handler 提供網頁、/api/state、專案登記，以及設定、定時任務、聊天、日誌、Telegram、背景服務的 API。
func Handler(c *company.Company, d Deps) http.Handler {
	running := d.Running
	if running == nil {
		running = func() []runner.RunInfo { return nil }
	}
	mux := http.NewServeMux()
	static, _ := fs.Sub(assets.FS, "web")
	files := http.FileServer(http.FS(static))
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" && r.URL.Query().Get("lang") == "ja" {
			page, err := localized(static, "ja")
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Write(page)
			return
		}
		files.ServeHTTP(w, r)
	})
	fail := func(w http.ResponseWriter, err error) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
	}
	mux.HandleFunc("/api/state", func(w http.ResponseWriter, r *http.Request) {
		st, err := BuildState(c, running(), true, time.Now())
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, st)
	})
	mux.HandleFunc("/api/candidates", func(w http.ResponseWriter, r *http.Request) {
		root := r.URL.Query().Get("root")
		if root == "" {
			root = c.Cfg.ProjectsRoot
		}
		if root == "" {
			writeJSON(w, http.StatusOK, map[string]any{"root": "", "candidates": []any{}})
			return
		}
		list, err := c.Candidates(root)
		if err != nil {
			fail(w, err)
			return
		}
		if list == nil {
			list = []company.Candidate{}
		}
		writeJSON(w, http.StatusOK, map[string]any{"root": root, "candidates": list})
	})
	mux.HandleFunc("/api/settings", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			getSettings(w, c)
			return
		}
		if !allow(w, r, http.MethodPost) {
			return
		}
		if !sameOrigin(r) {
			jsonErr(w, http.StatusForbidden, errCrossOrigin)
			return
		}
		var req map[string]string
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			fail(w, err)
			return
		}
		c.Reload()
		for k, v := range req {
			if err := c.Cfg.Set(k, v); err != nil {
				fail(w, err)
				return
			}
		}
		if err := c.SaveConfig(); err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, req)
	})
	mux.HandleFunc("/api/projects", func(w http.ResponseWriter, r *http.Request) {
		if !sameOrigin(r) {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		var req struct {
			Action   string   `json:"action"`
			Paths    []string `json:"paths"`
			Name     string   `json:"name"`
			Root     string   `json:"root"`
			Priority string   `json:"priority"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			fail(w, err)
			return
		}
		c.Reload()
		switch req.Action {
		case "add":
			var added []string
			var errs []string
			for _, p := range req.Paths {
				pr, err := c.AddProject(p, "", req.Priority, "")
				if err != nil {
					errs = append(errs, err.Error())
					continue
				}
				added = append(added, pr.Name)
			}
			writeJSON(w, http.StatusOK, map[string]any{"added": added, "errors": errs})
		case "remove":
			if err := c.RemoveProject(req.Name); err != nil {
				fail(w, err)
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"removed": req.Name})
		case "root":
			c.Cfg.ProjectsRoot = req.Root
			if err := c.SaveConfig(); err != nil {
				fail(w, err)
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"root": req.Root})
		default:
			fail(w, errUnknown)
		}
	})
	a := &api{c: c, d: d}
	mux.HandleFunc("/api/schedules", a.schedules)
	mux.HandleFunc("/api/schedules/{id}/{action}", a.scheduleAction)
	mux.HandleFunc("/api/chat", a.chat)
	mux.HandleFunc("/api/log", a.log)
	mux.HandleFunc("/api/log/file", a.logFile)
	mux.HandleFunc("/api/telegram/{action}", a.telegram)
	mux.HandleFunc("/api/service", a.service)
	mux.HandleFunc("/api/service/{action}", a.service)
	return hostGuard(mux)
}

type webErr string

func (e webErr) Error() string { return string(e) }

const errUnknown = webErr("不認得的動作")
