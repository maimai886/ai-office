package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/maimai886/ai-office/internal/board"
	"github.com/maimai886/ai-office/internal/chat"
	"github.com/maimai886/ai-office/internal/company"
	"github.com/maimai886/ai-office/internal/roster"
)

func run(t *testing.T, stdin string, args ...string) (string, string, int) {
	t.Helper()
	var out, errb bytes.Buffer
	code := Run(args, strings.NewReader(stdin), &out, &errb)
	return out.String(), errb.String(), code
}

// hire 測試用：直接把角色寫進成員名單，略過職務研究。
func hire(t *testing.T, dir string, names ...string) {
	t.Helper()
	for _, n := range names {
		if err := roster.Hire(dir, n); err != nil {
			t.Fatal(err)
		}
	}
}

func newCompany(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "co")
	if _, e, code := run(t, "", "init", "--dir", dir, "--name", "測試公司", "--engine", "claude", "--yes"); code != 0 {
		t.Fatalf("init 失敗: %s", e)
	}
	t.Setenv("OFFICE_HOME", dir)
	return dir
}

func TestInit(t *testing.T) {
	dir := newCompany(t)
	for _, f := range []string{"office.json", "AGENTS.md", "CLAUDE.md", "GEMINI.md", "rules.md", "roles/ceo.md", "workflows/writing.md", "board", "log"} {
		if _, err := os.Stat(filepath.Join(dir, f)); err != nil {
			t.Errorf("缺少 %s", f)
		}
	}
	agents, _ := os.ReadFile(filepath.Join(dir, "AGENTS.md"))
	if !strings.Contains(string(agents), "你是本公司的 CEO") || !strings.Contains(string(agents), "測試公司") {
		t.Fatal("AGENTS.md 要有公司名稱和 CEO 說明")
	}
	claude, _ := os.ReadFile(filepath.Join(dir, "CLAUDE.md"))
	if strings.TrimSpace(string(claude)) != "@AGENTS.md" {
		t.Fatalf("CLAUDE.md = %q", claude)
	}
	roles, _ := filepath.Glob(filepath.Join(dir, "roles", "*.md"))
	if len(roles) != 2 {
		t.Fatalf("一開始只有系統內建成員 CEO 與職務研究員，得到 %v", roles)
	}
	if _, e, code := run(t, "", "init", "--dir", dir, "--yes"); code == 0 || !strings.Contains(e, "已存在工作區") {
		t.Fatal("同一個資料夾不能建兩次")
	}
}

func TestInitInteractive(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "co2")
	answers := dir + "\n我的公司\nclaude\nn\n3\n\n"
	out, e, code := run(t, answers, "init")
	if code != 0 {
		t.Fatalf("%s %s", out, e)
	}
	co, err := company.Open(dir)
	if err != nil || co.Cfg.Hiring != "auto" || co.Cfg.Limits.MaxParallel != 3 || co.Cfg.CompanyName != "我的公司" {
		t.Fatalf("互動設定沒寫進去: %+v %v", co, err)
	}
}

func TestProjects(t *testing.T) {
	newCompany(t)
	root := t.TempDir()
	for _, n := range []string{"shop", "blog", ".hidden"} {
		os.Mkdir(filepath.Join(root, n), 0o755)
	}
	if o, e, code := run(t, "", "project", "add", filepath.Join(root, "shop"), "--priority", "high"); code != 0 || !strings.Contains(o, "shop") {
		t.Fatalf("%s %s", o, e)
	}
	if _, e, code := run(t, "", "project", "add", filepath.Join(root, "shop")); code == 0 || !strings.Contains(e, "已存在") {
		t.Fatal("重複登記應該報錯")
	}
	if o, _, _ := run(t, "", "project", "scan", root, "--yes"); !strings.Contains(o, "blog") || strings.Contains(o, "hidden") {
		t.Fatalf("scan 結果不對: %s", o)
	}
	o, _, _ := run(t, "", "project", "list")
	if !strings.Contains(o, "shop") || !strings.Contains(o, "blog") || !strings.Contains(o, "high") {
		t.Fatalf("%s", o)
	}
	run(t, "", "project", "remove", "blog")
	if o, _, _ := run(t, "", "project", "list"); strings.Contains(o, "blog") {
		t.Fatal("移除後不該再出現")
	}
	if _, err := os.Stat(filepath.Join(root, "blog")); err != nil {
		t.Fatal("移除專案不能刪資料夾")
	}
}

