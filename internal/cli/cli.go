// Package cli 是 office 指令。
package cli

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"

	"github.com/maimai886/ai-office/internal/company"
)

// Version 發布時由編譯參數帶入。
var Version = "0.1.0-dev"

type ctx struct {
	in  *bufio.Reader
	out io.Writer
	err io.Writer
	raw io.Reader
}

func (c *ctx) printf(format string, a ...any) { fmt.Fprintf(c.out, format, a...) }

// ask 問一個問題，直接按 Enter 用預設值。
func (c *ctx) ask(q, def string) string {
	if def != "" {
		fmt.Fprintf(c.out, "%s [%s]：", q, def)
	} else {
		fmt.Fprintf(c.out, "%s：", q)
	}
	line, _ := c.in.ReadString('\n')
	line = strings.TrimSpace(line)
	if line == "" {
		return def
	}
	return line
}

type usageError struct{ msg string }

func (e usageError) Error() string { return e.msg }

func Run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	c := &ctx{in: bufio.NewReader(stdin), out: stdout, err: stderr, raw: stdin}
	if len(args) == 0 {
		c.printf("%s", helpText)
		return 0
	}
	args, home := extractHome(args)
	if home != "" {
		old, had := os.LookupEnv("OFFICE_HOME")
		os.Setenv("OFFICE_HOME", home)
		defer func() {
			if had {
				os.Setenv("OFFICE_HOME", old)
			} else {
				os.Unsetenv("OFFICE_HOME")
			}
		}()
	}
	if len(args) == 0 {
		c.printf("%s", helpText)
		return 0
	}
	cmd, rest := args[0], args[1:]
	var err error
	switch cmd {
	case "help", "-h", "--help":
		c.printf("%s", helpText)
	case "version", "--version", "-v":
		c.printf("office %s\n", Version)
	case "init":
		err = cmdInit(c, rest)
	case "project":
		err = withCompany(c, rest, cmdProject)
	case "task":
		err = withCompany(c, rest, cmdTask)
	case "role":
		err = withCompany(c, rest, cmdRole)
	case "workflow":
		err = withCompany(c, rest, cmdWorkflow)
	case "status":
		err = withCompany(c, rest, cmdStatus)
	case "run":
		err = withCompany(c, rest, cmdRun)
	case "config":
		err = withCompany(c, rest, cmdConfig)
	case "doctor":
		err = withCompany(c, rest, cmdDoctor)
	case "chat":
		err = withCompany(c, rest, cmdChat)
	case "schedule":
		err = withCompany(c, rest, cmdSchedule)
	case "log":
		err = withCompany(c, rest, cmdLog)
	case "telegram":
		err = withCompany(c, rest, cmdTelegram)
	case "service":
		err = withCompany(c, rest, cmdService)
	default:
		err = usageError{fmt.Sprintf("未知的指令：%s。執行 office help 查看所有指令。", cmd)}
	}
	if err != nil {
		fmt.Fprintln(stderr, err.Error())
		return 1
	}
	return 0
}

// extractHome 取出全域旗標 --home，它可以放在任何位置，優先於環境變數 OFFICE_HOME。
func extractHome(args []string) ([]string, string) {
	var out []string
	home := ""
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--home" && i+1 < len(args) {
			home = args[i+1]
			i++
		} else if v, ok := strings.CutPrefix(a, "--home="); ok {
			home = v
		} else {
			out = append(out, a)
		}
	}
	return out, home
}

func withCompany(c *ctx, args []string, fn func(*ctx, *company.Company, []string) error) error {
	co, err := company.Find()
	if err != nil {
		return err
	}
	return fn(c, co, args)
}

