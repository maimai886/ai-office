package cli

import (
	"fmt"
	"strconv"
	"strings"
	"text/tabwriter"

	"github.com/maimai886/ai-office/internal/company"
)

func cmdProject(c *ctx, co *company.Company, args []string) error {
	if len(args) == 0 {
		return usageError{"用法：office project add|scan|list|remove"}
	}
	flags, pos := parse(args[1:], "yes")
	switch args[0] {
	case "add":
		if len(pos) != 1 {
			return usageError{"用法：office project add <資料夾> [--name 名稱] [--priority high|normal] [--notes 備註]"}
		}
		p, err := co.AddProject(pos[0], flags["name"], flags["priority"], flags["notes"])
		if err != nil {
			return err
		}
		c.printf("已登記專案 %s（%s）\n", p.Name, p.Path)
	case "scan":
		if len(pos) != 1 {
			return usageError{"用法：office project scan <資料夾> [--yes]"}
		}
		return scanAndAdd(c, co, pos[0], flags["yes"] == "true")
	case "list":
		if len(co.Cfg.Projects) == 0 {
			c.printf("還沒有登記任何專案。用 office project add <資料夾> 或 office project scan <資料夾>。\n")
			return nil
		}
		w := tabwriter.NewWriter(c.out, 0, 2, 2, ' ', 0)
		fmt.Fprintln(w, "專案\t優先\t資料夾\t備註")
		for _, p := range co.Cfg.Projects {
			fmt.Fprintf(w, "%s\t%s\t%s\t%s\n", p.Name, p.Priority, p.Path, p.Notes)
		}
		w.Flush()
	case "remove":
		if len(pos) != 1 {
			return usageError{"用法：office project remove <名稱>"}
		}
		if err := co.RemoveProject(pos[0]); err != nil {
			return err
		}
		c.printf("已取消登記 %s（未變更任何檔案）\n", pos[0])
	default:
		return usageError{"用法：office project add|scan|list|remove"}
	}
	return nil
}

func scanAndAdd(c *ctx, co *company.Company, root string, yes bool) error {
	list, err := co.Candidates(root)
	if err != nil {
		return err
	}
	if len(list) == 0 {
		c.printf("%s 底下沒有尚未登記的資料夾。\n", root)
		return nil
	}
	chosen := list
	if !yes {
		c.printf("在 %s 找到下列資料夾：\n", root)
		for i, cand := range list {
			mark := ""
			if cand.Git {
				mark = "（git）"
			}
			c.printf("  %2d. %s%s\n", i+1, cand.Name, mark)
		}
		ans := c.ask("請輸入要加入的編號（以逗號分隔；all 表示全部；直接按 Enter 略過）", "")
		chosen = nil
		switch strings.ToLower(ans) {
		case "":
		case "all":
			chosen = list
		default:
			for _, s := range splitList(ans) {
				n, err := strconv.Atoi(s)
				if err != nil || n < 1 || n > len(list) {
					return fmt.Errorf("無效的編號：%s", s)
				}
				chosen = append(chosen, list[n-1])
			}
		}
	}
	for _, cand := range chosen {
		if _, err := co.AddProject(cand.Path, cand.Name, "", ""); err != nil {
			c.printf("  略過 %s：%v\n", cand.Name, err)
			continue
		}
		c.printf("  已登記 %s\n", cand.Name)
	}
	return nil
}
