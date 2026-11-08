// Package service 把 office run 裝成開機自動啟動的背景服務。
package service

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

const (
	darwinLabel = "com.ai-office.run"
	linuxUnit   = "ai-office.service"
	winTask     = "AIOffice"
)

// InstalledHint 是安裝成功後給使用者的提醒，指令列和網頁共用。
const InstalledHint = "如果現在有 office run 在跑，關掉它，背景服務就會接手"

type Spec struct {
	Exe     string // office 執行檔絕對路徑
	Company string // 公司資料夾
	LogFile string // 公司資料夾/log/service.log
	Path    string // 安裝當下的 PATH，背景服務才找得到 claude 等指令
}

func xmlEscape(s string) string {
	var b bytes.Buffer
	xml.EscapeText(&b, []byte(s))
	return b.String()
}

// systemdQuote 把一段文字包成 systemd 認得的雙引號字串，反斜線、雙引號、百分號都要跳脫。
func systemdQuote(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `"`, `\"`)
	s = strings.ReplaceAll(s, `%`, `%%`)
	return `"` + s + `"`
}

func plistPath(home string) string {
	return filepath.Join(home, "Library", "LaunchAgents", darwinLabel+".plist")
}

func unitPath(home string) string {
	return filepath.Join(home, ".config", "systemd", "user", linuxUnit)
}

// Files 回傳要寫的檔案路徑與內容，Windows 不用寫檔所以回空 map。
func Files(goos string, s Spec, home string) map[string]string {
	switch goos {
	case "darwin":
		return map[string]string{plistPath(home): plist(s)}
	case "linux":
		return map[string]string{unitPath(home): unit(s)}
	}
	return map[string]string{}
}

func plist(s Spec) string {
	e := xmlEscape
	return `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>Label</key>
	<string>` + darwinLabel + `</string>
	<key>ProgramArguments</key>
	<array>
		<string>` + e(s.Exe) + `</string>
		<string>run</string>
		<string>--service</string>
	</array>
	<key>WorkingDirectory</key>
	<string>` + e(s.Company) + `</string>
	<key>EnvironmentVariables</key>
	<dict>
		<key>OFFICE_HOME</key>
		<string>` + e(s.Company) + `</string>` + plistEnvPath(s.Path) + `
	</dict>
	<key>RunAtLoad</key>
	<true/>
	<key>KeepAlive</key>
	<true/>
	<key>ThrottleInterval</key>
	<integer>30</integer>
	<key>StandardOutPath</key>
	<string>` + e(s.LogFile) + `</string>
	<key>StandardErrorPath</key>
	<string>` + e(s.LogFile) + `</string>
</dict>
</plist>
`
}

// plistEnvPath 產生 plist 裡的 PATH 設定，沒有 PATH 就不寫。
func plistEnvPath(p string) string {
	if p == "" {
		return ""
	}
	return "\n\t\t<key>PATH</key>\n\t\t<string>" + xmlEscape(p) + "</string>"
}

func pct(s string) string { return strings.ReplaceAll(s, "%", "%%") }

func unit(s Spec) string {
	return `[Unit]
Description=AI Office 排程器
StartLimitIntervalSec=0

[Service]
ExecStart=` + systemdQuote(strings.ReplaceAll(s.Exe, `$`, `$$`)) + ` run --service
WorkingDirectory=` + pct(s.Company) + `
Environment=` + systemdQuote("OFFICE_HOME="+s.Company) + unitPathEnv(s.Path) + `
Restart=on-failure
RestartSec=10
StandardOutput=append:` + pct(s.LogFile) + `
StandardError=append:` + pct(s.LogFile) + `

[Install]
WantedBy=default.target
`
}

// unitPathEnv 產生 unit 裡的 PATH 設定。Environment 不展開錢字號，所以不用跳脫錢字號。
func unitPathEnv(p string) string {
	if p == "" {
		return ""
	}
	return "\nEnvironment=" + systemdQuote("PATH="+p)
}

func winTR(s Spec) string {
	return `"` + s.Exe + `" run --service --no-console --home "` + s.Company + `"`
}

// InstallCommands 回傳安裝要執行的指令，每個是 argv。
func InstallCommands(goos string, s Spec, uid int) [][]string {
	switch goos {
	case "darwin":
		home, _ := userHome()
		return [][]string{{"launchctl", "bootstrap", "gui/" + strconv.Itoa(uid), plistPath(home)}}
	case "linux":
		return [][]string{
			{"systemctl", "--user", "daemon-reload"},
			{"systemctl", "--user", "enable", "--now", linuxUnit},
		}
	case "windows":
		return [][]string{
			{"schtasks", "/Create", "/F", "/SC", "ONLOGON", "/TN", winTask, "/TR", winTR(s), "/RL", "LIMITED"},
			{"schtasks", "/Run", "/TN", winTask},
		}
	}
	return nil
}

