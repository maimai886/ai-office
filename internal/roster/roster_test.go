package roster

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestLibrary(t *testing.T) {
	roles, err := Library()
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]bool{"ceo": true, "recruiter": true, "engineer": true, "reviewer": true, "tester": true, "researcher": true, "verifier": true, "writer": true, "editor": true, "designer": true}
	if len(roles) != len(want) {
		t.Fatalf("角色範本庫應該有 %d 個，得到 %d", len(want), len(roles))
	}
	for _, r := range roles {
		if !want[r.Name] || r.Title == "" || r.Summary == "" || r.Body == "" {
			t.Errorf("角色不完整: %+v", r)
		}
		if r.Mode != "edit" && r.Mode != "readonly" {
			t.Errorf("%s mode 不對: %q", r.Name, r.Mode)
		}
	}
	rv, _ := FromLibrary("reviewer")
	if !rv.Checks || rv.Mode != "readonly" {
		t.Fatalf("審查員應該是檢查型、只讀: %+v", rv)
	}
}

func TestHireFireProposeApprove(t *testing.T) {
	dir := t.TempDir()
	if err := Hire(dir, "ceo"); err != nil {
		t.Fatal(err)
	}
	if err := Hire(dir, "ceo"); err == nil {
		t.Fatal("重複新增應該報錯")
	}
	if err := Hire(dir, "nobody"); err == nil {
		t.Fatal("角色範本庫沒有的應該報錯")
	}
	Hire(dir, "writer")
	hired, _ := Hired(dir)
	if names(hired) != "ceo,writer" {
		t.Fatalf("成員名單不對: %s", names(hired))
	}
	text := "---\nname: translator\ntitle: 翻譯\nmode: edit\nchecks: false\nsummary: 翻譯文件\n---\n\n你是翻譯。\n"
	if err := Propose(dir, "translator", text); err != nil {
		t.Fatal(err)
	}
	if p, _ := Proposed(dir); names(p) != "translator" {
		t.Fatalf("提案清單不對: %s", names(p))
	}
	if _, err := Get(dir, "translator"); err == nil {
		t.Fatal("還沒核准不能指派")
	}
	if err := Approve(dir, "translator"); err != nil {
		t.Fatal(err)
	}
	if r, err := Get(dir, "translator"); err != nil || r.Title != "翻譯" {
		t.Fatalf("核准後應該在成員名單: %v %v", r, err)
	}
	if err := Fire(dir, "writer"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "roles", "retired", "writer.md")); err != nil {
		t.Fatal("移除應該移到 retired，不刪除")
	}
	if err := Fire(dir, "ceo"); err == nil {
		t.Fatal("不能移除 CEO")
	}
}

func TestProposeRejectsBadRole(t *testing.T) {
	dir := t.TempDir()
	if err := Propose(dir, "../evil", "---\nname: x\n---\n"); err == nil {
		t.Fatal("名字含路徑應該拒絕")
	}
	if err := Propose(dir, "x", "沒有檔頭"); err == nil {
		t.Fatal("沒有檔頭應該拒絕")
	}
	if err := Propose(dir, "x", "---\nname: y\ntitle: Y\nsummary: s\n---\n內容"); err == nil {
		t.Fatal("檔頭名字跟提案名字不同應該拒絕")
	}
}

func TestImportFile(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(t.TempDir(), "translator.md")
	os.WriteFile(src, []byte("---\nname: translator\ntitle: 翻譯\nmode: edit\nsummary: 翻譯\n---\n\n你是翻譯。\n"), 0o644)
	r, err := Import(dir, src)
	if err != nil || r.Name != "translator" {
		t.Fatalf("%v %v", r, err)
	}
	if _, err := Get(dir, "translator"); err != nil {
		t.Fatal("匯入後應該在成員名單")
	}
}

func TestWorkflows(t *testing.T) {
	dir := t.TempDir()
	if err := InstallWorkflows(dir); err != nil {
		t.Fatal(err)
	}
	wfs, _ := Workflows(dir)
	if len(wfs) != 3 {
		t.Fatalf("應該有 3 個內建範本，得到 %d", len(wfs))
	}
	w, err := GetWorkflow(dir, "writing")
	if err != nil || !reflect.DeepEqual(w.Steps, []string{"writer", "editor", "boss"}) {
		t.Fatalf("%+v %v", w, err)
	}
	if err := SaveWorkflow(dir, "design", "換配色", []string{"designer", "boss", "engineer"}); err != nil {
		t.Fatal(err)
	}
	w, _ = GetWorkflow(dir, "design")
	if w.Title != "換配色" || len(w.Steps) != 3 {
		t.Fatalf("%+v", w)
	}
}

func names(rs []*Role) string {
	s := ""
	for i, r := range rs {
		if i > 0 {
			s += ","
		}
		s += r.Name
	}
	return s
}
