package web

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/maimai886/ai-office/internal/board"
	"github.com/maimai886/ai-office/internal/chat"
	"github.com/maimai886/ai-office/internal/company"
	"github.com/maimai886/ai-office/internal/config"
	"github.com/maimai886/ai-office/internal/journal"
	"github.com/maimai886/ai-office/internal/schedule"
)

const fullToken = "123456:VERYSECRETTOKENabcd"

type fakeTelegram struct {
	mu      sync.Mutex
	token   string
	bound   bool
	tested  int
	unbound int
}

func (f *fakeTelegram) Setup(token string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if token == "bad" {
		return "", errors.New("Telegram token 無效")
	}
	f.token, f.bound = token, false
	return "office_bot", nil
}

func (f *fakeTelegram) Status() TelegramStatus {
	f.mu.Lock()
	defer f.mu.Unlock()
	st := TelegramStatus{Configured: f.token != "", Bound: f.bound, BotName: "office_bot",
		TokenMasked: "****" + f.token[max(0, len(f.token)-4):], Notify: "important", Daily: "09:00", State: "等待綁定", UserName: "阿明"}
	return st
}

func (f *fakeTelegram) Test() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.tested++
	return nil
}

func (f *fakeTelegram) Unbind() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.unbound++
	f.bound = false
	return nil
}

type fakeService struct {
	installed bool
}

func (f *fakeService) Install() error   { f.installed = true; return nil }
func (f *fakeService) Uninstall() error { f.installed = false; return nil }
func (f *fakeService) Status() (bool, bool, string) {
	if f.installed {
		return true, true, "執行中"
	}
	return false, false, "沒安裝"
}

type rig struct {
	c   *company.Company
	h   http.Handler
	tg  *fakeTelegram
	svc *fakeService
}

func newRig(t *testing.T) *rig {
	c := setup(t)
	tg, svc := &fakeTelegram{token: fullToken}, &fakeService{}
	return &rig{c: c, tg: tg, svc: svc, h: Handler(c, Deps{Telegram: tg, Service: svc})}
}

// do 送一個本機網頁會送的請求；POST 帶 JSON。
func (r *rig) do(t *testing.T, method, path, body string, hdr ...string) *httptest.ResponseRecorder {
	t.Helper()
	req := localReq(method, path, strings.NewReader(body))
	if method == "POST" && req.Header.Get("Content-Type") == "" {
		req.Header.Set("Content-Type", "application/json")
	}
	for i := 0; i+1 < len(hdr); i += 2 {
		if hdr[i] == "Host" {
			req.Host = hdr[i+1]
			continue
		}
		req.Header.Set(hdr[i], hdr[i+1])
	}
	rec := httptest.NewRecorder()
	r.h.ServeHTTP(rec, req)
	return rec
}

func decode(t *testing.T, rec *httptest.ResponseRecorder, v any) {
	t.Helper()
	if err := json.Unmarshal(rec.Body.Bytes(), v); err != nil {
		t.Fatalf("回應不是 JSON：%d %s", rec.Code, rec.Body.String())
	}
}

func wantErr(t *testing.T, rec *httptest.ResponseRecorder, code int) {
	t.Helper()
	var e map[string]string
	if rec.Code != code || json.Unmarshal(rec.Body.Bytes(), &e) != nil || e["error"] == "" {
		t.Fatalf("要 %d 加上 error 欄位，拿到 %d %s", code, rec.Code, rec.Body.String())
	}
}

func TestSettingsGET列出所有登記項目(t *testing.T) {
	r := newRig(t)
	rec := r.do(t, "GET", "/api/settings", "")
	var list []struct {
		Key     string   `json:"key"`
		Label   string   `json:"label"`
		Kind    string   `json:"kind"`
		Choices []string `json:"choices"`
		Value   string   `json:"value"`
	}
	decode(t, rec, &list)
	if rec.Code != 200 || len(list) != len(config.Settings) {
		t.Fatalf("%d %d", rec.Code, len(list))
	}
	for i, s := range config.Settings {
		v, _ := r.c.Cfg.Get(s.Key)
		if list[i].Key != s.Key || list[i].Label != s.Label || list[i].Kind != s.Kind() || list[i].Value != v || list[i].Choices == nil {
			t.Fatalf("第 %d 項不對：%+v", i, list[i])
		}
	}
	rec = r.do(t, "POST", "/api/settings", `{"max_parallel":"3"}`)
	if rec.Code != 200 {
		t.Fatal(rec.Body.String())
	}
	co, _ := company.Open(r.c.Dir)
	if co.Cfg.Limits.MaxParallel != 3 {
		t.Fatal("POST 要寫回 office.json")
	}
	if rec := r.do(t, "DELETE", "/api/settings", ""); rec.Code != http.StatusMethodNotAllowed {
		t.Fatal(rec.Code)
	}
}