// parse 拆開 --旗標 和其他參數，旗標可以放在任何位置。bools 是不用帶值的旗標。
func parse(args []string, bools ...string) (map[string]string, []string) {
	isBool := map[string]bool{}
	for _, b := range bools {
		isBool[b] = true
	}
	flags := map[string]string{}
	var pos []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "-" || !strings.HasPrefix(a, "--") {
			pos = append(pos, a)
			continue
		}
		name := strings.TrimPrefix(a, "--")
		if k, v, ok := strings.Cut(name, "="); ok {
			flags[k] = v
			continue
		}
		if isBool[name] {
			flags[name] = "true"
			continue
		}
		if i+1 < len(args) {
			flags[name] = args[i+1]
			i++
		} else {
			flags[name] = ""
		}
	}
	return flags, pos
}

func splitList(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// readBody 讀 --body 或 --body-file（- 代表標準輸入）。
func readBody(c *ctx, flags map[string]string) (string, error) {
	if b, ok := flags["body"]; ok {
		return b, nil
	}
	f, ok := flags["body-file"]
	if !ok {
		f, ok = flags["file"]
	}
	if !ok {
		return "", nil
	}
	if f == "-" {
		data, err := io.ReadAll(c.in)
		return string(data), err
	}
	data, err := os.ReadFile(f)
	return string(data), err
}

func sortedKeys(m map[string]bool) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

const helpText = `office：AI Office 命令列工具

工作區
  office init                         建立工作區（互動式）
  office doctor [--fix]               檢查設定、AI 工具與專案資料夾
  office config get [項目]             顯示設定
  office config set <項目> <值>        修改設定（可用項目見 office config get）

專案
  office project add <資料夾> [--name 名稱] [--priority high|normal] [--notes 備註]
  office project scan <資料夾> [--yes]  列出資料夾下的子資料夾並選擇登記
  office project list
  office project remove <名稱>         取消登記（不會刪除任何檔案）

成員
  office role list [--library]        成員名單；--library 顯示角色範本庫
  office role add <角色代號> [--desc 職務說明]
                                      新增成員：先建立職務研究任務，調查完成並核准後加入
  office role approve <角色>           核准職務研究完成的角色
  office role import <檔案或網址>       匯入外部角色檔
  office role remove <角色>            移除成員（角色檔移至 roles/retired）

流程範本
  office workflow list
  office workflow save <名稱> --title <標題> --steps a,b,boss

任務
  office task add --project P --role R [--then a,b,boss] [--workflow W]
                  [--after T0001,T0002] [--engine E] --title T [--body 內容 | --body-file 檔案或 -]
  office task list [--project P] [--status S] [--all]
  office task show <編號>
  office task reply <編號> <回覆或修改意見>
  office task approve <編號>          確認通過，流程繼續
  office task retry <編號>            重新執行受阻或失敗的任務
  office task cancel <編號>           取消任務（執行中的程序會停止）

聊天室
  office chat "<訊息>"                 以老闆身分在聊天室發言，用 @代號 叫成員
  office chat --tail N                看最近 N 則（預設 20）
  office chat --thread <訊息編號>      看同一串對話

定時任務
  office schedule add --cron "0 9 * * 1-5" --project P --role R --title T
                      [--body 內容 | --body-file 檔案或 -] [--then a,b]
  office schedule list
  office schedule pause|resume|remove|run <編號>

工作日誌
  office log                          今天全公司的每次執行
  office log <角色代號>                這位員工最近 7 天
  office log <T編號>                  這個任務整條鏈的執行、問答與相關聊天
  office log --date YYYY-MM-DD        指定日期
  office log --full <檔名或路徑>       印出一次執行的完整內容

Telegram
  office telegram setup [--token T]   設定機器人並用手機綁定
  office telegram status              顯示設定與綁定狀態
  office telegram test                送一則測試訊息
  office telegram unbind              解除手機綁定（保留 token）

狀態與執行
  office status                       各專案狀態與待決策事項
  office run [--port 8790] [--no-web] 啟動排程器與網頁介面
  office service install|uninstall|status
                                      安裝成開機自動執行的背景服務

全域旗標
  --home <資料夾>                      指定工作區，優先於 OFFICE_HOME

工作區位置依序取自：環境變數 OFFICE_HOME、目前資料夾往上尋找 office.json、~/ai-company。
`
