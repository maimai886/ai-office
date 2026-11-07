package cli

import (
	"strings"

	"github.com/maimai886/ai-office/internal/company"
	"github.com/maimai886/ai-office/internal/roster"
)

func cmdWorkflow(c *ctx, co *company.Company, args []string) error {
	if len(args) == 0 {
		return usageError{"用法：office workflow list|save"}
	}
	flags, pos := parse(args[1:])
	switch args[0] {
	case "list":
		wfs, err := roster.Workflows(co.Dir)
		if err != nil {
			return err
		}
		for _, w := range wfs {
			c.printf("  %s\t%s\t%s\n", w.Name, w.Title, strings.Join(w.Steps, " → "))
		}
	case "save":
		if len(pos) != 1 || flags["steps"] == "" {
			return usageError{"用法：office workflow save <名稱> --title <標題> --steps a,b,boss"}
		}
		steps := splitList(flags["steps"])
		if err := checkSteps(co, steps); err != nil {
			return err
		}
		if err := roster.SaveWorkflow(co.Dir, pos[0], flags["title"], steps); err != nil {
			return err
		}
		c.printf("已儲存流程範本 %s：%s\n", pos[0], strings.Join(steps, " → "))
	default:
		return usageError{"用法：office workflow list|save"}
	}
	return nil
}
