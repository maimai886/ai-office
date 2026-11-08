package company

import (
	"os"
	"testing"
)

func TestProcessAlive(t *testing.T) {
	if !processAlive(os.Getpid()) {
		t.Fatal("自己的程序應該活著")
	}
	if processAlive(0x7ffffff0) {
		t.Fatal("不存在的 pid 不該算活著")
	}
}
