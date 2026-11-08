package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"

	"github.com/maimai886/ai-office/internal/company"
	"github.com/maimai886/ai-office/internal/service"
)

func serviceSpec(co *company.Company) (service.Spec, error) {
	exe, err := os.Executable()
	if err != nil {
		return service.Spec{}, err
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	return service.Spec{Exe: exe, Company: co.Dir, LogFile: filepath.Join(co.Log(), "service.log"), Path: os.Getenv("PATH")}, nil
}

// serviceInstall 測試時換成假的，不真的安裝服務。
var serviceInstall = service.Install

func cmdService(c *ctx, co *company.Company, args []string) error {
	if len(args) == 0 {
		return usageError{"用法：office service install|uninstall|status"}
	}
	spec, err := serviceSpec(co)
	if err != nil {
		return err
	}
	switch args[0] {
	case "install":
		if err := serviceInstall(spec); err != nil {
			return err
		}
		c.printf("背景服務已安裝並啟動，登入後會自動執行。紀錄：%s\n", spec.LogFile)
		c.printf("%s。\n", service.InstalledHint)
		if runtime.GOOS == "linux" {
			c.printf("想在沒登入時也執行，請另外執行：loginctl enable-linger $USER\n")
		}
	case "uninstall":
		if err := service.Uninstall(spec); err != nil {
			return err
		}
		c.printf("背景服務已移除。\n")
	case "status":
		installed, running, detail := service.Status(spec)
		c.printf("背景服務：%s\n", detail)
		if installed && !running {
			c.printf("查看紀錄：%s\n", spec.LogFile)
		}
	default:
		return usageError{fmt.Sprintf("未知的子指令：%s。用法：office service install|uninstall|status", args[0])}
	}
	return nil
}
