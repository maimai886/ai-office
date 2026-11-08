// Package engine 把任務交給 AI 命令列工具執行。
// 不管是 claude、codex、gemini 還是 cursor-agent，都是「送一段提示、在資料夾裡做事、印出文字」。
package engine

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/maimai886/ai-office/internal/config"
)

// Run 用設定的指令執行，指令標頭與輸出同時寫進 log，log 可以是 nil。ctx 逾時或取消時整組程式一起停。
// extra 附加在指令後面，用來帶開新對話或接續對話的參數，{session} 由呼叫端先換好。
func Run(ctx context.Context, e config.Engine, readonly bool, prompt, dir string, log io.Writer, extra []string) (string, error) {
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
	if viaArg && runtime.GOOS == "windows" {
		if resolved, err := exec.LookPath(args[0]); err == nil {
			if err := batchArgvBlocked(runtime.GOOS, resolved); err != nil {
				return "", err
			}
		}
	}
	cmd := exec.CommandContext(ctx, args[0], args[1:]...)
	cmd.Dir = dir
	cmd.WaitDelay = 3 * time.Second
	afterStart := setGroup(cmd)
	if !viaArg {
		cmd.Stdin = strings.NewReader(prompt)
	}
	if log == nil {
		log = io.Discard
	}
	fmt.Fprintf(log, "$ %s\n（工作資料夾 %s）\n\n", strings.Join(args[:1], " "), dir)
	var buf bytes.Buffer
	w := io.MultiWriter(&buf, log)
	cmd.Stdout, cmd.Stderr = w, w
	var err error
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

// batchArgvBlocked 判斷 prompt 能不能放命令列傳給這個執行檔。
// Windows 上 .cmd、.bat 會交給 cmd.exe 解讀命令列，聊天或 Telegram 的文字可能被當成指令執行，
// 也繞過唯讀，所以一律拒絕。resolved 是 exec.LookPath 找到的完整路徑。
func batchArgvBlocked(goos, resolved string) error {
	if goos != "windows" {
		return nil
	}
	ext := strings.ToLower(filepath.Ext(resolved))
	if ext != ".cmd" && ext != ".bat" {
		return nil
	}
	return fmt.Errorf("%s 是批次檔，在 Windows 用命令列傳 prompt 會被 cmd.exe 當成指令解讀，已拒絕執行。請把這個 AI 的設定改成用標準輸入傳 prompt（prompt_via: stdin，指令裡拿掉 {prompt}）", filepath.Base(resolved))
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
