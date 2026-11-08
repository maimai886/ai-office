//go:build windows

package engine

import (
	"os/exec"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

// setGroup 在啟動前先指定停止的做法，回傳啟動後要呼叫的函式。
// 啟動後的函式把子程序放進 Job，再回傳程序結束後的清理函式。
func setGroup(cmd *exec.Cmd) func() func() {
	var mu sync.Mutex
	var job windows.Handle

	// 關掉 Job 就能讓整組程序一起結束，沒有 Job 時退回只殺主程序。
	closeJob := func() {
		mu.Lock()
		defer mu.Unlock()
		if job != 0 {
			windows.CloseHandle(job)
			job = 0
		}
	}
	cmd.Cancel = func() error {
		closeJob()
		if cmd.Process == nil {
			return nil
		}
		return cmd.Process.Kill()
	}

	return func() func() {
		noop := func() {}
		h, err := windows.CreateJobObject(nil, nil)
		if err != nil {
			return noop
		}
		info := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{}
		info.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
		if _, err := windows.SetInformationJobObject(h, windows.JobObjectExtendedLimitInformation,
			uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info))); err != nil {
			windows.CloseHandle(h)
			return noop
		}
		p, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, uint32(cmd.Process.Pid))
		if err != nil {
			windows.CloseHandle(h)
			return noop
		}
		err = windows.AssignProcessToJobObject(h, p)
		windows.CloseHandle(p)
		if err != nil {
			windows.CloseHandle(h)
			return noop
		}
		mu.Lock()
		job = h
		mu.Unlock()
		return closeJob
	}
}
