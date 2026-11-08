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

	"github.com/maimai886/ai-office/internal/config"
)

// Run 用設定的指令執行，輸出同時寫進 logPath。ctx 逾時或取消時整組程式一起停。
// extra 附加在指令後面，用來帶開新對話或接續對話的參數，{session} 由呼叫端先換好。
func Run(ctx context.Context, e config.Engine, readonly bool, prompt, dir, logPath string, extra []string) (string, error) {
	args := e.Edit
	if readonly && len(e.Readonly) > 0 {
		args = e.Readonly
	}
	if len(args) == 0 {
		return "", fmt.Errorf("引擎沒有設定指令")
	}
	args = append(append([]string(nil), args...), extra...)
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
