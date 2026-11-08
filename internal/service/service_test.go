package service

import (
	"strings"
	"testing"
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
	want := `"C:\Program Files\office.exe" run --no-console --home "C:\My Company"`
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