// UninstallCommands 回傳移除要執行的指令。
func UninstallCommands(goos string, s Spec, uid int) [][]string {
	switch goos {
	case "darwin":
		return [][]string{{"launchctl", "bootout", "gui/" + strconv.Itoa(uid) + "/" + darwinLabel}}
	case "linux":
		return [][]string{
			{"systemctl", "--user", "disable", "--now", linuxUnit},
			{"systemctl", "--user", "daemon-reload"},
		}
	case "windows":
		return [][]string{
			{"schtasks", "/End", "/TN", winTask},
			{"schtasks", "/Delete", "/F", "/TN", winTask},
		}
	}
	return nil
}

func supported() error {
	switch runtime.GOOS {
	case "darwin", "linux", "windows":
		return nil
	}
	return fmt.Errorf("這個系統（%s）不支援背景服務", runtime.GOOS)
}

// 下面三個變數測試時換掉，不真的跑指令、不真的等。
var (
	runCmd   = realRunCmd
	sleep    = time.Sleep
	userHome = os.UserHomeDir
)

func realRunCmd(argv []string) error {
	out, err := exec.Command(argv[0], argv[1:]...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("%s 失敗：%v\n%s", strings.Join(argv, " "), err, strings.TrimSpace(string(out)))
	}
	return nil
}

// Install 寫服務檔並啟動。
func Install(s Spec) error {
	if err := supported(); err != nil {
		return err
	}
	home, err := userHome()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(s.LogFile), 0o755); err != nil {
		return err
	}
	for path, body := range Files(runtime.GOOS, s, home) {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			return err
		}
	}
	if runtime.GOOS == "darwin" {
		// 已載入的舊版先卸掉，bootstrap 才不會報錯。
		for _, c := range UninstallCommands("darwin", s, os.Getuid()) {
			runCmd(c)
		}
	}
	for _, c := range InstallCommands(runtime.GOOS, s, os.Getuid()) {
		// bootout 回來時工作可能還沒卸完，bootstrap 要重試。
		tries := 1
		if runtime.GOOS == "darwin" {
			tries = 5
		}
		var err error
		for i := 0; i < tries; i++ {
			if i > 0 {
				sleep(500 * time.Millisecond)
			}
			if err = runCmd(c); err == nil {
				break
			}
		}
		if err != nil {
			return err
		}
	}
	if runtime.GOOS == "linux" {
		// 重裝時 enable --now 不會重啟已在跑的服務，補一次 restart 套用新設定。
		return runCmd([]string{"systemctl", "--user", "restart", linuxUnit})
	}
	return nil
}

// notLoaded 判斷錯誤是不是「本來就沒裝或沒在跑」，這種情況移除視為成功。
func notLoaded(err error) bool {
	m := strings.ToLower(err.Error())
	for _, k := range []string{"could not find", "not found", "not loaded", "no such", "does not exist", "cannot find", "not exist", "找不到", "不存在", "no process"} {
		if strings.Contains(m, k) {
			return true
		}
	}
	return false
}

// Uninstall 停止服務並刪除服務檔。
func Uninstall(s Spec) error {
	if err := supported(); err != nil {
		return err
	}
	home, err := userHome()
	if err != nil {
		return err
	}
	var cmdErr error
	for _, c := range UninstallCommands(runtime.GOOS, s, os.Getuid()) {
		if err := runCmd(c); err != nil && !notLoaded(err) && cmdErr == nil {
			cmdErr = err
		}
	}
	for path := range Files(runtime.GOOS, s, home) {
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	if runtime.GOOS == "linux" {
		runCmd([]string{"systemctl", "--user", "daemon-reload"})
	}
	return cmdErr
}

// Status 只讀不改：回傳有沒有安裝、有沒有在跑，以及一行說明。
func Status(s Spec) (installed, running bool, detail string) {
	home, _ := userHome()
	switch runtime.GOOS {
	case "darwin":
		if _, err := os.Stat(plistPath(home)); err != nil {
			return false, false, "沒安裝（office service install）"
		}
		out, err := exec.Command("launchctl", "print", "gui/"+strconv.Itoa(os.Getuid())+"/"+darwinLabel).CombinedOutput()
		if err == nil && strings.Contains(string(out), "state = running") {
			return true, true, "執行中"
		}
		return true, false, "已安裝但沒在執行"
	case "linux":
		if _, err := os.Stat(unitPath(home)); err != nil {
			return false, false, "沒安裝（office service install）"
		}
		out, _ := exec.Command("systemctl", "--user", "is-active", linuxUnit).Output()
		if strings.TrimSpace(string(out)) == "active" {
			return true, true, "執行中"
		}
		return true, false, "已安裝但沒在執行"
	case "windows":
		out, err := exec.Command("schtasks", "/Query", "/TN", winTask).CombinedOutput()
		if err != nil {
			return false, false, "沒安裝（office service install）"
		}
		if strings.Contains(string(out), "Running") || strings.Contains(string(out), "執行中") {
			return true, true, "執行中"
		}
		return true, false, "已安裝但沒在執行"
	}
	return false, false, "這個系統不支援背景服務"
}
