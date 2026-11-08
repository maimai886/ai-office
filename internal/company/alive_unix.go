//go:build unix

package company

import "syscall"

// processAlive 用訊號 0 試探程序是否還在。
func processAlive(pid int) bool { return pid > 0 && syscall.Kill(pid, 0) == nil }
