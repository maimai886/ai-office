//go:build !windows

package cli

// hideConsole 只有 Windows 需要。
func hideConsole() {}
