package cli

import (
	"fmt"
	"text/tabwriter"

	"github.com/maimai886/ai-office/internal/company"
	"github.com/maimai886/ai-office/internal/config"
)

func cmdConfig(c *ctx, co *company.Company, args []string) error {
	if len(args) == 0 || args[0] == "get" {
		w := tabwriter.NewWriter(c.out, 0, 2, 2, ' ', 0)
		for _, s := range config.Settings {
			if len(args) > 1 && args[1] != s.Key {
				continue
			}
			v, _ := co.Cfg.Get(s.Key)
			fmt.Fprintf(w, "%s\t%s\t%s\n", s.Key, v, s.Label)
		}
		return w.Flush()
	}
	if args[0] != "set" || len(args) != 3 {
		return usageError{"用法：office config get [項目]｜office config set <項目> <值>"}
	}
	if err := co.Cfg.Set(args[1], args[2]); err != nil {
		return err
	}
	if err := co.SaveConfig(); err != nil {
		return err
	}
	c.printf("已將 %s 設為 %s（排程器會在下一次掃描時套用）\n", args[1], args[2])
	return nil
}
