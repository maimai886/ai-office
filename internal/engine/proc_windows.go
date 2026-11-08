//go:build windows

package engine

import (
	"os/exec"
	"unsafe"

	"golang.org/x/sys/windows"
)

// setGroup 在 Windows 不用事先設定，真正的綁定在 afterStart。
func setGroup(cmd *exec.Cmd) {}

// afterStart 把剛啟動的子程序放進 Job，停止時關掉 Job，整組程序一起結束。
func afterStart(cmd *exec.Cmd) {
	h, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return
	}
	info := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{}
	info.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	windows.SetInformationJobObject(h, windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info)))
	p, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, uint32(cmd.Process.Pid))
	if err != nil {
		windows.CloseHandle(h)
		return
	}
	windows.AssignProcessToJobObject(h, p)
	windows.CloseHandle(p)
	cmd.Cancel = func() error { return windows.CloseHandle(h) }
}