func TestSchedules新增列出動作(t *testing.T) {
	r := newRig(t)
	rec := r.do(t, "POST", "/api/schedules", `{"simple":{"kind":"weekly","weekdays":[5,1],"time":"09:30"},"project":"shop","role":"engineer","title":"週報","body":" 寫週報 ","then":["reviewer"]}`)
	var got scheduleView
	decode(t, rec, &got)
	if rec.Code != 200 || got.ID != "S001" || got.Cron != "30 9 * * 1,5" || got.Describe == "" || got.Next == "" || got.Body != "寫週報" {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	rec = r.do(t, "POST", "/api/schedules", `{"cron":"0 9 * * *","role":"writer","title":"晨報"}`)
	if rec.Code != 200 {
		t.Fatal(rec.Body.String())
	}
	for _, bad := range []string{
		`{"cron":"99 9 * * *","role":"engineer","title":"x"}`,
		`{"cron":"0 9 * * *","role":"nobody","title":"x"}`,
		`{"cron":"0 9 * * *","role":"engineer","title":"x","then":["ghost"]}`,
		`{"cron":"0 9 * * *","role":"engineer","title":"x","project":"nope"}`,
		`{"cron":"0 9 * * *","role":"boss","title":"x"}`,
		`{"role":"engineer","title":"x"}`,
		`{"cron":"0 9 * * *","role":"engineer"}`,
		`{"simple":{"kind":"weekly","weekdays":[],"time":"09:00"},"role":"engineer","title":"x"}`,
		`不是 JSON`,
	} {
		wantErr(t, r.do(t, "POST", "/api/schedules", bad), 400)
	}

	rec = r.do(t, "GET", "/api/schedules", "")
	var list []scheduleView
	decode(t, rec, &list)
	if len(list) != 2 || list[0].Describe == "" || list[1].Next == "" {
		t.Fatalf("%s", rec.Body.String())
	}

	if rec := r.do(t, "POST", "/api/schedules/S001/pause", ""); rec.Code != 200 {
		t.Fatal(rec.Body.String())
	}
	sl, _ := schedule.Load(r.c.Schedules())
	if !sl[0].Paused {
		t.Fatal("要暫停")
	}
	if rec := r.do(t, "POST", "/api/schedules/s001/resume", ""); rec.Code != 200 {
		t.Fatal(rec.Body.String())
	}
	rec = r.do(t, "POST", "/api/schedules/S001/run", "")
	var run map[string]string
	decode(t, rec, &run)
	if rec.Code != 200 || run["task"] == "" {
		t.Fatal(rec.Body.String())
	}
	if task, err := board.Load(r.c.Board(), run["task"]); err != nil || task.Title != "週報" || task.CreatedBy != "schedule:S001" {
		t.Fatalf("%v %+v", err, task)
	}
	if rec := r.do(t, "POST", "/api/schedules/S002/remove", ""); rec.Code != 200 {
		t.Fatal(rec.Body.String())
	}
	sl, _ = schedule.Load(r.c.Schedules())
	if len(sl) != 1 || sl[0].Paused || sl[0].LastTask != run["task"] {
		t.Fatalf("%+v", sl)
	}
	wantErr(t, r.do(t, "POST", "/api/schedules/S009/pause", ""), 404)
	wantErr(t, r.do(t, "POST", "/api/schedules/S001/explode", ""), 400)
	wantErr(t, r.do(t, "GET", "/api/schedules/S001/pause", ""), 405)
	wantErr(t, r.do(t, "PUT", "/api/schedules", ""), 405)
}

func TestChat讀與發言(t *testing.T) {
	r := newRig(t)
	now := time.Now()
	for i := 0; i < 55; i++ {
		chat.Append(r.c.Chat(), chat.Message{From: "engineer", Text: "嗨"}, now)
	}
	rec := r.do(t, "GET", "/api/chat", "")
	var msgs []chat.Message
	decode(t, rec, &msgs)
	if rec.Code != 200 || len(msgs) != 50 {
		t.Fatalf("不帶 after 要回最近 50 則，拿到 %d", len(msgs))
	}
	last := msgs[len(msgs)-1].ID

	rec = r.do(t, "POST", "/api/chat", `{"text":"  @engineer 進度？ "}`)
	var m chat.Message
	decode(t, rec, &m)
	if rec.Code != 200 || m.From != "boss" || m.Kind != chat.KindChat || m.Text != "@engineer 進度？" {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	rec = r.do(t, "GET", "/api/chat?after="+last, "")
	decode(t, rec, &msgs)
	if len(msgs) != 1 || msgs[0].ID != m.ID {
		t.Fatalf("%s", rec.Body.String())
	}
	wantErr(t, r.do(t, "GET", "/api/chat?after=../x", ""), 400)
	wantErr(t, r.do(t, "POST", "/api/chat", `{"text":"   "}`), 400)
	wantErr(t, r.do(t, "POST", "/api/chat", `{"text":"`+strings.Repeat("字", 4001)+`"}`), 400)
	if rec := r.do(t, "POST", "/api/chat", `{"text":"`+strings.Repeat("字", 4000)+`"}`); rec.Code != 200 {
		t.Fatal("4000 字以內要接受")
	}
	wantErr(t, r.do(t, "DELETE", "/api/chat", ""), 405)
}

func writeRun(t *testing.T, c *company.Company, task, role string, at time.Time) string {
	t.Helper()
	p := journal.NewPath(c.Runs(), task, role, at)
	w, err := journal.Begin(p, journal.Entry{Task: task, Project: "shop", Role: role, Engine: "claude", Start: at.Format(journal.TimeLayout)}, "交代內容")
	if err != nil {
		t.Fatal(err)
	}
	w.Write([]byte("做完了\n"))
	w.Close()
	journal.Finish(p, at.Add(time.Minute), "done", nil)
	return p
}

func TestLog清單與完整內容(t *testing.T) {
	r := newRig(t)
	now := time.Now()
	writeRun(t, r.c, "T0001", "engineer", now)
	writeRun(t, r.c, "T0002", "reviewer", now.Add(time.Minute))

	var es []logEntry
	rec := r.do(t, "GET", "/api/log", "")
	decode(t, rec, &es)
	if rec.Code != 200 || len(es) != 2 {
		t.Fatalf("%s", rec.Body.String())
	}
	rec = r.do(t, "GET", "/api/log?role=reviewer", "")
	decode(t, rec, &es)
	if len(es) != 1 || es[0].Role != "reviewer" || es[0].File == "" || filepath.IsAbs(es[0].File) {
		t.Fatalf("%s", rec.Body.String())
	}
	rec = r.do(t, "GET", "/api/log?task=T0002", "")
	decode(t, rec, &es)
	if len(es) != 2 {
		t.Fatalf("任務整條鏈要有兩筆：%s", rec.Body.String())
	}
	rec = r.do(t, "GET", "/api/log?date="+now.AddDate(0, 0, -3).Format("2006-01-02"), "")
	decode(t, rec, &es)
	if rec.Code != 200 || len(es) != 0 {
		t.Fatalf("%s", rec.Body.String())
	}
	wantErr(t, r.do(t, "GET", "/api/log?date=昨天", ""), 400)

	rec = r.do(t, "GET", "/api/log/file?path="+es0File(t, r), "")
	var f map[string]string
	decode(t, rec, &f)
	if rec.Code != 200 || !strings.Contains(f["content"], "做完了") {
		t.Fatalf("%s", rec.Body.String())
	}
	wantErr(t, r.do(t, "GET", "/api/log/file?path=../../office.json", ""), 400)
	wantErr(t, r.do(t, "GET", "/api/log/file?path="+filepath.Join(r.c.Dir, "office.json"), ""), 400)
	wantErr(t, r.do(t, "GET", "/api/log/file?path="+es0File(t, r), "", "Origin", "https://evil.example"), 403)
	wantErr(t, r.do(t, "GET", "/api/log/file?path="+es0File(t, r), "", "Sec-Fetch-Site", "cross-site"), 403)

	// 日誌資料夾裡的捷徑指到外面也不行
	link := filepath.Join(r.c.Runs(), now.Format("2006-01-02"), "evil.md")
	if err := os.Symlink(filepath.Join(r.c.Dir, "office.json"), link); err == nil {
		wantErr(t, r.do(t, "GET", "/api/log/file?path="+now.Format("2006-01-02")+"/evil.md", ""), 400)
	}
}

func es0File(t *testing.T, r *rig) string {
	t.Helper()
	var es []logEntry
	decode(t, r.do(t, "GET", "/api/log?role=engineer", ""), &es)
	if len(es) == 0 {
		t.Fatal("沒有日誌")
	}
	return es[0].File
}

func TestTelegramAPI(t *testing.T) {
	r := newRig(t)
	rec := r.do(t, "POST", "/api/telegram/setup", `{"token":"`+fullToken+`"}`)
	var got map[string]any
	decode(t, rec, &got)
	if rec.Code != 200 || got["bot_name"] != "office_bot" || strings.Contains(rec.Body.String(), "VERYSECRET") {
		t.Fatalf("%s", rec.Body.String())
	}
	wantErr(t, r.do(t, "POST", "/api/telegram/setup", `{"token":"bad"}`), 400)
	wantErr(t, r.do(t, "POST", "/api/telegram/setup", `{"token":"  "}`), 400)

	rec = r.do(t, "GET", "/api/telegram/status", "")
	decode(t, rec, &got)
	if rec.Code != 200 || got["configured"] != true || got["token_masked"] != "****abcd" || got["state"] != "等待綁定" || got["user_name"] != "阿明" {
		t.Fatalf("%s", rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "VERYSECRET") || strings.Contains(rec.Body.String(), fullToken) {
		t.Fatal("status 不能有完整 token")
	}
	if rec := r.do(t, "POST", "/api/telegram/test", ""); rec.Code != 200 || r.tg.tested != 1 {
		t.Fatal(rec.Body.String())
	}
	if rec := r.do(t, "POST", "/api/telegram/unbind", ""); rec.Code != 200 || r.tg.unbound != 1 {
		t.Fatal(rec.Body.String())
	}
	wantErr(t, r.do(t, "GET", "/api/telegram/setup", ""), 405)
	wantErr(t, r.do(t, "POST", "/api/telegram/status", ""), 405)
	wantErr(t, r.do(t, "POST", "/api/telegram/nope", ""), 404)
}

func TestServiceAPI(t *testing.T) {
	r := newRig(t)
	rec := r.do(t, "GET", "/api/service", "")
	var st map[string]any
	decode(t, rec, &st)
	if rec.Code != 200 || st["installed"] != false || st["detail"] != "沒安裝" {
		t.Fatalf("%s", rec.Body.String())
	}
	rec = r.do(t, "POST", "/api/service/install", "")
	decode(t, rec, &st)
	if rec.Code != 200 || st["installed"] != true || st["running"] != true {
		t.Fatalf("%s", rec.Body.String())
	}
	if st["hint"] != "如果現在有 office run 在跑，關掉它，背景服務就會接手" {
		t.Errorf("安裝後應附提示: %s", rec.Body.String())
	}
	rec = r.do(t, "POST", "/api/service/uninstall", "")
	if rec.Code != 200 || r.svc.installed {
		t.Fatal(rec.Body.String())
	}
	var un map[string]any
	decode(t, rec, &un)
	if _, ok := un["hint"]; ok {
		t.Errorf("移除不需要提示: %s", rec.Body.String())
	}
	wantErr(t, r.do(t, "GET", "/api/service/install", ""), 405)
}

func Test跨來源POST一律403(t *testing.T) {
	r := newRig(t)
	for _, p := range []string{"/api/settings", "/api/schedules", "/api/schedules/S001/pause", "/api/chat",
		"/api/telegram/setup", "/api/telegram/test", "/api/telegram/unbind", "/api/service/install", "/api/service/uninstall"} {
		wantErr(t, r.do(t, "POST", p, `{}`, "Origin", "https://evil.example"), 403)
		wantErr(t, r.do(t, "POST", p, `{}`, "Content-Type", "text/plain"), 403)
	}
	if r.tg.tested != 0 || r.svc.installed {
		t.Fatal("被擋下的請求不能動作")
	}
}

func Test沒注入的功能回503(t *testing.T) {
	c := setup(t)
	h := Handler(c, Deps{})
	for _, p := range []string{"/api/telegram/status", "/api/service"} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, localReq("GET", p, nil))
		wantErr(t, rec, http.StatusServiceUnavailable)
	}
}

func Test網址不是本機一律403(t *testing.T) {
	r := newRig(t)
	for _, host := range []string{"evil.com", "evil.com:8790", "127.0.0.1.evil.com:8790"} {
		wantErr(t, r.do(t, "GET", "/api/chat", "", "Host", host), 403)
		wantErr(t, r.do(t, "GET", "/api/state", "", "Host", host), 403)
	}
	for _, host := range []string{"127.0.0.1:8790", "localhost:8790", "[::1]:8790", "localhost"} {
		if rec := r.do(t, "GET", "/api/chat", "", "Host", host); rec.Code != 200 {
			t.Fatalf("%s 要通過：%d", host, rec.Code)
		}
	}
}

// 本機別的埠（例如開發用的 5173）上的網頁也算別的網站，不能送 POST 進來。
func TestOrigin埠號要和伺服器相同(t *testing.T) {
	r := newRig(t)
	for _, o := range []string{"http://127.0.0.1:5173", "http://localhost:5173", "http://127.0.0.1", "http://[::1]:5173", "https://127.0.0.1:8790"} {
		wantErr(t, r.do(t, "POST", "/api/chat", `{"text":"hi"}`, "Origin", o), 403)
	}
	for _, o := range []string{"http://127.0.0.1:8790", "http://localhost:8790", "http://[::1]:8790"} {
		if rec := r.do(t, "POST", "/api/chat", `{"text":"hi"}`, "Origin", o); rec.Code == 403 {
			t.Errorf("%s 要通過: %s", o, rec.Body.String())
		}
	}
}
