//go:build unix

package engine

import (
	"os/exec"
	"syscall"
)

// setGroup 回傳啟動後要呼叫的函式，它再回傳程序結束後的清理函式，unix 兩者都不用做事。
// AI 工具常常會再開子程式，所以放進同一個程式群組，逾時時整組一起停。
func setGroup(cmd *exec.Cmd) func() func() {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		if cmd.Process == nil {
			return nil
		}
		return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
	return func() func() { return func() {} }
}
