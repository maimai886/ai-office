//go:build windows

package awake

import (
	"runtime"
	"sync"

	"golang.org/x/sys/windows"
)

const (
	esContinuous     = 0x80000000
	esSystemRequired = 0x00000001
)

var setState = windows.NewLazySystemDLL("kernel32.dll").NewProc("SetThreadExecutionState")

func supported() bool { return true }

// hold 開一個固定在作業系統執行緒上的 goroutine 設定狀態，因為這個設定跟著執行緒走。
func hold() (func(), error) {
	done := make(chan struct{})
	ready := make(chan error, 1)
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		r, _, err := setState.Call(uintptr(esContinuous | esSystemRequired))
		if r == 0 {
			ready <- err
			return
		}
		ready <- nil
		<-done
		setState.Call(uintptr(esContinuous))
	}()
	if err := <-ready; err != nil {
		return nil, err
	}
	var once sync.Once
	return func() { once.Do(func() { close(done) }) }, nil
}
