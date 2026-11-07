package cli

import (
	"fmt"
	"strings"
	"text/tabwriter"

	"github.com/maimai886/ai-office/internal/board"
	"github.com/maimai886/ai-office/internal/events"

	"github.com/maimai886/ai-office/internal/company"
	"github.com/maimai886/ai-office/internal/roster"
)

func cmdRole(c *ctx, co *company.Company, args []string) error {
	if len(args) == 0 {
		return usageError{"用法：office role list|add|propose|approve|import|remove"}
	}
	flags, pos := parse(args[1:], "library")
	one := func(usage string) (string, error) {
		if len(pos) != 1 {
			return "", usageError{"用法：" + usage}
		}
		return pos[0], nil
	}
	switch args[0] {
	case "list":
		if flags["library"] == "true" {
			lib, err := roster.Library()
			if err != nil {
				return err
			}
			c.printf("角色範本庫（使用 office role add <角色> 加入）：\n")
			return printRoles(c, lib)
		}
		hired, err := roster.Hired(co.Dir)
		if err != nil {
			return err
		}
		c.printf("成員名單：\n")
		if err := printRoles(c, hired); err != nil {
			return err
		}
		if p, _ := roster.Proposed(co.Dir); len(p) > 0 {
			c.printf("\n待核准的角色提案（office role approve <角色>）：\n")
			printRoles(c, p)
		}
	case "add", "hire":
		name, err := one("office role add <角色代號> [--desc 職務說明]")
		if err != nil {
			return err
		}
		return researchRole(c, co, name, flags["desc"])
	case "propose":
		return usageError{"新增角色必須先經過職務研究，請改用 office role add <角色代號> --desc 職務說明"}
	case "approve":
		name, err := one("office role approve <角色>")
		if err != nil {
			return err
		}
		if err := roster.Approve(co.Dir, name); err != nil {
			return err
		}
		closeResearch(co, name)
		c.printf("已核准 %s 並加入成員名單\n", name)
	case "import":
		src, err := one("office role import <檔案或網址>")
		if err != nil {
			return err
		}
		r, err := roster.Import(co.Dir, src)
		if err != nil {
			return err
		}
		c.printf("已匯入角色 %s（%s）\n", r.Title, r.Name)
	case "remove", "fire":
		name, err := one("office role remove <角色>")
		if err != nil {
			return err
		}
		if err := roster.Fire(co.Dir, name); err != nil {
			return err
		}
		c.printf("已移除 %s（角色檔已移至 roles/retired，可隨時移回）\n", name)
	default:
		return usageError{"用法：office role list|add|propose|approve|import|remove"}
	}
	return nil
}

// researchRole 建立職務研究任務：職務研究員調查完畢、寫好角色檔後，才會出現在待核准清單。
func researchRole(c *ctx, co *company.Company, name, desc string) error {
	if !roster.ValidName(name) {
		return fmt.Errorf("角色代號 %q 不合法，只能用小寫英數與 -", name)
	}
	if _, err := roster.Get(co.Dir, name); err == nil {
		return fmt.Errorf("%s 已在成員名單中", name)
	}
	tasks, _ := board.LoadAll(co.Board())
	for _, t := range tasks {
		if t.Role == roster.Recruiter && t.Target == name && t.Open() {
			return fmt.Errorf("%s 的職務研究已在進行（%s）", name, t.ID)
		}
	}
	var b strings.Builder
	fmt.Fprintf(&b, "請調查並建立角色「%s」。\n\n", name)
	if desc != "" {
		fmt.Fprintf(&b, "### 職務說明\n%s\n\n", desc)
	}
	if tpl, err := roster.FromLibrary(name); err == nil {
		fmt.Fprintf(&b, "### 角色範本庫中的參考版本\n以下為通用範本，請以調查結果補充、修正，使其符合實務。\n\n%s\n\n", tpl.Body)
	}
	b.WriteString("### 要求\n依職務研究員的調查範圍逐項調查後，輸出角色檔與完整研究報告。角色檔的 name 必須是 " + name + "。")
	t := &board.Task{
		ID: board.NextID(co.Board()), Title: "職務研究：" + name, Role: roster.Recruiter, Target: name,
		Status: board.Todo, Round: 1, Created: now(), CreatedBy: "ceo", Brief: b.String(),
	}
	if err := board.Save(co.Board(), t); err != nil {
		return err
	}
	events.Append(co.Log(), events.Event{Task: t.ID, Role: roster.Recruiter, Kind: "new", Text: "建立職務研究任務：" + name})
	c.printf("已建立職務研究任務 %s。職務研究員完成調查並撰寫角色檔後，", t.ID)
	if co.Cfg.Hiring == "auto" {
		c.printf("將直接加入成員名單。\n")
	} else {
		c.printf("會列入待核准清單（office role approve %s）。\n", name)
	}
	return nil
}

// closeResearch 角色核准後，把對應的職務研究任務標為完成。
func closeResearch(co *company.Company, name string) {
	tasks, _ := board.LoadAll(co.Board())
	for _, t := range tasks {
		if t.Role == roster.Recruiter && t.Target == name && t.Open() {
			t.Status = board.Done
			addDiscussion(co, t, "boss", "使用者已核准新增成員 "+name)
		}
	}
}

func printRoles(c *ctx, roles []*roster.Role) error {
	w := tabwriter.NewWriter(c.out, 0, 2, 2, ' ', 0)
	for _, r := range roles {
		kind := "可改檔"
		if r.Mode == "readonly" {
			kind = "只讀"
		}
		if r.Checks {
			kind += "・檢查型"
		}
		fmt.Fprintf(w, "  %s\t%s\t%s\t%s\n", r.Name, r.Title, kind, r.Summary)
	}
	return w.Flush()
}
