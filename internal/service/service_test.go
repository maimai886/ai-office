package service

import (
	"errors"
	"runtime"
	"strings"
	"testing"
	"time"
)

func spec(company string) Spec {
	return Spec{Exe: "/opt/my apps/office", Company: company, LogFile: company + "/log/service.log"}
}

func TestDarwin的plist內容(t *testing.T) {
	files := Files("darwin", spec("/srv/demo/my company"), "/srv/demo")
	if len(files) != 1 {
		t.Fatalf("應只有一個檔案: %v", files)
	}
	for path, body := range files {
		if path != "/srv/demo/Library/LaunchAgents/com.ai-office.run.plist" {
			t.Errorf("路徑錯: %s", path)
		}
		for _, want := range []string{
			"<string>/opt/my apps/office</string>",
			"<string>run</string>",
			"<key>OFFICE_HOME</key>",
			"<string>/srv/demo/my company</string>",
			"<key>KeepAlive</key>",
			"<key>RunAtLoad</key>",
			"<key>StandardOutPath</key>",
		} {
			if !strings.Contains(body, want) {
				t.Errorf("plist 缺少 %q\n%s", want, body)
			}
		}
	}
}

func TestPlist跳脫XML符號(t *testing.T) {
	s := spec("/tmp/a&b<c>")
	for _, body := range Files("darwin", s, "/h") {
		if !strings.Contains(body, "a&amp;b&lt;c&gt;") {
			t.Errorf("沒跳脫:\n%s", body)
		}
	}
}

func TestLinux的unit內容含空格路徑(t *testing.T) {
	files := Files("linux", spec("/srv/demo/my company"), "/srv/demo")
	body, ok := files["/srv/demo/.config/systemd/user/ai-office.service"]
	if !ok {
		t.Fatalf("路徑錯: %v", files)
	}
	for _, want := range []string{
		`ExecStart="/opt/my apps/office" run`,
		`Environment="OFFICE_HOME=/srv/demo/my company"`,
		"WantedBy=default.target",
		"Restart=on-failure",
		"StandardOutput=append:/srv/demo/my company/log/service.log",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("unit 缺少 %q\n%s", want, body)
		}
	}
}

func TestWindows不寫檔(t *testing.T) {
	if f := Files("windows", spec(`C:\co`), `C:\Users\a`); len(f) != 0 {
		t.Errorf("應為空: %v", f)
	}
}

func TestWindows安裝指令(t *testing.T) {
	s := Spec{Exe: `C:\Program Files\office.exe`, Company: `C:\My Company`}
	cmds := InstallCommands("windows", s, 0)
	if len(cmds) != 2 {
		t.Fatalf("指令數: %v", cmds)
	}
	first := strings.Join(cmds[0], "\x00")
	if cmds[0][0] != "schtasks" || cmds[0][1] != "/Create" {
		t.Errorf("第一個應是 schtasks /Create: %v", cmds[0])
	}
	if !strings.Contains(first, "ONLOGON") || !strings.Contains(first, "AIOffice") {
		t.Errorf("缺 ONLOGON 或工作名: %v", cmds[0])
	}
	want := `"C:\Program Files\office.exe" run --service --no-console --home "C:\My Company"`
	found := false
	for i, a := range cmds[0] {
		if a == "/TR" && cmds[0][i+1] == want {
			found = true
		}
	}
	if !found {
		t.Errorf("/TR 應為 %s，實際 %v", want, cmds[0])
	}
	if cmds[1][0] != "schtasks" || cmds[1][1] != "/Run" {
		t.Errorf("第二個應是 /Run: %v", cmds[1])
	}
}

func TestWindows移除指令(t *testing.T) {
	cmds := UninstallCommands("windows", spec(`C:\co`), 0)
	if len(cmds) != 2 || cmds[0][1] != "/End" || cmds[1][1] != "/Delete" {
		t.Errorf("移除指令錯: %v", cmds)
	}
}

func TestDarwin與Linux指令(t *testing.T) {
	d := InstallCommands("darwin", spec("/c"), 501)
	if len(d) != 1 || d[0][0] != "launchctl" || d[0][1] != "bootstrap" || d[0][2] != "gui/501" {
		t.Errorf("darwin 安裝: %v", d)
	}
	u := UninstallCommands("darwin", spec("/c"), 501)
	if len(u) != 1 || u[0][1] != "bootout" || u[0][2] != "gui/501/com.ai-office.run" {
		t.Errorf("darwin 移除: %v", u)
	}
	l := InstallCommands("linux", spec("/c"), 1000)
	if len(l) != 2 || l[0][2] != "daemon-reload" || l[1][3] != "--now" {
		t.Errorf("linux 安裝: %v", l)
	}
}

