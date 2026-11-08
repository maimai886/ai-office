package web

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/maimai886/ai-office/internal/board"
	"github.com/maimai886/ai-office/internal/company"
	"github.com/maimai886/ai-office/internal/config"
	"github.com/maimai886/ai-office/internal/roster"
	"github.com/maimai886/ai-office/internal/runner"
)

func setup(t *testing.T) *company.Company {
	dir := t.TempDir()
	cfg := config.Default("測試公司")
	shop, wed := t.TempDir(), t.TempDir()
	cfg.Projects = []config.Project{{Name: "shop", Path: shop, Priority: "high"}, {Name: "wedding", Path: wed}}
	company.Create(dir, cfg)
	for _, r := range []string{"engineer", "reviewer", "writer", "editor"} {
		roster.Hire(dir, r)
	}
	roster.Propose(dir, "translator", "---\nname: translator\ntitle: 翻譯\nmode: edit\nsummary: 翻譯\n---\n你是翻譯")
	b := filepath.Join(dir, "board")
	board.Save(b, &board.Task{ID: "T0001", Title: "忘記密碼", Project: "shop", Role: "engineer", Status: board.Review, Then: []string{"reviewer"}, Round: 1, Discussion: "- 10:40 engineer：完成：第一版"})
	board.Save(b, &board.Task{ID: "T0002", Title: "忘記密碼", Project: "shop", Role: "reviewer", Status: board.Doing, Parent: "T0001", Chain: "T0001", Round: 1})
	board.Save(b, &board.Task{ID: "T0003", Title: "邀請信", Project: "wedding", Role: "editor", Status: board.NeedsBoss, Then: []string{"boss"}, Round: 1, Report: "請使用者確認：初稿"})
	c, err := company.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// localReq 是本機網頁送的請求：網址是 127.0.0.1。
func localReq(method, path string, body io.Reader) *http.Request {
	req := httptest.NewRequest(method, path, body)
	req.Host = "127.0.0.1:8790"
	return req
}

func TestBuildState(t *testing.T) {
	c := setup(t)
	running := []runner.RunInfo{{TaskID: "T0002", Project: "shop", Role: "reviewer", Engine: "claude", Since: time.Now()}}
	st, err := BuildState(c, running, true, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if st.Company != "測試公司" || len(st.Projects) != 2 {
		t.Fatalf("%+v", st)
	}
	shop := st.Projects[0]
	if shop.State != "working" || shop.Current == nil || shop.Current.Role != "reviewer" || shop.Current.Engine != "claude" {
		t.Fatalf("shop 應該在執行中、審查員在做: %+v %+v", shop, shop.Current)
	}
	if strings.Join(shop.Current.Chain, ",") != "engineer,reviewer" || shop.Current.Step != 1 || shop.Bubble != "完成：第一版" {
		t.Fatalf("移交進度不對: %+v bubble=%q", shop.Current, shop.Bubble)
	}
	if len(shop.Team) != 2 || shop.Team[0].Status != "done" || shop.Team[1].Status != "working" {
		t.Fatalf("shop 專案區應該是工程師已完成、審查員執行中: %+v", shop.Team)
	}
	for _, s := range st.Staff {
		if s.Name == "engineer" && s.WaitIn != "shop" {
			t.Fatalf("工程師完成此階段後應該留在 shop 專案區: %+v", s)
		}
	}
	if st.Projects[1].State != "waiting" {
		t.Fatalf("wedding 應該待決策: %+v", st.Projects[1])
	}
	busy := ""
	for _, s := range st.Staff {
		if s.BusyIn != "" {
			busy += s.Name + "@" + s.BusyIn
		}
	}
	if busy != "reviewer@shop" {
		t.Fatalf("忙碌的成員不對: %s", busy)
	}
	if len(st.Proposed) != 1 || len(st.NeedsBoss) != 2 {
		t.Fatalf("待決策應該有任務一件、新角色一件: %+v", st.NeedsBoss)
	}
}

func TestHandler(t *testing.T) {
	c := setup(t)
	h := Handler(c, Deps{Running: func() []runner.RunInfo { return nil }})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, localReq("GET", "/", nil))
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "/three.min.js") {
		t.Fatalf("首頁: %d", rec.Code)
	}
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, localReq("GET", "/three.min.js", nil))
	if rec.Code != 200 || rec.Body.Len() < 100000 {
		t.Fatal("three.js 要包在執行檔裡")
	}
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, localReq("GET", "/api/state", nil))
	var st State
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &st) != nil || len(st.Projects) != 2 {
		t.Fatalf("/api/state: %d %s", rec.Code, rec.Body.String())
	}
}

func TestProjectsAPI(t *testing.T) {
	c := setup(t)
	h := Handler(c, Deps{Running: func() []runner.RunInfo { return nil }})
	root := t.TempDir()
	os.Mkdir(filepath.Join(root, "blog"), 0o755)

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, localReq("GET", "/api/candidates?root="+root, nil))
	if !strings.Contains(rec.Body.String(), "blog") {
		t.Fatal(rec.Body.String())
	}
	body := `{"action":"add","paths":["` + filepath.Join(root, "blog") + `"]}`
	req := localReq("POST", "/api/projects", strings.NewReader(body))
	req.Header.Set("Content-Type", "text/plain")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatal("不是 JSON 的請求要擋掉，避免別的網站偷送表單")
	}
	req = localReq("POST", "/api/projects", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "https://evil.example")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatal("別的網站來的要擋掉")
	}
	req = localReq("POST", "/api/projects", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "blog") {
		t.Fatal(rec.Body.String())
	}
	if _, ok := c.Cfg.Project("blog"); !ok {
		t.Fatal("加專案要寫進設定")
	}
}
