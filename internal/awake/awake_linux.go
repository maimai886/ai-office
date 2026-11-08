//go:build linux

package awake

import (
	"os"
	"os/exec"
	"syscall"
)

func supported() bool {
	_, err := exec.LookPath("systemd-inhibit")
	return err == nil
}

func hold() (func(), error) {
	if !supported() {
		return nil, ErrUnsupported
	}
	argv := inhibitArgs(os.Getpid())
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return func() {
		syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		cmd.Wait()
	}, nil
}