// fakeEnv 把指令執行、等待、家目錄都換成假的。
func fakeEnv(t *testing.T, fail func(argv []string, n int) error) (cmds *[][]string, sleeps *int) {
	t.Helper()
	oldRun, oldSleep, oldHome := runCmd, sleep, userHome
	home := t.TempDir()
	var got [][]string
	n := 0
	sl := 0
	runCmd = func(argv []string) error {
		got = append(got, argv)
		n++
		if fail != nil {
			return fail(argv, n)
		}
		return nil
	}
	sleep = func(time.Duration) { sl++ }
	userHome = func() (string, error) { return home, nil }
	t.Cleanup(func() { runCmd, sleep, userHome = oldRun, oldSleep, oldHome })
	return &got, &sl
}

func TestDarwin安裝bootstrap失敗兩次後成功(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("只在 darwin 跑")
	}
	boots := 0
	_, sleeps := fakeEnv(t, func(a []string, _ int) error {
		if a[1] == "bootstrap" {
			boots++
			if boots <= 2 {
				return errors.New("Input/output error 5")
			}
		}
		return nil
	})
	if err := Install(spec(t.TempDir())); err != nil {
		t.Fatal(err)
	}
	if boots != 3 || *sleeps != 2 {
		t.Errorf("boots=%d sleeps=%d", boots, *sleeps)
	}
}

func TestDarwin安裝bootstrap一直失敗最多五次(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("只在 darwin 跑")
	}
	boots := 0
	fakeEnv(t, func(a []string, _ int) error {
		if a[1] == "bootstrap" {
			boots++
			return errors.New("Input/output error 5")
		}
		return nil
	})
	if err := Install(spec(t.TempDir())); err == nil || boots != 5 {
		t.Errorf("err=%v boots=%d", err, boots)
	}
}

func TestLinux安裝最後restart(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("只在 linux 跑")
	}
	cmds, _ := fakeEnv(t, nil)
	if err := Install(spec(t.TempDir())); err != nil {
		t.Fatal(err)
	}
	last := (*cmds)[len(*cmds)-1]
	if last[2] != "restart" {
		t.Errorf("最後一個應是 restart: %v", last)
	}
}

func TestUninstall沒載入視為成功(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip()
	}
	fakeEnv(t, func([]string, int) error { return errors.New("Could not find service") })
	if err := Uninstall(spec(t.TempDir())); err != nil {
		t.Errorf("not found 應視為成功: %v", err)
	}
}

func TestUninstall真錯誤要回報(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip()
	}
	fakeEnv(t, func([]string, int) error { return errors.New("permission denied") })
	if err := Uninstall(spec(t.TempDir())); err == nil {
		t.Error("真錯誤應回傳")
	}
}

func TestUnit跳脫百分號與錢字號(t *testing.T) {
	s := Spec{Exe: "/opt/a$b/office", Company: "/srv/50%/co $x", LogFile: "/srv/50%/co $x/log/service.log"}
	for _, body := range Files("linux", s, "/h") {
		for _, want := range []string{
			`ExecStart="/opt/a$$b/office" run`,
			`Environment="OFFICE_HOME=/srv/50%%/co $x"`,
			"WorkingDirectory=/srv/50%%/co $x\n",
			"StandardOutput=append:/srv/50%%/co $x/log/service.log\n",
		} {
			if !strings.Contains(body, want) {
				t.Errorf("缺少 %q\n%s", want, body)
			}
		}
	}
}

func TestPlist帶PATH與服務旗標與重啟間隔(t *testing.T) {
	s := spec("/c")
	s.Path = "/opt/homebrew/bin:/opt/me/.local/bin:/usr/bin&x"
	for _, body := range Files("darwin", s, "/h") {
		for _, want := range []string{
			"<key>PATH</key>\n\t\t<string>/opt/homebrew/bin:/opt/me/.local/bin:/usr/bin&amp;x</string>",
			"<string>run</string>\n\t\t<string>--service</string>",
			"<key>ThrottleInterval</key>\n\t<integer>30</integer>",
		} {
			if !strings.Contains(body, want) {
				t.Errorf("plist 缺少 %q\n%s", want, body)
			}
		}
	}
}

func TestPlist沒有PATH就不寫(t *testing.T) {
	for _, body := range Files("darwin", spec("/c"), "/h") {
		if strings.Contains(body, "<key>PATH</key>") {
			t.Errorf("Path 空時不該寫 PATH:\n%s", body)
		}
	}
}

func TestUnit帶PATH與服務旗標與重啟設定(t *testing.T) {
	s := spec("/c")
	s.Path = `/opt/50%/bin:/opt/me/$HOME/bin:/x"y\z`
	for _, body := range Files("linux", s, "/h") {
		for _, want := range []string{
			`Environment="PATH=/opt/50%%/bin:/opt/me/$HOME/bin:/x\"y\\z"`,
			`ExecStart="/opt/my apps/office" run --service` + "\n",
			"RestartSec=10\n",
		} {
			if !strings.Contains(body, want) {
				t.Errorf("unit 缺少 %q\n%s", want, body)
			}
		}
		unitPart := body[:strings.Index(body, "[Service]")]
		if !strings.Contains(unitPart, "StartLimitIntervalSec=0\n") {
			t.Errorf("[Unit] 段應有 StartLimitIntervalSec=0\n%s", body)
		}
	}
}