func TestRoles(t *testing.T) {
	dir := newCompany(t)
	o, e, code := run(t, "", "role", "add", "translator", "--desc", "把產品文件翻成英文")
	if code != 0 || !strings.Contains(o, "職務研究任務 T0001") {
		t.Fatalf("新增成員要先建立職務研究任務: %s %s", o, e)
	}
	task, _ := board.Load(filepath.Join(dir, "board"), "T0001")
	if task.Role != "recruiter" || task.Target != "translator" || !strings.Contains(task.Brief, "把產品文件翻成英文") {
		t.Fatalf("%+v", task)
	}
	if _, e, code := run(t, "", "role", "add", "translator"); code == 0 || !strings.Contains(e, "已在進行") {
		t.Fatal("同一個角色的研究不能重複建立")
	}
	if _, e, code := run(t, "", "role", "propose", "x"); code == 0 || !strings.Contains(e, "職務研究") {
		t.Fatal("不能略過職務研究直接提案")
	}
	o, _, _ = run(t, "", "role", "add", "writer")
	t2, _ := board.Load(filepath.Join(dir, "board"), "T0002")
	if !strings.Contains(t2.Brief, "參考版本") {
		t.Fatal("角色範本庫有的角色，要把範本附給職務研究員參考")
	}
	roster.Propose(dir, "translator", "---\nname: translator\ntitle: 翻譯\nmode: edit\nsummary: 翻譯文件\n---\n\n你是翻譯。\n")
	board.Save(filepath.Join(dir, "board"), &board.Task{ID: "T0001", Title: "職務研究：translator", Role: "recruiter", Target: "translator", Status: board.NeedsBoss, Round: 1})
	if o, _, _ := run(t, "", "role", "list"); !strings.Contains(o, "待核准") {
		t.Fatal(o)
	}
	run(t, "", "role", "approve", "translator")
	if t1, _ := board.Load(filepath.Join(dir, "board"), "T0001"); t1.Status != board.Done {
		t.Fatalf("核准後職務研究任務要完成: %s", t1.Status)
	}
	hire(t, dir, "editor")
	run(t, "", "role", "remove", "editor")
	if o, _, _ := run(t, "", "role", "list"); !strings.Contains(o, "translator") || strings.Contains(o, "editor ") {
		t.Fatal(o)
	}
	if _, e, code := run(t, "", "role", "remove", "recruiter"); code == 0 || !strings.Contains(e, "系統內建") {
		t.Fatal("系統內建成員不能移除")
	}
}

func TestTaskAdd(t *testing.T) {
	dir := newCompany(t)
	proj := t.TempDir()
	run(t, "", "project", "add", proj, "--name", "wedding")
	_, e, code := run(t, "", "task", "add", "--project", "wedding", "--role", "writer", "--title", "邀請信")
	if code == 0 || !strings.Contains(e, "office role add writer") {
		t.Fatalf("尚未新增的角色要提示新增方式: %s", e)
	}
	hire(t, dir, "writer", "editor")
	o, e, code := run(t, "寫一封輕鬆的邀請信", "task", "add", "--project", "wedding", "--workflow", "writing", "--title", "邀請信", "--body-file", "-")
	if code != 0 || !strings.Contains(o, "T0001") || !strings.Contains(o, "writer → editor → boss") {
		t.Fatalf("%s %s", o, e)
	}
	task, _ := board.Load(filepath.Join(dir, "board"), "T0001")
	if task.Role != "writer" || strings.Join(task.Then, ",") != "editor,boss" || task.Brief != "寫一封輕鬆的邀請信" || task.CreatedBy != "ceo" {
		t.Fatalf("%+v", task)
	}
	if _, e, code := run(t, "", "task", "add", "--project", "nope", "--role", "writer", "--title", "x"); code == 0 || !strings.Contains(e, "wedding") {
		t.Fatalf("沒登記的專案要列出已登記的: %s", e)
	}
}

func TestReplyApproveRetryCancel(t *testing.T) {
	dir := newCompany(t)
	b := filepath.Join(dir, "board")
	hire(t, dir, "writer", "editor")
	board.Save(b, &board.Task{ID: "T0001", Title: "信", Role: "writer", Status: board.Review, Round: 1, Brief: "寫信"})
	board.Save(b, &board.Task{ID: "T0002", Title: "信", Role: "editor", Status: board.NeedsBoss, Then: []string{"boss"}, Parent: "T0001", Chain: "T0001", Round: 1})
	board.Save(b, &board.Task{ID: "T0003", Title: "問題", Role: "writer", Status: board.NeedsBoss, Round: 1, Report: "要用哪個日期？"})

	if _, e, code := run(t, "", "task", "approve", "T0003"); code == 0 || !strings.Contains(e, "reply") {
		t.Fatalf("回答問題要用 reply: %s", e)
	}
	run(t, "", "task", "reply", "T0003", "用 12 月 1 日")
	t3, _ := board.Load(b, "T0003")
	if t3.Status != board.Todo || !strings.Contains(t3.Brief, "用 12 月 1 日") {
		t.Fatalf("%+v", t3)
	}
	o, e, code := run(t, "", "task", "approve", "T0002")
	if code != 0 || !strings.Contains(o, "流程完成") {
		t.Fatalf("%s %s", o, e)
	}
	t1, _ := board.Load(b, "T0001")
	if t1.Status != board.Done || !strings.Contains(t1.Discussion, "使用者已確認") {
		t.Fatalf("%+v", t1)
	}

	board.Save(b, &board.Task{ID: "T0004", Title: "信2", Role: "writer", Status: board.Review, Round: 1, Brief: "寫信2"})
	board.Save(b, &board.Task{ID: "T0005", Title: "信2", Role: "editor", Status: board.NeedsBoss, Then: []string{"boss"}, Parent: "T0004", Chain: "T0004", Round: 1})
	run(t, "", "task", "reply", "T0005", "語氣再輕鬆一點")
	t6, err := board.Load(b, "T0006")
	if err != nil || t6.Role != "writer" || strings.Join(t6.Then, ",") != "editor,boss" || !strings.Contains(t6.Brief, "語氣再輕鬆一點") {
		t.Fatalf("使用者要求修改應該退回寫手: %+v %v", t6, err)
	}

	board.Save(b, &board.Task{ID: "T0007", Title: "x", Role: "writer", Status: board.Blocked, Round: 1})
	run(t, "", "task", "retry", "T0007")
	if t7, _ := board.Load(b, "T0007"); t7.Status != board.Todo {
		t.Fatal(t7.Status)
	}
	run(t, "", "task", "cancel", "T0007")
	if t7, _ := board.Load(b, "T0007"); t7.Status != board.Failed {
		t.Fatal(t7.Status)
	}
}

