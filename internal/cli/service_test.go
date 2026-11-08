package cli

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/maimai886/ai-office/internal/awake"
	"github.com/maimai886/ai-office/internal/company"
	"github.com/maimai886/ai-office/internal/service"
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

func TestServiceSpec帶入目前的PATH(t *testing.T) {
	t.Setenv("PATH", "/opt/homebrew/bin:/usr/bin")
	spec, err := serviceSpec(&company.Company{Dir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	if spec.Path != "/opt/homebrew/bin:/usr/bin" {
		t.Errorf("Path=%q", spec.Path)
	}
}

func TestRun服務模式等鎖釋放後接手(t *testing.T) {
	dir := newCompany(t)
	lock := filepath.Join(dir, ".office.lock")
	os.WriteFile(lock, []byte(strconv.Itoa(os.Getppid())), 0o644)
	oldRetry := LockRetryEvery
	LockRetryEvery = 50 * time.Millisecond
	defer func() { LockRetryEvery = oldRetry }()
	TickEvery = 50 * time.Millisecond
	ctx, cancel := context.WithCancel(context.Background())
	baseContext = func() context.Context { return ctx }
	defer func() { baseContext = context.Background; TickEvery = 2 * time.Second }()
	finished := make(chan int)
	go func() {
		_, _, code := run(t, "", "run", "--service", "--no-web")
		finished <- code
	}()
	logFile := filepath.Join(dir, "log", "service.log")
	readLog := func() string { b, _ := os.ReadFile(logFile); return string(b) }
	waitFor(t, "服務模式開始等鎖", func() bool { return strings.Contains(readLog(), "等它結束") })
	time.Sleep(150 * time.Millisecond)
	if strings.Count(readLog(), "等它結束") != 1 {
		t.Errorf("等待時只該印一行: %q", readLog())
	}
	os.Remove(lock)
	waitFor(t, "取得鎖", func() bool { return strings.Contains(readLog(), "背景服務開始執行") })
	waitFor(t, "排程器啟動", func() bool { return strings.Contains(readLog(), "排程器已啟動") })
	cancel()
	if code := <-finished; code != 0 {
		t.Errorf("code=%d log=%q", code, readLog())
	}
}

func TestRun服務模式等鎖時可以停止(t *testing.T) {
	dir := newCompany(t)
	os.WriteFile(filepath.Join(dir, ".office.lock"), []byte(strconv.Itoa(os.Getppid())), 0o644)
	ctx, cancel := context.WithCancel(context.Background())
	baseContext = func() context.Context { return ctx }
	defer func() { baseContext = context.Background }()
	finished := make(chan int)
	go func() {
		_, _, code := run(t, "", "run", "--service", "--no-web")
		finished <- code
	}()
	time.Sleep(100 * time.Millisecond)
	cancel()
	select {
	case code := <-finished:
		if code != 0 {
			t.Errorf("code=%d", code)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("取消後應該結束")
	}
}

func TestRun前景模式拿不到鎖立刻失敗(t *testing.T) {
	dir := newCompany(t)
	os.WriteFile(filepath.Join(dir, ".office.lock"), []byte(strconv.Itoa(os.Getppid())), 0o644)
	_, e, code := run(t, "", "run", "--no-web")
	if code == 0 || !strings.Contains(e, "已在執行中") {
		t.Errorf("code=%d err=%q", code, e)
	}
}

func TestRotateServiceLog超過上限改名(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "service.log")
	os.WriteFile(p+".1", []byte("舊的"), 0o644)
	os.WriteFile(p, make([]byte, 101), 0o644)
	rotateServiceLog(p, 100)
	if _, err := os.Stat(p); !os.IsNotExist(err) {
		t.Errorf("原檔應改名: %v", err)
	}
	if fi, err := os.Stat(p + ".1"); err != nil || fi.Size() != 101 {
		t.Errorf(".1 應是剛才的大檔: %v", err)
	}
	os.WriteFile(p, make([]byte, 100), 0o644)
	rotateServiceLog(p, 100)
	if fi, err := os.Stat(p); err != nil || fi.Size() != 100 {
		t.Errorf("沒超過上限不動: %v", err)
	}
}

func TestServiceInstall完成後提示關掉前景run(t *testing.T) {
	newCompany(t)
	old := serviceInstall
	serviceInstall = func(service.Spec) error { return nil }
	defer func() { serviceInstall = old }()
	out, _, code := run(t, "", "service", "install")
	if code != 0 || !strings.Contains(out, "如果現在有 office run 在跑，關掉它，背景服務就會接手") {
		t.Errorf("code=%d out=%q", code, out)
	}
}
