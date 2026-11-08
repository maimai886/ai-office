// Package company 是工作區：設定、任務清單、成員名單、紀錄都在這裡。
package company

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/maimai886/ai-office/internal/config"
)

const ConfigFile = "office.json"

type Company struct {
	Dir string
	Cfg *config.Config
}

func Open(dir string) (*Company, error) {
	abs, err := filepath.Abs(config.Expand(dir))
	if err != nil {
		return nil, err
	}
	cfg, err := config.Load(filepath.Join(abs, ConfigFile))
	if err != nil {
		return nil, fmt.Errorf("%s 不是工作區（找不到 %s）。請先執行 office init", abs, ConfigFile)
	}
	return &Company{Dir: abs, Cfg: cfg}, nil
}

// DefaultDir 是沒指定時的工作區。
func DefaultDir() string { return config.Expand("~/ai-company") }

// Find 依序找：環境變數 OFFICE_HOME、目前資料夾往上、~/ai-company。
func Find() (*Company, error) {
	if d := os.Getenv("OFFICE_HOME"); d != "" {
		return Open(d)
	}
	if wd, err := os.Getwd(); err == nil {
		for d := wd; ; d = filepath.Dir(d) {
			if _, err := os.Stat(filepath.Join(d, ConfigFile)); err == nil {
				return Open(d)
			}
			if filepath.Dir(d) == d {
				break
			}
		}
	}
	return Open(DefaultDir())
}

func (c *Company) Board() string     { return filepath.Join(c.Dir, "board") }
func (c *Company) Chat() string      { return filepath.Join(c.Dir, "chat") }
func (c *Company) Log() string       { return filepath.Join(c.Dir, "log") }
func (c *Company) Runs() string      { return filepath.Join(c.Dir, "log", "runs") }
func (c *Company) Schedules() string { return filepath.Join(c.Dir, "schedules.json") }
func (c *Company) SaveConfig() error { return c.Cfg.Save(filepath.Join(c.Dir, ConfigFile)) }

// Reload 重新讀設定，網頁或指令改了設定後排程器能馬上用到。
func (c *Company) Reload() error {
	cfg, err := config.Load(filepath.Join(c.Dir, ConfigFile))
	if err != nil {
		return err
	}
	c.Cfg = cfg
	return nil
}

func (c *Company) Rules() string {
	data, _ := os.ReadFile(filepath.Join(c.Dir, "rules.md"))
	return string(data)
}

// ProjectDir 回傳專案資料夾；沒有專案的任務在工作區執行。
func (c *Company) ProjectDir(name string) (string, error) {
	if name == "" {
		return c.Dir, nil
	}
	p, ok := c.Cfg.Project(name)
	if !ok {
		return "", fmt.Errorf("專案 %s 尚未登記", name)
	}
	dir := config.Expand(p.Path)
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		return "", fmt.Errorf("找不到專案資料夾 %s", p.Path)
	}
	return dir, nil
}

// Lock 確保一間公司同時只有一個排程器在跑。
// ErrRunning 表示已經有另一個排程器拿著這個工作區。
var ErrRunning = errors.New("排程器已在執行中")

func Lock(dir string) (func(), error) {
	path := filepath.Join(dir, ".office.lock")
	if data, err := os.ReadFile(path); err == nil {
		pid, _ := strconv.Atoi(strings.TrimSpace(string(data)))
		if pid > 0 && pid != os.Getpid() && processAlive(pid) {
			return nil, fmt.Errorf("%w（PID %d）", ErrRunning, pid)
		}
	}
	if err := os.WriteFile(path, []byte(strconv.Itoa(os.Getpid())), 0o644); err != nil {
		return nil, err
	}
	return func() { os.Remove(path) }, nil
}

// ErrNoCompany 給指令判斷要不要提示 office init。
var ErrNoCompany = errors.New("找不到工作區")
