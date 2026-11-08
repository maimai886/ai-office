package web

import (
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/maimai886/ai-office/internal/board"
	"github.com/maimai886/ai-office/internal/journal"
)

var taskIDRe = regexp.MustCompile(`^[Tt]\d+$`)

type logEntry struct {
	Task    string   `json:"task"`
	Project string   `json:"project"`
	Role    string   `json:"role"`
	Engine  string   `json:"engine"`
	Session string   `json:"session"`
	Kind    string   `json:"kind"`
	Result  string   `json:"result"`
	Start   string   `json:"start"`
	End     string   `json:"end"`
	Changed []string `json:"changed"`
	File    string   `json:"file"` // 相對於 log/runs，交給 /api/log/file 用
}

// log：?task= 整條鏈，?role= 那位員工最近 7 天，再加 ?date= 只看那天，只有 ?date= 是那天全公司，都沒有是今天。
func (a *api) log(w http.ResponseWriter, r *http.Request) {
	if !allow(w, r, http.MethodGet) {
		return
	}
	q := r.URL.Query()
	runs := a.c.Runs()
	day := time.Now()
	dated := false
	if v := q.Get("date"); v != "" {
		d, err := time.ParseInLocation("2006-01-02", v, time.Local)
		if err != nil {
			jsonErr(w, http.StatusBadRequest, "date 要寫成 YYYY-MM-DD，例如 2026-11-07")
			return
		}
		day, dated = d, true
	}
	var es []journal.Entry
	var err error
	switch task, role := q.Get("task"), q.Get("role"); {
	case task != "":
		if !taskIDRe.MatchString(task) {
			jsonErr(w, http.StatusBadRequest, "任務編號要像 T0012")
			return
		}
		tasks, _ := board.LoadAll(a.c.Board())
		if es, err = journal.Chain(runs, tasks, strings.ToUpper(task)); err != nil {
			jsonErr(w, http.StatusNotFound, err.Error())
			return
		}
	case role != "":
		from := day.AddDate(0, 0, -6)
		if dated {
			from = day
		}
		es, err = journal.List(runs, from, day, func(e journal.Entry) bool { return e.Role == role })
	default:
		es, err = journal.List(runs, day, day, nil)
	}
	if err != nil {
		jsonErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	out := []logEntry{}
	for _, e := range es {
		file := e.Path
		if rel, err := filepath.Rel(runs, e.Path); err == nil {
			file = filepath.ToSlash(rel)
		}
		changed := e.Changed
		if changed == nil {
			changed = []string{}
		}
		out = append(out, logEntry{Task: e.Task, Project: e.Project, Role: e.Role, Engine: e.Engine, Session: e.Session,
			Kind: e.Kind, Result: e.Result, Start: e.Start, End: e.End, Changed: changed, File: file})
	}
	writeJSON(w, http.StatusOK, out)
}

// logFile 回傳一份日誌的完整內容。路徑只能是 log/runs 底下的相對路徑，捷徑解開後也要在裡面。
// 日誌可能有程式碼和對話，所以讀取也要擋其他網站。
func (a *api) logFile(w http.ResponseWriter, r *http.Request) {
	if !allow(w, r, http.MethodGet) {
		return
	}
	if !originOK(r) || !loopbackHost(r) {
		jsonErr(w, http.StatusForbidden, errCrossOrigin)
		return
	}
	name := r.URL.Query().Get("path")
	bad := name == "" || strings.HasPrefix(name, "/") || strings.HasPrefix(name, `\`) || strings.Contains(name, ":") || filepath.IsAbs(name)
	for _, part := range strings.FieldsFunc(name, func(r rune) bool { return r == '/' || r == '\\' }) {
		bad = bad || part == ".."
	}
	if bad {
		jsonErr(w, http.StatusBadRequest, "path 要是 log/runs 底下的相對路徑，不能有 ..")
		return
	}
	real, _, err := journal.ResolveFile(a.c.Runs(), filepath.Join(a.c.Runs(), filepath.FromSlash(name)))
	switch {
	case errors.Is(err, journal.ErrOutside):
		jsonErr(w, http.StatusBadRequest, "只能查看 log/runs 底下的日誌")
		return
	case errors.Is(err, journal.ErrNotFound):
		jsonErr(w, http.StatusNotFound, "找不到日誌 "+name)
		return
	case err != nil:
		jsonErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	data, err := os.ReadFile(real)
	if err != nil {
		jsonErr(w, http.StatusInternalServerError, "讀日誌失敗")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"path": name, "content": string(data)})
}
