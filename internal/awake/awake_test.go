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
