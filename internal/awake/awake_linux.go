//go:build linux

package awake

import "os/exec"

func supported() bool {
	_, err := exec.LookPath("systemd-inhibit")
	return err == nil
}

func hold() (func(), error) {
	if !supported() {
		return nil, ErrUnsupported
	}
	cmd := exec.Command("systemd-inhibit", "--what=sleep", "--why=AI Office 有員工在工作", "--mode=block", "sleep", "infinity")
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return func() {
		cmd.Process.Kill()
		cmd.Wait()
	}, nil
}
