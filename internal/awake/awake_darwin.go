//go:build darwin

package awake

import (
	"os"
	"os/exec"
	"strconv"
)

func supported() bool { return true }

func hold() (func(), error) {
	cmd := exec.Command("caffeinate", "-i", "-w", strconv.Itoa(os.Getpid()))
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return func() {
		cmd.Process.Kill()
		cmd.Wait()
	}, nil
}
