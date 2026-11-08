//go:build windows

package cli

import "os"

// stopSignals 在 Windows 只有 Ctrl-C。
func stopSignals() []os.Signal { return []os.Signal{os.Interrupt} }
