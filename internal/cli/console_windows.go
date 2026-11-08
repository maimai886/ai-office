//go:build windows

package cli

import "golang.org/x/sys/windows"

// hideConsole 脫離主控台視窗，背景服務才不會留一個黑視窗。
func hideConsole() {
	windows.NewLazySystemDLL("kernel32.dll").NewProc("FreeConsole").Call()
}
