package cli

import (
	"bytes"
	"strings"
	"testing"

	"github.com/maimai886/ai-office/internal/awake"
)

func TestHome旗標優先於環境變數(t *testing.T) {
	dir := newCompany(t)
	t.Setenv("OFFICE_HOME", "/不存在的資料夾")
	for _, args := range [][]string{
		{"--home", dir, "config", "get"},
		{"config", "get", "--home", dir},
		{"--home=" + dir, "config", "get"},
	} {
		if out, e, code := run(t, "", args...); code != 0 || !strings.Contains(out, "default_engine") {
			t.Errorf("%v 失敗: code=%d out=%q err=%q", args, code, out, e)
		}
	}
	if _, _, code := run(t, "", "config", "get"); code == 0 {
		t.Error("沒帶 --home 時應該用壞掉的環境變數而失敗")
	}
}

func TestHome只在該次執行有效(t *testing.T) {
	dir := newCompany(t)
	t.Setenv("OFFICE_HOME", dir)
	run(t, "", "--home", "/別處", "config", "get")
	if _, _, code := run(t, "", "config", "get"); code != 0 {
		t.Error("跑完 --home 後環境變數應該還原")
	}
}

func TestServiceStatus可以執行(t *testing.T) {
	newCompany(t)
	out, _, code := run(t, "", "service", "status")
	if code != 0 || !strings.Contains(out, "背景服務") {
		t.Errorf("code=%d out=%q", code, out)
	}
	if _, _, code := run(t, "", "service"); code == 0 {
		t.Error("沒給子指令應失敗")
	}
}

func TestSleepGuard依狀態切換(t *testing.T) {
	holds, releases := 0, 0
	old := awakeHold
	awakeHold = func(bool) (func(), error) {
		holds++
		return func() { releases++ }, nil
	}
	defer func() { awakeHold = old }()
	g := &sleepGuard{c: &ctx{err: &bytes.Buffer{}}}
	g.update(true)
	g.update(true)
	if holds != 1 {
		t.Errorf("連續 true 只該 Hold 一次: %d", holds)
	}
	g.update(false)
	g.update(false)
	if releases != 1 {
		t.Errorf("release 次數: %d", releases)
	}
	g.update(true)
	g.close()
	if holds != 2 || releases != 2 {
		t.Errorf("holds=%d releases=%d", holds, releases)
	}
}

func TestSleepGuard不支援只警告一次(t *testing.T) {
	calls := 0
	old := awakeHold
	awakeHold = func(bool) (func(), error) { calls++; return nil, awake.ErrUnsupported }
	defer func() { awakeHold = old }()
	var errb bytes.Buffer
	g := &sleepGuard{c: &ctx{err: &errb}}
	g.update(true)
	g.update(true)
	g.update(true)
	if calls != 1 || strings.Count(errb.String(), "⚠") != 1 {
		t.Errorf("calls=%d err=%q", calls, errb.String())
	}
}

func TestDoctor列出背景服務(t *testing.T) {
	newCompany(t)
	out, _, _ := run(t, "", "doctor")
	if !strings.Contains(out, "背景服務") {
		t.Errorf("doctor 沒有背景服務一行: %s", out)
	}
}