func TestStatusAndDoctor(t *testing.T) {
	dir := newCompany(t)
	run(t, "", "project", "add", t.TempDir(), "--name", "shop")
	board.Save(filepath.Join(dir, "board"), &board.Task{ID: "T0001", Title: "信", Project: "shop", Role: "editor", Status: board.NeedsBoss, Then: []string{"boss"}, Round: 1, Report: "請確認"})
	o, _, _ := run(t, "", "status")
	if !strings.Contains(o, "shop") || !strings.Contains(o, "待決策") || !strings.Contains(o, "office task approve T0001") {
		t.Fatal(o)
	}
	o, _, code := run(t, "", "doctor", "--fix")
	if code != 0 || !strings.Contains(o, "成員名單裡有 CEO") || !strings.Contains(o, "重新產生 AGENTS.md") {
		t.Fatal(o)
	}
}

func TestUnknownCommand(t *testing.T) {
	if _, e, code := run(t, "", "fly"); code == 0 || !strings.Contains(e, "office help") {
		t.Fatal(e)
	}
	if o, _, _ := run(t, ""); !strings.Contains(o, "office init") {
		t.Fatal(o)
	}
}

func TestChatCommand(t *testing.T) {
	dir := newCompany(t)
	hire(t, dir, "engineer")
	if _, e, code := run(t, "", "chat", "@engineer", "你好"); code != 0 {
		t.Fatalf("發言失敗: %s", e)
	}
	co, _ := company.Open(dir)
	msgs, _ := chat.Recent(co.Chat(), 10)
	if len(msgs) != 1 || msgs[0].From != "boss" || msgs[0].Kind != chat.KindChat || msgs[0].Text != "@engineer 你好" {
		t.Fatalf("聊天室應該有老闆的一則: %+v", msgs)
	}
	chat.Append(co.Chat(), chat.Message{From: "system", Text: "今天聊天次數已達上限", Kind: chat.KindSystem}, time.Now())
	chat.Append(co.Chat(), chat.Message{From: "engineer", Text: "收到", Kind: chat.KindChat, ReplyTo: msgs[0].ID}, time.Now())
	o, _, _ := run(t, "", "chat", "--tail", "1")
	if !strings.Contains(o, "收到") || strings.Contains(o, "你好") {
		t.Fatalf("--tail 1 只該有最後一則: %s", o)
	}
	o, _, _ = run(t, "", "chat", "--tail", "5")
	if !strings.Contains(o, "老闆：@engineer 你好") || !strings.Contains(o, "· ") || !strings.Contains(o, "今天聊天次數已達上限") {
		t.Fatalf("要用職稱、系統訊息加 ·: %s", o)
	}
	o, _, _ = run(t, "", "chat", "--thread", msgs[0].ID)
	if !strings.Contains(o, "你好") {
		t.Fatalf("--thread 要列出整串: %s", o)
	}
	if _, _, code := run(t, "", "chat", "--tail", "abc"); code == 0 {
		t.Fatal("--tail 不是數字要報錯")
	}
}

func TestStatusWaiting(t *testing.T) {
	dir := newCompany(t)
	run(t, "", "project", "add", t.TempDir(), "--name", "shop")
	hire(t, dir, "engineer", "designer")
	co, _ := company.Open(dir)
	board.Save(co.Board(), &board.Task{ID: "T0001", Title: "登入頁", Project: "shop", Role: "engineer", Status: board.Waiting, AskTo: "designer", After: []string{"T0002"}})
	board.Save(co.Board(), &board.Task{ID: "T0002", Title: "回答", Project: "shop", Role: "designer", Status: board.Todo, Kind: board.KindQuestion})
	o, _, _ := run(t, "", "status")
	if !strings.Contains(o, "等") || !strings.Contains(o, "回答") || strings.Contains(o, "engineer 等") {
		t.Fatalf("status 要顯示職稱等職稱回答: %s", o)
	}
	titles := roleTitles(co)
	if want := titles["engineer"] + " 等 " + titles["designer"] + " 回答"; !strings.Contains(o, want) {
		t.Fatalf("要含 %q: %s", want, o)
	}
}
