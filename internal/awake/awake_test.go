package awake

import "testing"

func TestHold關閉時回傳不做事的release(t *testing.T) {
	release, err := Hold(false)
	if err != nil {
		t.Fatal(err)
	}
	if release == nil {
		t.Fatal("release 不應為 nil")
	}
	release()
	release()
}

func TestInhibitArgs帶office的pid(t *testing.T) {
	args := inhibitArgs(4321)
	found := false
	for _, a := range args {
		if a == "--pid=4321" {
			found = true
		}
		if a == "infinity" {
			t.Error("不該再用 sleep infinity")
		}
	}
	if !found || args[0] != "systemd-inhibit" {
		t.Errorf("參數錯: %v", args)
	}
}
