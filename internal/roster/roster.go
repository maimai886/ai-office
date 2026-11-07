// Package roster 管成員：角色檔解析、內建角色範本庫、公司的成員名單。
//
// 工作區裡：
//
//	roles/            在職的角色
//	roles/proposed/   CEO 提案、待使用者核准的角色
//	roles/retired/    移除的角色（不刪除，想回來可以搬回去）
package roster

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/maimai886/ai-office/assets"
	"github.com/maimai886/ai-office/internal/front"
)

type Role struct {
	Name    string
	Title   string
	Mode    string // edit 或 readonly
	Checks  bool   // 檢查型角色：回報有問題時退回上一階段
	Engine  string // 固定用哪個 AI；空的用公司預設
	Summary string
	Body    string
}

// System 是系統內建成員：建立工作區時就加入，不能移除。
var System = []string{"ceo", "recruiter"}

// Recruiter 是職務研究員；新增任何成員前都要先由他完成職務研究。
const Recruiter = "recruiter"

var validName = regexp.MustCompile(`^[a-z][a-z0-9-]{0,39}$`)

// ValidName 角色名只能用小寫英數和 -，避免變成路徑。
func ValidName(name string) bool { return validName.MatchString(name) }

func ParseRole(text string) (*Role, error) {
	if !strings.HasPrefix(strings.TrimLeft(text, "\ufeff"), "---") {
		return nil, errors.New("角色檔要用 --- 檔頭開始")
	}
	meta, body, err := front.Parse(strings.TrimLeft(text, "\ufeff"))
	if err != nil {
		return nil, err
	}
	r := &Role{
		Name: meta["name"], Title: meta["title"], Mode: meta["mode"], Checks: meta["checks"] == "true",
		Engine: meta["engine"], Summary: meta["summary"], Body: strings.TrimSpace(body),
	}
	if !ValidName(r.Name) {
		return nil, fmt.Errorf("角色名 %q 不合法，只能用小寫英數和 -", r.Name)
	}
	if r.Title == "" {
		r.Title = r.Name
	}
	if r.Mode != "readonly" {
		r.Mode = "edit"
	}
	return r, nil
}

func Library() ([]*Role, error) {
	files, err := assets.FS.ReadDir("library")
	if err != nil {
		return nil, err
	}
	var out []*Role
	for _, f := range files {
		data, err := assets.FS.ReadFile("library/" + f.Name())
		if err != nil {
			return nil, err
		}
		r, err := ParseRole(string(data))
		if err != nil {
			return nil, fmt.Errorf("角色範本庫 %s：%w", f.Name(), err)
		}
		out = append(out, r)
	}
	return out, nil
}

func libraryText(name string) ([]byte, error) {
	if !ValidName(name) {
		return nil, fmt.Errorf("角色名 %q 不合法", name)
	}
	data, err := assets.FS.ReadFile("library/" + name + ".md")
	if err != nil {
		return nil, fmt.Errorf("角色範本庫沒有 %s", name)
	}
	return data, nil
}

func FromLibrary(name string) (*Role, error) {
	data, err := libraryText(name)
	if err != nil {
		return nil, err
	}
	return ParseRole(string(data))
}

func rolesDir(company string) string { return filepath.Join(company, "roles") }

func readDir(dir string) ([]*Role, error) {
	files, _ := filepath.Glob(filepath.Join(dir, "*.md"))
	var out []*Role
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			return out, err
		}
		r, err := ParseRole(string(data))
		if err != nil {
			return out, fmt.Errorf("%s：%w", filepath.Base(f), err)
		}
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// Hired 是在職的成員。
func Hired(company string) ([]*Role, error) { return readDir(rolesDir(company)) }

// Proposed 是待使用者核准的角色。
func Proposed(company string) ([]*Role, error) {
	return readDir(filepath.Join(rolesDir(company), "proposed"))
}

func Get(company, name string) (*Role, error) {
	if !ValidName(name) {
		return nil, fmt.Errorf("角色名 %q 不合法", name)
	}
	data, err := os.ReadFile(filepath.Join(rolesDir(company), name+".md"))
	if err != nil {
		return nil, fmt.Errorf("成員名單中沒有 %s", name)
	}
	return ParseRole(string(data))
}

func write(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

// Hire 從角色範本庫新增一個角色到成員名單。
func Hire(company, name string) error {
	if _, err := Get(company, name); err == nil {
		return fmt.Errorf("%s 已在成員名單中", name)
	}
	data, err := libraryText(name)
	if err != nil {
		return err
	}
	return write(filepath.Join(rolesDir(company), name+".md"), data)
}

// Propose 存一份 CEO 寫的新角色，待使用者核准。
func Propose(company, name, text string) error {
	if !ValidName(name) {
		return fmt.Errorf("角色名 %q 不合法，只能用小寫英數和 -", name)
	}
	r, err := ParseRole(text)
	if err != nil {
		return err
	}
	if r.Name != name {
		return fmt.Errorf("角色檔裡的 name 是 %s，跟提案的 %s 不同", r.Name, name)
	}
	if _, err := Get(company, name); err == nil {
		return fmt.Errorf("%s 已在成員名單中", name)
	}
	return write(filepath.Join(rolesDir(company), "proposed", name+".md"), []byte(text))
}

// Approve 使用者核准提案，角色進成員名單。
func Approve(company, name string) error {
	if !ValidName(name) {
		return fmt.Errorf("角色名 %q 不合法", name)
	}
	src := filepath.Join(rolesDir(company), "proposed", name+".md")
	if _, err := os.Stat(src); err != nil {
		return fmt.Errorf("沒有 %s 的提案", name)
	}
	return os.Rename(src, filepath.Join(rolesDir(company), name+".md"))
}

// Fire 移除：移到 retired，不刪除。CEO 不能移除。
func Fire(company, name string) error {
	for _, s := range System {
		if name == s {
			return fmt.Errorf("%s 是系統內建成員，不能移除", name)
		}
	}
	if _, err := Get(company, name); err != nil {
		return err
	}
	dst := filepath.Join(rolesDir(company), "retired", name+".md")
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	return os.Rename(filepath.Join(rolesDir(company), name+".md"), dst)
}

// SaveResearch 保存職務研究報告，核准時可以對照。
func SaveResearch(company, name, text string) error {
	if !ValidName(name) {
		return fmt.Errorf("角色名 %q 不合法", name)
	}
	return write(filepath.Join(rolesDir(company), "research", name+".md"), []byte(text))
}

// Import 從檔案或網址匯入別人分享的角色，直接進成員名單。
func Import(company, src string) (*Role, error) {
	var data []byte
	var err error
	if strings.HasPrefix(src, "http://") || strings.HasPrefix(src, "https://") {
		client := &http.Client{Timeout: 15 * time.Second}
		resp, e := client.Get(src)
		if e != nil {
			return nil, e
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("下載失敗：%s", resp.Status)
		}
		data, err = io.ReadAll(io.LimitReader(resp.Body, 256*1024))
	} else {
		data, err = os.ReadFile(src)
	}
	if err != nil {
		return nil, err
	}
	r, err := ParseRole(string(data))
	if err != nil {
		return nil, err
	}
	if _, err := Get(company, r.Name); err == nil {
		return nil, fmt.Errorf("%s 已在成員名單中", r.Name)
	}
	return r, write(filepath.Join(rolesDir(company), r.Name+".md"), data)
}
