//go:build unix

package engine

import (
	"os/exec"
	"syscall"
)

// AI 工具常常會再開子程式，所以放進同一個程式群組，逾時時整組一起停。
func setGroup(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		if cmd.Process == nil {
			return nil
		}
		return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
}

// afterStart 在 unix 不需要額外動作，程式群組已在啟動前設好。
func afterStart(cmd *exec.Cmd) {}
