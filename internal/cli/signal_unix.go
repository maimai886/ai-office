//go:build unix

package cli

import (
	"os"
	"syscall"
)

// stopSignals 是會讓排程器收工的訊號。
func stopSignals() []os.Signal { return []os.Signal{os.Interrupt, syscall.SIGTERM} }
