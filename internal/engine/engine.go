// Package engine 把任務交給 AI 命令列工具執行。
// 不管是 claude、codex、gemini 還是 cursor-agent，都是「送一段提示、在資料夾裡做事、印出文字」。
package engine

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/maimai886/ai-office/internal/board"
	"github.com/maimai886/ai-office/internal/config"
	"github.com/maimai886/ai-office/internal/report"
	"github.com/maimai886/ai-office/internal/roster"
)

// BuildPrompt 組出送給成員的整段提示。
func BuildPrompt(role *roster.Role, rules string, t *board.Task, related []*board.Task) string {
	var b strings.Builder
	b.WriteString("# 你的角色\n\n")
	b.WriteString(role.Body)
	if strings.TrimSpace(rules) != "" {
		b.WriteString("\n\n# 公司規則\n\n")
		b.WriteString(strings.TrimSpace(rules))
	}
	fmt.Fprintf(&b, "\n\n# 這次的任務 %s：%s\n\n", t.ID, t.Title)
	if t.Project != "" {
		fmt.Fprintf(&b, "專案：%s（就是你現在所在的資料夾）\n", t.Project)
	}
	if t.Round > 1 {
		fmt.Fprintf(&b, "這是第 %d 輪。\n", t.Round)
	}
	b.WriteString("\n## 交代\n\n")
	b.WriteString(t.Brief)
	if strings.TrimSpace(t.Discussion) != "" {
		b.WriteString("\n\n## 到目前為止的討論\n\n")
		b.WriteString(t.Discussion)
	}
	for _, r := range related {
		if strings.TrimSpace(r.Report) == "" {
			continue
		}
		fmt.Fprintf(&b, "\n\n## %s（%s）的回報\n\n%s", r.ID, r.Role, r.Report)
	}
	b.WriteString("\n\n# 完成之後怎麼回報\n\n")
	b.WriteString("最後一定要印出下面這個區塊，排程器靠它知道結果。不要用程式碼區塊包起來。\n\n")
	b.WriteString(report.Begin + "\n")
	b.WriteString("result: done 或 blocked 或 needs-boss\n")
	b.WriteString("summary: 一句話說結果\n")
	if role.Checks {
		b.WriteString("issues: 找到幾個問題，沒有問題寫 0\n")
	}
	b.WriteString("---\n詳細回報：做了什麼、驗證了什麼、沒驗到什麼。\n")
	b.WriteString(report.NewTask + "\n")
	b.WriteString("role: 需要別的角色幫忙時才寫這段，例如 researcher\n")
	b.WriteString("title: 要對方做的事\n---\n交代內容\n")
	b.WriteString(report.End + "\n\n")
	b.WriteString("- 完成寫 done；做不下去寫 blocked 並說明原因；需需使用者決策（規格不清楚、要推送、要刪資料、要花錢）寫 needs-boss 並列出選項。\n")
	b.WriteString("- 不需要別人幫忙就整段刪掉 " + report.NewTask + " 那一段。\n")
	return b.String()
}

// Run 用設定的指令執行，輸出同時寫進 logPath。ctx 逾時或取消時整組程式一起停。
func Run(ctx context.Context, e config.Engine, readonly bool, prompt, dir, logPath string) (string, error) {
	args := e.Edit
	if readonly && len(e.Readonly) > 0 {
		args = e.Readonly
	}
	if len(args) == 0 {
		return "", fmt.Errorf("引擎沒有設定指令")
	}
	args = append([]string(nil), args...)
	viaArg := e.PromptVia == "arg"
	for i, a := range args {
		if strings.Contains(a, "{prompt}") {
			args[i] = strings.ReplaceAll(a, "{prompt}", prompt)
			viaArg = true
		}
	}
	cmd := exec.CommandContext(ctx, args[0], args[1:]...)
	cmd.Dir = dir
	cmd.WaitDelay = 3 * time.Second
	afterStart := setGroup(cmd)
	if !viaArg {
		cmd.Stdin = strings.NewReader(prompt)
	}
	if err := os.MkdirAll(filepath.Dir(logPath), 0o755); err != nil {
		return "", err
	}
	logf, err := os.Create(logPath)
	if err != nil {
		return "", err
	}
	defer logf.Close()
	fmt.Fprintf(logf, "$ %s\n（工作資料夾 %s）\n\n", strings.Join(args[:1], " "), dir)
	var buf bytes.Buffer
	w := io.MultiWriter(&buf, logf)
	cmd.Stdout, cmd.Stderr = w, w
	if err = cmd.Start(); err == nil {
		cleanup := afterStart()
		err = cmd.Wait()
		cleanup()
	}
	if ctx.Err() != nil {
		return buf.String(), ctx.Err()
	}
	return buf.String(), err
}

// Available 檢查這個 AI 工具有沒有裝。
func Available(e config.Engine) bool {
	args := e.Edit
	if len(args) == 0 {
		args = e.Readonly
	}
	if len(args) == 0 {
		return false
	}
	_, err := exec.LookPath(args[0])
	return err == nil
}
