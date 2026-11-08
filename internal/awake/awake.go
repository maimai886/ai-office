// Package awake 在有工作時阻止電腦睡眠。
package awake

import (
	"errors"
	"strconv"
)

// ErrUnsupported 代表這個系統沒有可用的防睡眠方法。
var ErrUnsupported = errors.New("這個系統不支援防睡眠")

// Hold 阻止睡眠，回傳的 release 可以重複呼叫。enable 為 false 時什麼都不做。
func Hold(enable bool) (release func(), err error) {
	if !enable {
		return func() {}, nil
	}
	return hold()
}

// Supported 回報這台電腦能不能防睡眠。
func Supported() bool { return supported() }

// inhibitArgs 是 Linux 防睡眠的指令。被擋住的程序是 tail，office 結束它就跟著結束，
// 就算 office 當掉也不會留下一直擋睡眠的孤兒程序。
func inhibitArgs(pid int) []string {
	return []string{"systemd-inhibit", "--what=sleep", "--why=AI Office 有員工在工作", "--mode=block",
		"tail", "--pid=" + strconv.Itoa(pid), "-f", "/dev/null"}
}
