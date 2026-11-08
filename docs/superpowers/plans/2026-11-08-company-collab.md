# 員工交流、工作日誌、定時任務、Telegram、Windows 支援 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 讓 AI 辦公室的員工能互相發問與聊天、留下完整工作日誌、照時間自動開工、讓老闆用 Telegram 遠端管理，並且三個平台（macOS、Linux、Windows）都能用，所有設定都能在網頁改。

**Architecture:** 所有「叫醒 AI」都變成任務檔，經過現有調度器（`internal/runner`），受 `max_parallel` 限制。聊天、日誌、排程、Telegram 各自是一個獨立套件，只透過公司資料夾裡的純文字檔和少數函式介面溝通。平台相關的程式碼用 build tag 分檔。

**Tech Stack:** Go 1.22、標準函式庫、`golang.org/x/sys`（只給 Windows 用）、three.js（現有網頁）、GitHub Actions。

**Spec:** `docs/superpowers/specs/2026-11-08-company-collab-design.md`

## Global Constraints

- Go 1.22；除了 `golang.org/x/sys` 不加任何第三方套件（Telegram、cron 都自己寫）。
- 不准用 git worktree。直接在 repo 資料夾工作。
- 測試不能呼叫真的 AI；一律用 `testdata/fakeengine`（Task 2 產生）。
- 所有面向使用者的文字用繁體中文；程式註解不用括號補充，直接白話寫。
- 會修改設定的 HTTP API 都要先過 `sameOrigin(r)`；網頁只聽 `127.0.0.1`。
- 新設定一律登記在 `config.Settings`，網頁表單自動產生。
- 預設值：`chat_thread_max=5`、`chat_daily_max=30`、`ask_max=3`、`log_days=30`、`telegram_daily="09:00"`、`prevent_sleep=true`；聊天回覆任務逾時 5 分鐘、問題任務逾時 10 分鐘。
- 每個 Task 結束前跑 `go vet ./...`、`go test ./...`，再跑 `GOOS=windows GOARCH=amd64 go build ./...`（Task 1 之後）。
- 埠號只用 8790（測試用 `httptest`，不佔埠）。
- commit 訊息結尾加 `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>`，只 commit 不 push。

## 檔案結構

| 檔案 | 責任 |
|---|---|
| `internal/engine/proc_windows.go` | Windows：子程序放進 Job Object，可整組停止 |
| `internal/company/alive_unix.go`、`alive_windows.go` | `processAlive(pid)` |
| `internal/cli/signal_unix.go`、`signal_windows.go` | `stopSignals()` |
| `testdata/fakeengine/main.go` | 跨平台假 AI，照環境變數劇本輸出 |
| `install.ps1`、`.github/workflows/test.yml` | Windows 安裝、三平台測試 |
| `internal/chat/chat.go` | 聊天室讀寫、thread 計數、@ 解析 |
| `internal/report/report.go` | 加 ASK 區塊、`asking` 結果、`ParseChat` |
| `internal/board/board.go` | 加 `Kind`、`ChatMsg`、`Session`、`Asks`、`Waiting` 狀態 |
| `internal/config/config.go`、`settings.go` | 新設定欄位、`Engine.SessionArgs/ResumeArgs` |
| `internal/handoff/handoff.go` | `asking` 的純函式處理 |
| `internal/engine/prompt.go` | 從 `engine.go` 拆出 BuildPrompt，加 `BuildChatPrompt`、`BuildQuestionPrompt`、`BuildResumePrompt` |
| `internal/runner/chat.go` | 調度器的聊天派工、系統訊息、上限 |
| `internal/journal/journal.go` | 日誌檔寫入、查詢、清理 |
| `internal/schedule/cron.go`、`store.go` | cron 解析、排程檔、到點判斷 |
| `internal/telegram/api.go`、`bot.go` | Telegram HTTP、綁定、指令、推送 |
| `internal/secrets/secrets.go` | `secrets.json` 讀寫與 `.gitignore` |
| `internal/service/service.go` + 三個平台檔 | 背景服務檔案產生與安裝 |
| `internal/awake/awake_*.go` | 防睡眠 |
| `internal/cli/chat.go`、`log.go`、`schedule.go`、`telegram.go`、`service.go` | 新指令 |
| `internal/web/api_*.go` | 新 API，一個主題一個檔 |
| `assets/web/index.html` | 設定面板、定時任務頁、聊天分頁、日誌檢視 |

---

## 第一階段：Windows 支援

### Task 1: 平台相關程式碼分檔

**Files:**
- Create: `internal/engine/proc_windows.go`、`internal/company/alive_unix.go`、`internal/company/alive_windows.go`、`internal/cli/signal_unix.go`、`internal/cli/signal_windows.go`
- Modify: `internal/company/company.go:97`、`internal/cli/run.go:12,36`、`go.mod`
- Test: `internal/company/alive_test.go`

**Interfaces:**
- Produces: `company.processAlive(pid int) bool`、`cli.stopSignals() []os.Signal`、`engine.setGroup(cmd *exec.Cmd)` 與 `cmd.Cancel` 在兩平台都可用

- [ ] **Step 1: 寫失敗測試**

```go
// internal/company/alive_test.go
package company

import ("os"; "testing")

func TestProcessAlive(t *testing.T) {
	if !processAlive(os.Getpid()) {
		t.Fatal("自己的程序應該活著")
	}
	if processAlive(0x7ffffff0) {
		t.Fatal("不存在的 pid 不該算活著")
	}
}
```

- [ ] **Step 2: 跑測試看到失敗**：`go test ./internal/company -run TestProcessAlive`，預期 `undefined: processAlive`。

- [ ] **Step 3: 實作**

```go
// internal/company/alive_unix.go
//go:build unix
package company

import "syscall"

func processAlive(pid int) bool { return pid > 0 && syscall.Kill(pid, 0) == nil }
```

```go
// internal/company/alive_windows.go
//go:build windows
package company

import "golang.org/x/sys/windows"

const stillActive = 259

func processAlive(pid int) bool {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return false
	}
	defer windows.CloseHandle(h)
	var code uint32
	return windows.GetExitCodeProcess(h, &code) == nil && code == stillActive
}
```

`company.go:97` 改成 `if pid > 0 && pid != os.Getpid() && processAlive(pid) {`，刪掉 `syscall` import。

```go
// internal/cli/signal_unix.go
//go:build unix
package cli

import ("os"; "syscall")

func stopSignals() []os.Signal { return []os.Signal{os.Interrupt, syscall.SIGTERM} }
```

```go
// internal/cli/signal_windows.go
//go:build windows
package cli

import "os"

func stopSignals() []os.Signal { return []os.Signal{os.Interrupt} }
```

`run.go:36` 改成 `signal.NotifyContext(baseContext(), stopSignals()...)`，刪 `syscall` import。

```go
// internal/engine/proc_windows.go
//go:build windows
package engine

import (
	"os/exec"
	"unsafe"

	"golang.org/x/sys/windows"
)

// setGroup 在 Windows 不用事先設定，真正的綁定在 afterStart。
func setGroup(cmd *exec.Cmd) {}

// afterStart 把剛啟動的子程序放進 Job，停止時關掉 Job，整組程序一起結束。
func afterStart(cmd *exec.Cmd) {
	h, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return
	}
	info := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{}
	info.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	windows.SetInformationJobObject(h, windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info)))
	p, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, uint32(cmd.Process.Pid))
	if err != nil {
		windows.CloseHandle(h)
		return
	}
	windows.AssignProcessToJobObject(h, p)
	windows.CloseHandle(p)
	cmd.Cancel = func() error { return windows.CloseHandle(h) }
}
```

`proc_unix.go` 加一個空的 `func afterStart(cmd *exec.Cmd) {}`。`engine.go` 的 `Run` 改成 `cmd.Start()` → `afterStart(cmd)` → `cmd.Wait()`（`cmd.Start` 失敗時直接回錯誤）。`cmd.Cancel` 在 `Start` 之後才指定是允許的，因為 `exec.CommandContext` 只在 ctx 結束時呼叫它。

`go get golang.org/x/sys@latest` 並 `go mod tidy`。

- [ ] **Step 4: 驗證**：`go test ./...` 全過；`GOOS=windows GOARCH=amd64 go build ./...` 與 `GOOS=windows GOARCH=arm64 go build ./...` 成功；`GOOS=linux go build ./...` 成功。

- [ ] **Step 5: Commit**：`git add -A && git commit -m "feat: Windows 也能編譯：程序控制、鎖檔檢查、停止訊號分平台"`

### Task 2: Go 寫的假引擎與 Windows 的 prompt 傳法

**Files:**
- Create: `testdata/fakeengine/main.go`、`internal/testutil/fakeengine.go`
- Delete: `testdata/fake-engine.sh`
- Modify: `internal/runner/runner_test.go`、`internal/cli/e2e_test.go`、`internal/engine/engine_test.go`（所有用到 `fake-engine.sh` 或 `/bin/sh` 的地方）、`internal/config/config.go`（`DefaultEngines`）、`internal/cli/doctor.go`

**Interfaces:**
- Produces: `testutil.FakeEngine(t *testing.T) string` 回傳編好的假引擎執行檔路徑（每個測試程序只編一次，用 `sync.Once`，放在 `os.MkdirTemp`）。
- 假引擎劇本：讀環境變數 `FAKE_DIR`。從 stdin 讀 prompt，找出 prompt 裡第一個 `# 這次的任務 T0001` 或 `# 聊天` 的編號當 key，讀 `$FAKE_DIR/<key>.out`（有 `<key>.<第幾次>.out` 優先）原樣印出；找不到就印一個 `result: done` 的回報。每次呼叫把收到的 argv 與 prompt 追加寫到 `$FAKE_DIR/calls.log`，測試用來驗證有沒有帶 `--resume`。環境變數 `FAKE_SLEEP=秒數` 時先睡，測逾時。

- [ ] **Step 1**：先讀 `testdata/fake-engine.sh`，把它所有行為照搬到 `testdata/fakeengine/main.go`（上面描述是最低要求，不能少原本已有的行為）。
- [ ] **Step 2**：寫 `internal/testutil/fakeengine.go`：

```go
package testutil

import ("os"; "os/exec"; "path/filepath"; "runtime"; "sync"; "testing")

var (once sync.Once; bin string; buildErr error)

func FakeEngine(t *testing.T) string {
	t.Helper()
	once.Do(func() {
		dir, err := os.MkdirTemp("", "fakeengine")
		if err != nil { buildErr = err; return }
		name := "fakeengine"
		if runtime.GOOS == "windows" { name += ".exe" }
		bin = filepath.Join(dir, name)
		_, file, _, _ := runtime.Caller(0)
		src := filepath.Join(filepath.Dir(file), "..", "..", "testdata", "fakeengine")
		out, err := exec.Command("go", "build", "-o", bin, src).CombinedOutput()
		if err != nil { buildErr = &buildFail{string(out)} }
	})
	if buildErr != nil { t.Fatal(buildErr) }
	return bin
}

type buildFail struct{ out string }
func (b *buildFail) Error() string { return "編譯假引擎失敗：" + b.out }
```

- [ ] **Step 3**：把所有測試裡的 `fake-engine.sh` 換成 `testutil.FakeEngine(t)`，`PromptVia: "stdin"`。engine 測試裡用 `/bin/sh -c` 的案例改成呼叫假引擎（arg 送法：假引擎在沒有 stdin 時讀 `os.Args[1]`）。刪掉 `testdata/fake-engine.sh`。
- [ ] **Step 4**：`DefaultEngines()` 在 `runtime.GOOS == "windows"` 時，gemini 改成 `Edit: ["gemini","--approval-mode","auto_edit"]`、`Readonly: ["gemini","--approval-mode","plan"]`、`PromptVia: "stdin"`；cursor 維持 arg。`doctor.go` 在 Windows 上對 `PromptVia == "arg"` 的引擎印 `⚠ <名稱> 在 Windows 用命令列傳 prompt，超過 8000 字會失敗，建議改用其他 AI`。加一個測試 `TestDefaultEnginesWindowsStdin`，用 `if runtime.GOOS != "windows" { t.Skip() }`。
- [ ] **Step 5**：`go test ./...` 全過 → commit `test: 假引擎改用 Go 寫，三個平台都能跑測試`。

### Task 3: Windows 安裝、發布、三平台 CI

**Files:**
- Create: `install.ps1`、`.github/workflows/test.yml`
- Modify: `.goreleaser.yaml`、`README.md`、`docs/manual.md`（安裝段落）

- [ ] **Step 1**：`.goreleaser.yaml` 的 `goos` 加 `windows`；`archives` 加 `format_overrides: [{goos: windows, formats: [zip]}]`。
- [ ] **Step 2**：`install.ps1`：

```powershell
# 安裝 AI Office 的 office 指令（Windows）。
$ErrorActionPreference = "Stop"
$Repo = if ($env:REPO) { $env:REPO } else { "maimai886/ai-office" }
$Dir = if ($env:INSTALL_DIR) { $env:INSTALL_DIR } else { "$env:LOCALAPPDATA\Programs\ai-office" }
$Arch = if ([Environment]::Is64BitOperatingSystem -and $env:PROCESSOR_ARCHITECTURE -eq "ARM64") { "arm64" } else { "amd64" }
$Url = "https://github.com/$Repo/releases/latest/download/office_windows_$Arch.zip"
$Tmp = Join-Path ([IO.Path]::GetTempPath()) ([Guid]::NewGuid())
New-Item -ItemType Directory -Path $Tmp | Out-Null
Write-Host "下載 $Url"
Invoke-WebRequest -Uri $Url -OutFile "$Tmp\office.zip"
Expand-Archive "$Tmp\office.zip" -DestinationPath $Tmp
New-Item -ItemType Directory -Force -Path $Dir | Out-Null
Move-Item -Force "$Tmp\office.exe" "$Dir\office.exe"
Remove-Item -Recurse -Force $Tmp
$Path = [Environment]::GetEnvironmentVariable("Path", "User")
if (($Path -split ";") -notcontains $Dir) {
  [Environment]::SetEnvironmentVariable("Path", "$Path;$Dir", "User")
  Write-Host "已把 $Dir 加進 PATH，請重新開一個終端機視窗"
}
& "$Dir\office.exe" --version
```

- [ ] **Step 3**：`.github/workflows/test.yml`：

```yaml
name: test
on: [push, pull_request]
jobs:
  test:
    strategy:
      fail-fast: false
      matrix:
        os: [macos-latest, ubuntu-latest, windows-latest]
    runs-on: ${{ matrix.os }}
    steps:
      - uses: actions/checkout@v4
      - uses: actions/setup-go@v5
        with:
          go-version: "1.22"
      - run: go vet ./...
      - run: go test ./...
```

- [ ] **Step 4**：README 與 manual 的安裝段落加 Windows：`irm https://raw.githubusercontent.com/maimai886/ai-office/main/install.ps1 | iex`。manual「需要什麼」改成 macOS、Linux 或 Windows 10 以上。
- [ ] **Step 5**：本機驗證四個 GOOS/GOARCH 加 windows/amd64、windows/arm64 都能 `go build`；`opensource_test` 要把 `.ps1`、`.yml` 加進掃描副檔名 → commit `feat: 支援 Windows 安裝與發布，三平台自動測試`。

---

## 第二階段：員工交流

### Task 4: 聊天室套件

**Files:**
- Create: `internal/chat/chat.go`、`internal/chat/chat_test.go`
- Modify: `internal/company/company.go`（加 `func (c *Company) Chat() string { return filepath.Join(c.Dir, "chat") }`）

**Interfaces:**
- Produces:

```go
package chat

type Message struct {
	ID      string `json:"id"`       // YYYYMMDD-NNNN
	TS      string `json:"ts"`       // 2006-01-02 15:04:05
	From    string `json:"from"`     // 角色代號、boss、system
	Text    string `json:"text"`
	ReplyTo string `json:"reply_to,omitempty"`
	Thread  string `json:"thread"`
	Task    string `json:"task,omitempty"`
	Kind    string `json:"kind"`     // chat、system、ask、answer
}

const (KindChat = "chat"; KindSystem = "system"; KindAsk = "ask"; KindAnswer = "answer")

// Append 補上 ID、TS、Thread（沒有 ReplyTo 時 Thread=自己的 ID；有時沿用被回覆訊息的 Thread）後寫進當天檔案。
func Append(dir string, m Message, now time.Time) (Message, error)
// Recent 回傳最近 n 則，從最舊排到最新，會跨天往前找，最多找 31 天。
func Recent(dir string, n int) ([]Message, error)
// After 回傳 ID 大於 afterID 的所有訊息（只看今天和昨天的檔）。afterID 空字串代表今天全部。
func After(dir, afterID string) ([]Message, error)
// Get 依 ID 找一則。
func Get(dir, id string) (Message, bool)
// Thread 回傳同一串的所有訊息。
func Thread(dir, thread string) ([]Message, error)
// Mentions 取出文字裡的 @代號，只保留 known 裡有的，去重、保留順序。
func Mentions(text string, known []string) []string
// Prune 刪掉早於 now 減 days 天的檔案。
func Prune(dir string, days int, now time.Time) error
```

- 寫入用 package 層級的 `sync.Mutex`；檔名 `YYYY-MM-DD.jsonl`；ID 流水號是當天檔案行數加 1，4 位數。壞行跳過。
- `@` 規則：`@` 後面接 `[a-z0-9-]+`，前一個字元不是英數字（避免 email）。

- [ ] **Step 1: 寫失敗測試**（`chat_test.go`）至少涵蓋：
  - Append 三則：ID 依序是 `20261108-0001..0003`；第三則 `ReplyTo` 第二則時 `Thread` 等於第二則的 Thread。
  - Recent(2) 回傳最後兩則；跨天：前一天寫 2 則、今天 1 則，Recent(3) 三則依時間排序。
  - After("20261108-0001") 回傳後兩則。
  - 檔案中間插一行 `{壞掉`，Recent 照樣回傳其他訊息。
  - `Mentions("@designer 和 @ghost，a@b.com @designer", []string{"designer","engineer"})` → `["designer"]`。
  - Prune(30)：建立 40 天前的檔，被刪；昨天的檔留著。
- [ ] **Step 2**：`go test ./internal/chat` 失敗。
- [ ] **Step 3**：實作。
- [ ] **Step 4**：通過 → commit `feat: 公司聊天室的儲存與 @ 解析`。

### Task 5: 任務欄位、回報格式、設定欄位

**Files:**
- Modify: `internal/board/board.go`、`internal/board/board_test.go`、`internal/report/report.go`、`internal/report/report_test.go`、`internal/config/config.go`、`internal/config/settings.go`、`internal/config/config_test.go`

**Interfaces:**
- Produces（board）：
  - `const Waiting = "waiting"`，`StatusText[Waiting] = "等回答"`；`Open()` 不變（waiting 算未結束）。
  - `Task` 新欄位與檔頭鍵：`Kind string`（`kind`：空字串=一般、`chat-reply`、`question`）、`ChatMsg string`（`chat_msg`）、`Session string`（`session`）、`Asks int`（`asks`）、`AskTo string`（`ask_to`）。把這些加進 `keys`，Parse 與 Render 都要處理；`Asks` 為 0 時不寫。
  - `const KindChatReply = "chat-reply"`、`KindQuestion = "question"`。
- Produces（report）：
  - 常數 `Ask = "===ASK==="`、`ChatBegin = "===OFFICE-CHAT==="`。
  - `Report` 加 `AskTo string`、`Question string`。`Result` 允許 `asking`；`asking` 但沒有 ASK 區塊或沒有 `to:` → 視為 `blocked`，`Summary` 補「發問格式不完整」。
  - `func ParseChat(output string) (string, bool)`：取最後一個 `===OFFICE-CHAT===` 到 `===END===` 之間的文字，去頭尾空白。
- Produces（config）：

```go
type Chat struct {
	ThreadMax int `json:"thread_max"` // 預設 5
	DailyMax  int `json:"daily_max"`  // 預設 30
	AskMax    int `json:"ask_max"`    // 預設 3
}
type Telegram struct {
	Daily  string `json:"daily"`  // "09:00"，空字串代表不送日報
	Notify string `json:"notify"` // important（預設）、all、mute
}
// Config 新增：Chat Chat `json:"chat"`、LogDays int `json:"log_days"`（預設 30）、
// Telegram Telegram `json:"telegram"`、PreventSleep *bool `json:"prevent_sleep"`（nil 視為 true）
func (c *Config) SleepPrevented() bool
// Engine 新增：
//   SessionArgs []string `json:"session_args,omitempty"` // 開工時附加在指令後面，{session} 會被換掉
//   ResumeArgs  []string `json:"resume_args,omitempty"`  // 接續時附加在指令後面
func (e Engine) CanResume() bool { return len(e.ResumeArgs) > 0 }
```

  - `DefaultEngines()`：claude 加 `SessionArgs: ["--session-id","{session}"]`、`ResumeArgs: ["--resume","{session}"]`；codex、gemini、cursor 先留空（codex 在 Task 8 用真指令確認後再加）。
  - **舊設定檔相容**：`fill()` 裡如果 `Engines["claude"]` 的 `SessionArgs` 和 `ResumeArgs` 都是空的、而且 `Edit[0] == "claude"`，就補上預設值。
  - `config.Settings` 登記：`chat_thread_max`、`chat_daily_max`、`ask_max`、`log_days`（都用 `positive`）、`telegram_daily`（`HH:MM` 或空字串，格式錯回錯誤）、`telegram_notify`（Choices `important`、`all`、`mute`）、`prevent_sleep`（Choices `true`、`false`）。Label 用中文說明，寫清楚單位。
  - 給 `Setting` 加匯出的 `Get(c *Config) string`、`Kind() string` 方法：有 Choices 回 `choice`，用 `positive` 的回 `number`，其他回 `text`。實作方式：在 `Setting` 加一個 `kind string` 欄位，登記時填。

- [ ] **Step 1: 失敗測試**：
  - board：含 `kind: question`、`chat_msg`、`session`、`asks: 2`、`ask_to: designer`、`status: waiting` 的任務檔往返一致；`StatusText["waiting"] == "等回答"`。
  - report：`result: asking` 加 `===ASK===\nto: designer\n按鈕顏色？` → `AskTo=="designer"`、`Question=="按鈕顏色？"`；`asking` 沒有 ASK 區塊 → `Result=="blocked"`；`ParseChat` 取最後一個區塊；沒有區塊回 false。
  - config：Default 的新預設值；舊格式 JSON（沒有 chat 欄位、claude 沒有 session_args）Load 後補齊；`Set("telegram_daily","25:00")` 報錯；`Set("prevent_sleep","false")` 後 `SleepPrevented()==false`；每個 Setting 的 `Kind()` 正確。
- [ ] **Step 2–4**：失敗 → 實作 → `go test ./...` 通過。
- [ ] **Step 5**：commit `feat: 任務與回報支援發問、聊天回覆，新增交流相關設定`。

### Task 6: 交接邏輯處理發問

**Files:**
- Modify: `internal/handoff/handoff.go`、`internal/handoff/handoff_test.go`

**Interfaces:**
- Consumes: `report.Report.AskTo/Question`、`board.Task.Asks`、`board.Waiting`、`board.KindQuestion`
- Produces: `handoff.Input` 加 `AskMax int`、`Hired []string`；`Next` 在 `r.Result == "asking"` 時：
  - `to` 不在 `Hired` → `Status: NeedsBoss`，`Summary: "想問 <to>，但公司沒有這個角色"`。
  - `t.Asks+1 > AskMax` → `Status: NeedsBoss`，`Summary: "已問了 N 題還沒解決：<問題>"`。
  - 否則 → `Status: Waiting`；`NewTasks` 一個問題任務：`Kind: question`、`Role: to`、`Project: t.Project`、`Parent: t.ID`、`Title: "回答 <t.Role> 的問題：<問題第一行，最多 30 字>"`、`Brief: 問題全文`、`CreatedBy: t.Role`、`Round: 1`；`Result` 新增欄位 `WaitFor bool` 設為 true，代表排程器要把新任務編號加進 `t.After`、`t.Asks++`、`t.AskTo = to`；`Discussion` 加 `"<t.Role> 問 <to>：<問題>"`。

- [ ] **Step 1: 失敗測試**：三種情況各一個；外加「問題任務完成後，原任務的 After 全部完成 → 回到可派」用 `runner.afterDone` 的邏輯在 Task 7 測，這裡不測。
- [ ] **Step 2–4**：失敗 → 實作 → 通過。
- [ ] **Step 5**：commit `feat: 交接流程支援員工發問`。

### Task 7: 調度器：發問、聊天派工、系統訊息、接續對話

**Files:**
- Create: `internal/engine/prompt.go`（把 `BuildPrompt` 從 `engine.go` 搬過來）、`internal/runner/chat.go`、`internal/runner/chat_test.go`
- Modify: `internal/engine/engine.go`、`internal/runner/runner.go`、`internal/runner/runner_test.go`

**Interfaces:**
- Consumes: Task 4、5、6 的全部。
- Produces（engine）：
  - `BuildPrompt` 的回報說明加上 `asking` 與 ASK 區塊格式：「需要問同事才能繼續時寫 asking，並加上 ===ASK=== 區塊，第一行 `to: 角色代號`，後面寫問題；一次只問一題」，並列出可問的角色（新參數 `colleagues []string`，格式 `代號（中文職稱）`）。
  - `BuildChatPrompt(role *roster.Role, rules string, thread []chat.Message, recent []chat.Message, colleagues []string) string`：標題用 `# 聊天 <訊息ID>`（假引擎靠這行找劇本），說明「只回一段話；需要同事回應就在話裡 @ 對方」，最後要求 `===OFFICE-CHAT===` … `===END===`。
  - `BuildQuestionPrompt`：就是 `BuildPrompt`，但交代前加一句「同事 <asker> 在做 <原任務標題> 時問你下面的問題，請直接回答，不要改任何檔案」。問題任務一律以只讀模式執行。
  - `BuildResumePrompt(t *board.Task, answer string) string`：「你剛才問的問題，<角色> 回答如下：<answer>。請接著完成原本的任務，最後一樣印出回報區塊。」加上回報格式說明（抽一個 `writeReportFormat(b *strings.Builder, role *roster.Role, colleagues []string)` 共用）。
  - `Run` 新增參數 `extra []string`：附加在選定的指令陣列後面（用來帶 SessionArgs 或 ResumeArgs），`{session}` 由呼叫端先換好。
- Produces（runner）：
  - `func (r *Runner) Say(from, text, replyTo, task, kind string)`：寫一則聊天（呼叫 `chat.Append`），寫入失敗只記 events，不中斷。
  - 系統訊息時機：`startLocked`（`<職稱>開始：<標題>`）、`finish` 後依結果（完成、受阻、等老闆、交給下一位）、`stopLocked`。全部用 `Say("system", ...)`。
  - `finish` 在 `res.WaitFor` 時：新問題任務存檔後，`t.After = append(t.After, 新編號)`、`t.Asks++`、`t.AskTo = rep.AskTo`、`t.Status = Waiting`；`Say(t.Role, "@"+to+" "+問題, "", t.ID, chat.KindAsk)`。
  - 問題任務完成（`Kind == question` 而且 result 是 done）：答案（`rep.Summary` 加空行加 `rep.Body`）寫進父任務討論區 `"<role> 回答：<答案>"`；`Say(role, 答案, 該問題的 ask 訊息 ID, parent, chat.KindAnswer)`；父任務的 `Status` 從 `Waiting` 改回 `Todo`。問題任務結果不是 done → 父任務改 `NeedsBoss`，討論區寫「<role> 沒能回答」。
  - `Tick` 開頭：把 `Status == Waiting` 而且 `afterDone` 的任務改回 `Todo`（保險，避免上一步漏掉）。
  - 聊天派工（`chat.go`）：`Tick` 每次呼叫 `r.dispatchChatLocked(tasks)`：
    - 用 `r.chatSeen`（記在 `log/chat-seen.txt`，重啟不重複）讀 `chat.After(...)`。
    - 每則 `Kind == chat` 而且 `From != system` 的訊息，對 `chat.Mentions(text, 名冊代號)` 中每個不是發言者本人的角色：
      - 算同 thread 已經叫醒幾次（數 `board` 裡 `Kind == chat-reply` 而且 `ChatMsg` 的 thread 相同的任務；用 `chat.Get` 查 thread），≥ `ThreadMax` 而且發言者不是 boss → 跳過並 `Say("system", "這串對話已達 N 次上限，等老闆開口", msg.ID, "", system)`（同一串只說一次）。老闆發言時：如果 `msg.ReplyTo` 不是空的，這則訊息的 Thread 視為新串（`chat.Append` 寫入時已處理：老闆回覆時 Thread 一律等於自己的 ID）。
      - 算今天全公司 chat-reply 任務數，≥ `DailyMax` → 同上，訊息改成「今天聊天次數已達 N 次上限」。
      - 否則開任務：`Kind: chat-reply`、`Role`、`ChatMsg: msg.ID`、`Title: "回覆聊天：<前 30 字>"`、`Status: todo`、`Project: ""`（在公司資料夾執行）、`CreatedBy: msg.From`。
  - `startLocked` 依 `Kind`：
    - `chat-reply`：只讀、逾時 5 分鐘、prompt 用 `BuildChatPrompt`（thread 全文 + `chat.Recent(30)`），不受 `projectBusyLocked` 限制但算進 `MaxParallel`。
    - `question`：只讀、逾時 10 分鐘、`BuildQuestionPrompt`。
    - 一般任務：`t.Session == ""` 而且 `eng.SessionArgs` 有值 → 產生 UUID v4（用 `crypto/rand` 自己組，不加套件）寫進 `t.Session`，`extra = SessionArgs`。`t.Session != ""` 而且 `t.Asks > 0` 而且上一則討論是「<role> 回答：」而且 `eng.CanResume()` → `extra = ResumeArgs`、prompt 用 `BuildResumePrompt`，並在 `RunInfo` 記 `Resumed: true`。
  - `finish` 在 `Resumed` 而且沒有回報區塊時：不算失敗，討論區寫「接續失敗，重新開始」，清空 `t.Session`、`t.Status = Todo`（下次用完整 prompt 新對話）。
  - `chat-reply` 結束：`report.ParseChat(out)` 成功 → `Say(role, 文字, msg.ID, "", chat)`、任務 `Done`；失敗或逾時 → `Say("system", "<職稱>沒有回應", msg.ID, ...)`、任務 `Failed`。

- [ ] **Step 1: 失敗測試**（`chat_test.go` 與 `runner_test.go`，全部用假引擎）：
  1. 工程師任務第 1 次輸出 asking 問 designer → 狀態 waiting、開了問題任務、聊天室有 ask 訊息。
  2. 問題任務的假輸出回答「用品牌藍」→ 工程師任務回到 todo、討論區有「designer 回答：用品牌藍」、聊天室有 answer 訊息且 `ReplyTo` 是 ask 訊息。
  3. 工程師第 2 次執行：`calls.log` 這次的 argv 含 `--resume` 和第 1 次的 session 編號；prompt 含「用品牌藍」且不含完整交代。
  4. 第 2 次假輸出沒有回報區塊 → 任務回 todo、Session 清空、第 3 次 argv 有 `--session-id` 但沒有 `--resume`。
  5. asks 已經 3 → 再問就 needs-boss。
  6. 老闆 `Say("boss","@engineer 進度？")` → Tick 後開了 chat-reply 任務；假輸出 `===OFFICE-CHAT===\n快好了，@designer 幫看顏色\n===END===` → 聊天室有工程師回覆，下一次 Tick 開了 designer 的 chat-reply。
  7. ThreadMax=2：第三次被擋、系統訊息只出現一次。
  8. DailyMax=1：第二個不同 thread 被擋。
  9. 重啟（新 Runner）不會對同一則訊息重複開任務。
  10. 系統訊息：一個任務完整跑完，聊天室有「開始」與「完成」兩則 system。
- [ ] **Step 2**：失敗。
- [ ] **Step 3**：實作。`runner.go` 若超過 600 行，把聊天派工和發問處理都放到 `chat.go`、`ask.go`。
- [ ] **Step 4**：`go test ./...` 通過。
- [ ] **Step 5（只在本機有 codex 時做）**：`codex exec --help` 看 resume 語法；確認後在 `DefaultEngines` 加 codex 的 `ResumeArgs`，並在 `docs/e2e.md` 記一行確認結果。沒有 codex 就跳過，在計畫勾選欄旁寫「未確認」。（未確認：本機沒有 codex，2026-11-08）
- [ ] **Step 6**：commit `feat: 員工可以做事中發問、在聊天室互相 @，發問後接續原本的對話`。

### Task 8: `office chat` 指令、狀態顯示、CEO 說明

**Files:**
- Create: `internal/cli/chat.go`
- Modify: `internal/cli/cli.go`（dispatch 與 helpText）、`internal/cli/status.go`、`assets/templates/AGENTS.md`、`CLAUDE.md`、`GEMINI.md`、`internal/cli/cli_test.go`、`internal/cli/e2e_test.go`、`docs/manual.md`

**Interfaces:**
- Produces: `office chat "<訊息>"`（以 boss 發言）、`office chat --tail N`（預設 20，格式 `09:12 工程師：文字`，system 訊息前面加 `·`）、`office chat --thread <ID>`。
- `status`：任務 `waiting` 時「目前作業」顯示 `<職稱> 等 <AskTo 職稱> 回答`。
- CEO 說明檔加一段「公司聊天室」：用 `office chat` 發言、用 `@代號` 叫人；員工問答會出現在聊天室。
- manual 加「聊天室與發問」一節。

- [ ] **Step 1**：cli 測試：`office chat "@engineer 你好"` 後 `chat.Recent` 有一則 from=boss；`--tail 1` 輸出含「你好」；waiting 任務的 status 輸出含「等」。
- [ ] **Step 2**：e2e：照 spec 第 10 節情境 1、2 跑完整流程（`office run` 用 baseContext 取消）。
- [ ] **Step 3–4**：失敗 → 實作 → 通過。
- [ ] **Step 5**：commit `feat: office chat 指令與聊天室使用說明`。

---

## 第三階段：工作日誌

### Task 9: 日誌套件與 `office log`

**Files:**
- Create: `internal/journal/journal.go`、`internal/journal/journal_test.go`、`internal/cli/log.go`
- Modify: `internal/runner/runner.go`（`startLocked` 的 logPath、`finish` 寫檔頭）、`internal/cli/cli.go`、`internal/cli/run.go`（啟動與每天 00:05 清理）、`docs/manual.md`

**Interfaces:**
- Produces:

```go
package journal

type Entry struct {
	Task, Project, Role, Engine, Session, Kind, Result string
	Start, End string   // 2006-01-02 15:04:05
	Changed []string
	Path    string      // 檔案完整路徑
}

// NewPath 回傳 runs/YYYY-MM-DD/<task>-<role>-<n>.md，n 取該資料夾裡下一個沒用過的號碼（重啟也不會覆蓋）。
func NewPath(runsDir, task, role string, now time.Time) string
// Begin 建檔並寫入檔頭（result 先寫 running）與「## 交代」段落，回傳 io.WriteCloser 給 engine.Run 寫完整輸出；
// 寫完整輸出前先寫一行「## 完整輸出」。
func Begin(path string, e Entry, prompt string) (io.WriteCloser, error)
// Finish 改寫檔頭的 end、result、changed（重寫整個檔頭，內容不動）。
func Finish(path string, end time.Time, result string, changed []string) error
// List 讀 runs 底下的所有檔頭（不讀內文），依 Start 排序；filter 為 nil 代表全部。
func List(runsDir string, from, to time.Time, filter func(Entry) bool) ([]Entry, error)
// Chain 回傳某任務整條交接鏈（同 Chain 或 Parent 往上同一個起點）以及它的問題、聊天回覆任務的所有 Entry。
func Chain(runsDir string, tasks []*board.Task, id string) ([]Entry, error)
// Prune 刪掉超過 days 天的日期資料夾。
func Prune(runsDir string, days int, now time.Time) error
```

- `engine.Run` 改成接收 `io.Writer`（不再自己建檔），由 runner 用 `journal.Begin` 的回傳值傳進去。
- `office log`（今天全公司）、`office log <角色代號>`（最近 7 天）、`office log <T編號>`（整條鏈，含相關聊天：`chat.Thread` 找 `Task` 欄位相同的訊息，依時間合併）、`--date YYYY-MM-DD`、`--full <檔名或路徑>`。一行格式：`09:00–09:14 T0012 工程師（claude）完成 改了 2 個檔`。
- `office run` 啟動時與每天 00:05 跑 `journal.Prune(LogDays)` 與 `chat.Prune(LogDays)`。

- [ ] **Step 1: 失敗測試**：NewPath 同一天第二次回 `-2.md`；Begin/Finish 後 List 讀得到正確 Result 與 Changed；Chain 包含問題任務；Prune 刪 40 天前資料夾；cli `office log T0001` 輸出含兩位角色；runner 跑完一個任務後 `log/runs/<今天>/T0001-engineer-1.md` 存在且含完整輸出。
- [ ] **Step 2–4**：失敗 → 實作 → 通過。
- [ ] **Step 5**：commit `feat: 工作日誌：每次執行完整記錄，可依員工、任務、日期查詢`。

---

## 第四階段：定時任務

### Task 10: cron 解析與排程檔

**Files:**
- Create: `internal/schedule/cron.go`、`internal/schedule/store.go`、`internal/schedule/cron_test.go`、`internal/schedule/store_test.go`

**Interfaces:**
- Produces:

```go
package schedule

type Cron struct{ /* 5 個欄位的允許值 bitset */ }
func ParseCron(s string) (*Cron, error)          // 錯誤訊息中文，說明正確格式與範例
func (c *Cron) Next(after time.Time) time.Time   // 嚴格大於 after 的下一個整分鐘；找不到（例如 2/30）回零值
func (c *Cron) Match(t time.Time) bool
// Simple 把網頁的簡易選法轉成 cron：kind = daily|weekly|hourly，weekdays 0-6，hhmm "09:00"。
func Simple(kind string, weekdays []int, hhmm string) (string, error)
// Describe 把 cron 轉成中文，例如「週一到週五 09:00」，看不懂的格式就回原字串。
func Describe(cron string) string

type Schedule struct {
	ID       string   `json:"id"`        // S001
	Cron     string   `json:"cron"`
	Project  string   `json:"project"`
	Role     string   `json:"role"`
	Title    string   `json:"title"`
	Body     string   `json:"body"`
	Then     []string `json:"then,omitempty"`
	Paused   bool     `json:"paused"`
	LastRun  string   `json:"last_run"`  // 2006-01-02 15:04
	LastTask string   `json:"last_task"`
}
func Load(path string) ([]*Schedule, error)      // 檔案不存在回空清單
func Save(path string, list []*Schedule) error   // 先寫暫存檔再改名
func NextID(list []*Schedule) string
// Due 回傳現在該觸發的排程：LastRun 之後到 now 之間有到點、沒暫停。
func Due(list []*Schedule, now time.Time) []*Schedule
// SkipMissed 把每個排程的 LastRun 設成 now 以前最近的到點時間，回傳 map[ID]錯過次數（只算 LastRun 之後的）。
func SkipMissed(list []*Schedule, now time.Time) map[string]int
```

- 支援 `*`、`n`、`a-b`、`a,b`、`*/n`、`a-b/n`；週 0 與 7 都是週日；日與週同時有限制時，照標準 cron 用「或」。

- [ ] **Step 1: 失敗測試**（table-driven）：
  - `0 9 * * 1-5` 從週五 09:00 的 Next 是下週一 09:00。
  - `*/15 * * * *` 從 10:07 的 Next 是 10:15。
  - `0 0 1 * 0` 符合每月 1 號或每週日。
  - `0 9 * * 7` 等於週日。
  - 錯誤：`60 * * * *`、`* * *`、`a b c d e` 都回錯誤，錯誤訊息含「分 時 日 月 週」。
  - `Simple("weekly", []int{1,3,5}, "09:30")` → `30 9 * * 1,3,5`；`Describe` 反過來得到「週一、三、五 09:30」。
  - Due：LastRun 08:00、cron 每小時、now 10:30 → 觸發；Paused 不觸發。
  - SkipMissed：LastRun 三天前、每天 9 點、now 今天 10:00 → 錯過 3 次、LastRun 變今天 09:00。
  - Load 不存在的檔回空清單；Save/Load 往返。
- [ ] **Step 2–4**：失敗 → 實作 → 通過。
- [ ] **Step 5**：commit `feat: 定時任務的 cron 解析與排程檔`。

### Task 11: 排程接上調度器與 `office schedule`

**Files:**
- Create: `internal/cli/schedule.go`、`internal/runner/schedule.go`
- Modify: `internal/runner/runner.go`、`internal/cli/run.go`、`internal/cli/cli.go`、`assets/templates/*.md`、`docs/manual.md`、`internal/company/company.go`（`func (c *Company) Schedules() string`）

**Interfaces:**
- Produces（runner）：`func (r *Runner) StartSchedules() error`（啟動時呼叫一次 SkipMissed，錯過的寫 events 和 system 聊天「<標題> 錯過 N 次，不補跑」）；`Tick` 裡 `r.runSchedulesLocked(tasks)`：每個 Due 排程，`LastTask` 還沒結束 → 只更新 LastRun、寫聊天「<標題> 上次還沒做完，這次跳過」；否則開任務（`CreatedBy: "schedule:"+ID`、`Then`、`Brief: Body`），寫聊天「定時任務開工：<標題>（T…）」，更新 LastRun、LastTask，存檔。`schedules.json` 格式錯：只在第一次遇到時寫聊天提示，之後不排程。
- Produces（cli）：`office schedule add --cron C --project P --role R --title T [--body|--body-file] [--then a,b]`（檢查 cron、專案、角色存在）、`list`（`S001  週一到週五 09:00  shop  研究員  查競品  下次 11/09 09:00  [暫停]`）、`pause ID`、`resume ID`、`remove ID`、`run ID`（立刻開一個任務，不改 LastRun）。
- CEO 說明檔加一段定時任務用法；manual 加「定時任務」一節。

- [ ] **Step 1: 失敗測試**：Runner 用假時鐘（`r.Now`）：09:00 到點開任務；任務沒完成時 10:00 再到點跳過；StartSchedules 錯過次數寫進聊天；cli add 不合法 cron 報錯、list 輸出含「下次」。
- [ ] **Step 2–4**：失敗 → 實作 → 通過。
- [ ] **Step 5**：commit `feat: 定時任務接上調度器，新增 office schedule 指令`。

---

## 第五階段：Telegram

### Task 12: secrets 與 Telegram API 用戶端

**Files:**
- Create: `internal/secrets/secrets.go`、`internal/secrets/secrets_test.go`、`internal/telegram/api.go`、`internal/telegram/api_test.go`

**Interfaces:**
- Produces（secrets）：

```go
type Telegram struct {
	Token  string `json:"token"`
	ChatID int64  `json:"chat_id"`
	UserID int64  `json:"user_id"`
	BotName string `json:"bot_name"`
}
type Secrets struct{ Telegram Telegram `json:"telegram"` }
func Load(dir string) (*Secrets, error)   // 不存在回空結構
func Save(dir string, s *Secrets) error    // 權限 0600（Windows 忽略），並確保 dir/.gitignore 有 secrets.json 這一行
func Mask(token string) string             // 只留末 4 碼：****abcd
```

- Produces（telegram/api.go）：

```go
type Client struct {
	Token string
	Base  string        // 預設 https://api.telegram.org，測試換成 httptest
	HTTP  *http.Client  // 逾時 40 秒
}
type User struct{ ID int64 `json:"id"`; Username string `json:"username"`; FirstName string `json:"first_name"` }
type Chat struct{ ID int64 `json:"id"` }
type Msg struct {
	MessageID int64 `json:"message_id"`
	From      User  `json:"from"`
	Chat      Chat  `json:"chat"`
	Text      string `json:"text"`
	ReplyTo   *Msg  `json:"reply_to_message"`
}
type Update struct{ UpdateID int64 `json:"update_id"`; Message *Msg `json:"message"` }
func (c *Client) GetMe(ctx context.Context) (User, error)
func (c *Client) GetUpdates(ctx context.Context, offset int64, timeoutSec int) ([]Update, error)
func (c *Client) Send(ctx context.Context, chatID int64, text string) (int64, error) // 回傳 message_id；超過 4000 字自動切成多則，回傳最後一則的編號
```

- 一律 POST JSON；回應 `ok:false` 時把 `description` 包成錯誤；錯誤訊息裡不能出現 token（把 URL 裡的 token 換成 `***`）。

- [ ] **Step 1: 失敗測試**：secrets 存讀、`.gitignore` 已有那行時不重複加、Mask；api 用 httptest：GetMe、GetUpdates 帶 offset、Send 長訊息切兩則、`ok:false` 回錯誤且錯誤字串不含 token。
- [ ] **Step 2–4**：失敗 → 實作 → 通過。
- [ ] **Step 5**：commit `feat: Telegram API 用戶端與 secrets 檔`。

### Task 13: Telegram 機器人：綁定、指令、推送

**Files:**
- Create: `internal/telegram/bot.go`、`internal/telegram/bot_test.go`、`internal/cli/telegram.go`
- Modify: `internal/cli/run.go`、`internal/cli/cli.go`、`internal/cli/task.go`（把 reply/approve/cancel/retry 的核心邏輯抽成 `func TaskAction(co *company.Company, action, id, text string) (string, error)`，指令和機器人共用）、`internal/cli/status.go`（抽 `func StatusText(co *company.Company) string`）、`internal/cli/log.go`（抽 `func LogText(co *company.Company, arg string, max int) string`）、`internal/cli/schedule.go`（抽 `func ScheduleText(co *company.Company) string`）、`docs/manual.md`

**Interfaces:**
- Produces（bot.go）：

```go
// Actions 由 cli 注入，bot 不直接依賴 cli 套件，避免循環引用。
type Actions struct {
	Status   func() string
	Log      func(arg string) string
	Schedule func() string
	Task     func(action, id, text string) (string, error) // reply、approve、cancel、retry
	Chat     func(text string) error                       // 以 boss 身分發言
}
type Bot struct {
	API     *Client
	Dir     string        // 公司資料夾，讀 secrets、chat、board
	Act     Actions
	Now     func() time.Time
	Cfg     func() config.Telegram
}
// Bind 等第一個 /start，記下 chat_id、user_id 存進 secrets，回覆「已綁定」。ctx 逾時就回錯誤。
func (b *Bot) Bind(ctx context.Context) error
// Run 長輪詢收訊息，同時每 2 秒檢查聊天室新訊息與等老闆的任務要不要推送，每分鐘檢查日報時間。ctx 取消就結束。
func (b *Bot) Run(ctx context.Context) error
// Handle 處理一則訊息（Run 內部用，匯出給測試）。
func (b *Bot) Handle(ctx context.Context, m *Msg) error
```

- 規則：
  - `m.From.ID != UserID` → 忽略，不回覆。
  - `/status`、`/log <x>`、`/schedule`、`/help`、`/approve ID`、`/cancel ID`、`/retry ID`、`/mute`、`/unmute`、`/verbose`（後三個改 `config.Telegram.Notify` 並存檔）。
  - 回覆一則「等老闆」推播 → `Task("reply", 該任務, 文字)`。對照表 `log/telegram-map.json`：`{"<message_id>":"T0011"}`，只留最近 500 筆。
  - 其他文字 → `Chat(text)`，回一個「已送到聊天室」。
  - 推送：任務第一次變 `needs-boss` 時推 `【等你決定】T0011 shop\n<摘要>\n直接回覆這則訊息就是回覆任務`（已推過的記在 `log/telegram-sent.txt`）；聊天室新訊息依 Notify：`important` 只推 system 訊息裡含「完成」「受阻」「等老闆」「失敗」的；`all` 全推；`mute` 不推（等老闆仍然推）。
  - 日報：`Cfg().Daily` 到點（每天一次，記在 `log/telegram-daily.txt`）推送：昨天完成的任務、正在跑的、等老闆的、今天會觸發的定時任務。
  - 網路錯誤退避 2、4、8…最多 60 秒；`GetUpdates` 回 401 → 停止並 `Chat` 系統訊息「Telegram token 失效，請重新設定」。
- Produces（cli）：`office telegram setup`（問 token → GetMe → 存 → 印「請用手機傳 /start 給 @<bot>」→ Bind 最多等 5 分鐘）、`office telegram status`、`office telegram test`、`office telegram unbind`。`office run` 在 secrets 有 token 和 UserID 時啟動 `Bot.Run`。

- [ ] **Step 1: 失敗測試**（httptest 假 Telegram，記錄所有 sendMessage）：
  - Bind：假伺服器回一則 `/start` → secrets 有 ChatID、UserID。
  - 陌生 user 傳 `/status` → 沒有 sendMessage。
  - `/status` 回傳 Status() 的內容。
  - 任務變 needs-boss → 推一次；再跑一輪不重推。
  - 回覆推播 → `Task("reply","T0011","用 A")` 被呼叫。
  - 一般文字 → `Chat` 被呼叫。
  - Notify=important：完成訊息推、一般聊天不推；mute：只推等老闆。
  - 日報在 09:00 推一次，同一天不重推。
  - 401 → Run 回傳並寫聊天。
- [ ] **Step 2–4**：失敗 → 實作 → 通過。
- [ ] **Step 5**：commit `feat: Telegram 機器人：綁定、遠端指令、等老闆推播、每日日報`。

---

## 第六階段：背景服務與防睡眠

### Task 14: 背景服務、防睡眠、doctor

**Files:**
- Create: `internal/service/service.go`、`service_darwin.go`、`service_linux.go`、`service_windows.go`、`service_test.go`；`internal/awake/awake.go`、`awake_darwin.go`、`awake_linux.go`、`awake_windows.go`、`awake_other.go`；`internal/cli/service.go`
- Modify: `internal/cli/run.go`（`--no-console` 旗標在 Windows 隱藏主控台；啟動 awake）、`internal/cli/doctor.go`、`internal/cli/cli.go`、`docs/manual.md`

**Interfaces:**
- Produces（service）：

```go
type Spec struct {
	Exe     string // office 執行檔絕對路徑（os.Executable）
	Company string // 公司資料夾
	LogFile string // 公司資料夾/log/service.log
}
// Files 回傳要寫的檔案路徑與內容（Windows 回空 map），純函式，測試只測這個。
func Files(goos string, s Spec, home string) map[string]string
// Commands 回傳安裝、移除要執行的指令（每個是 argv），純函式。
func InstallCommands(goos string, s Spec, uid int) [][]string
func UninstallCommands(goos string, s Spec, uid int) [][]string
// Install、Uninstall、Status 真的執行（寫檔加跑指令）；Status 回 installed、running、說明文字。
func Install(s Spec) error
func Uninstall(s Spec) error
func Status(s Spec) (installed, running bool, detail string)
```

  - darwin：`~/Library/LaunchAgents/com.ai-office.run.plist`，`ProgramArguments=[Exe, "run"]`、`WorkingDirectory=Company`、`EnvironmentVariables.OFFICE_HOME=Company`、`RunAtLoad`、`KeepAlive`、`StandardOutPath/StandardErrorPath=LogFile`；指令 `launchctl bootstrap gui/<uid> <plist>`，移除用 `launchctl bootout gui/<uid>/com.ai-office.run`。
  - linux：`~/.config/systemd/user/ai-office.service`（`ExecStart=<Exe> run`、`WorkingDirectory`、`Environment=OFFICE_HOME=...`、`Restart=on-failure`、`StandardOutput=append:<LogFile>`、`[Install] WantedBy=default.target`）；指令 `systemctl --user daemon-reload`、`systemctl --user enable --now ai-office.service`；安裝後印提示 `loginctl enable-linger $USER`。
  - windows：`schtasks /Create /F /SC ONLOGON /TN AIOffice /TR "\"<Exe>\" run --no-console" /RL LIMITED`，然後 `schtasks /Run /TN AIOffice`；移除 `schtasks /End /TN AIOffice`、`schtasks /Delete /F /TN AIOffice`。`OFFICE_HOME` 改用 `run --home <Company>` 帶（`cli` 加全域旗標 `--home`，優先於環境變數）。
- Produces（awake）：`func Hold(enable bool) (release func(), err error)`：
  - darwin：`exec.Command("caffeinate", "-i", "-w", strconv.Itoa(os.Getpid())).Start()`，release 殺掉它。
  - linux：`systemd-inhibit` 存在就 `systemd-inhibit --what=sleep --why="AI Office 有員工在工作" --mode=block sleep infinity` 背景跑，release 殺掉；不存在回錯誤 `ErrUnsupported`。
  - windows：`SetThreadExecutionState(ES_CONTINUOUS|ES_SYSTEM_REQUIRED)`，release 呼叫 `SetThreadExecutionState(ES_CONTINUOUS)`。執行緒要固定：在一個 `runtime.LockOSThread()` 的 goroutine 裡呼叫並等待 release。
  - 其他平台：回 `ErrUnsupported`。
- `office run`：`Cfg.SleepPrevented()` 為 true 時，在「有任務在跑」或「Telegram 有綁定」時 Hold，兩者都沒有時 release（每次 Tick 判斷）。
- `office service install|uninstall|status`。
- doctor 新增：服務已安裝與執行中；Telegram token 有效（`GetMe`，5 秒逾時）且已綁定；防睡眠設定開啟但平台不支援時 ⚠。

- [ ] **Step 1: 失敗測試**：`Files("darwin", ...)` 的 plist 含 `<string>run</string>`、`OFFICE_HOME` 與 KeepAlive；`Files("linux", ...)` 含 `ExecStart=` 與 `WantedBy=default.target`；`InstallCommands("windows", ...)` 第一個是 schtasks Create 且 `/TR` 含 `--no-console`；路徑含空格時 plist 與 unit 都正確（unit 用引號）；`awake.Hold(false)` 回傳不做事的 release。
- [ ] **Step 2–4**：失敗 → 實作 → 通過；`GOOS=windows`、`GOOS=linux` 編譯成功。
- [ ] **Step 5**：本機（Mac）實際跑 `office service install` → `status` 顯示執行中 → `uninstall`，結果記進 `docs/e2e.md`。服務會佔用 8790，所以這一步只在 8790 空著時做；被佔用就跳過，在 e2e.md 註明「8790 被佔用，未實測安裝」。
- [ ] **Step 6**：commit `feat: 背景服務與防睡眠，doctor 檢查服務與 Telegram`。

---

## 第七階段：網頁

### Task 15: 網頁 API

**Files:**
- Create: `internal/web/api_settings.go`、`api_schedules.go`、`api_chat.go`、`api_log.go`、`api_telegram.go`、`api_service.go`、`internal/web/api_test.go`
- Modify: `internal/web/web.go`（`Handler` 改收一個 `Deps` 結構）、`internal/cli/run.go`

**Interfaces:**
- Produces：

```go
type Deps struct {
	Running   func() []runner.RunInfo
	Telegram  TelegramAPI   // 介面：Setup(token) (botName string, err error)、Status() TelegramStatus、Test() error、Unbind() error
	Service   ServiceAPI    // 介面：Install() error、Uninstall() error、Status() (bool, bool, string)
}
func Handler(c *company.Company, d Deps) http.Handler
```

| API | 方法 | 內容 |
|---|---|---|
| `/api/settings` | GET | `[{key,label,kind,choices,value}]`，來自 `config.Settings` |
| `/api/settings` | POST | 沿用現有 |
| `/api/schedules` | GET | 清單加 `describe`、`next` |
| `/api/schedules` | POST | 新增：`{cron}` 或 `{simple:{kind,weekdays,time}}`，加 project、role、title、body、then |
| `/api/schedules/{id}/{pause,resume,remove,run}` | POST | 同名指令 |
| `/api/chat?after=ID` | GET | 新訊息（第一次不帶 after 回最近 50 則） |
| `/api/chat` | POST | `{text}` 以 boss 發言 |
| `/api/log?role=` / `?task=` / `?date=` | GET | Entry 清單 |
| `/api/log/file?path=` | GET | 完整內容；path 必須在 `log/runs` 底下（用 `filepath.Rel` 檢查，不准 `..`） |
| `/api/telegram/setup` | POST | `{token}` → `{bot_name}`，接著背景 Bind（5 分鐘） |
| `/api/telegram/status` | GET | `{configured,bound,bot_name,token_masked,notify,daily}` |
| `/api/telegram/test`、`/unbind` | POST | |
| `/api/service` | GET | `{installed,running,detail}` |
| `/api/service/{install,uninstall}` | POST | |

- 所有 POST 先 `sameOrigin`；GET 的 `/api/log/file` 也要（避免其他網站讀日誌）。
- `/api/telegram/status` 永遠不回完整 token。

- [ ] **Step 1: 失敗測試**：每個 API 至少一個成功案例；跨來源 POST 回 403；`/api/log/file?path=../../office.json` 回 400；telegram status 不含完整 token；新增排程用 simple 得到正確 cron。
- [ ] **Step 2–4**：失敗 → 實作 → 通過。
- [ ] **Step 5**：commit `feat: 網頁 API：設定、定時任務、聊天、日誌、Telegram、背景服務`。

### Task 16: 網頁畫面

**Files:**
- Modify: `assets/web/index.html`

**內容**（沿用現有深色側欄樣式與元件寫法，先讀整個 `index.html` 再改）：
- 頂列右邊加「設定」按鈕，打開抽屜，分四區：
  1. **一般設定**：由 `GET /api/settings` 產生表單；`choice` 用下拉、`number` 用數字框、`text` 用文字框；改值即 POST，成功顯示「已儲存」，失敗顯示後端的中文錯誤。現有的「執行模式」下拉保留在頂列。
  2. **定時任務**：表格（說明、專案、角色、下次、狀態、操作：暫停／恢復、馬上跑、刪除）；「新增」表單：專案、角色下拉（來自 state）、標題、內容、時間選法（每天／每週幾／每小時／自訂 cron）。
  3. **Telegram**：未設定時顯示步驟說明與 token 輸入框、「驗證」；驗證後顯示「請用手機傳 /start 給 @bot」並每 3 秒查 status；已綁定顯示機器人名稱、token 末 4 碼、通知模式下拉、「傳測試訊息」「解除綁定」。
  4. **背景服務**：狀態文字與「安裝」或「移除」按鈕。
- 側欄加分頁切換：「待決策／活動紀錄」（現有）與「聊天」。聊天分頁：訊息列表（system 用灰色小字、ask/answer 加標籤），底部輸入框，輸入 `@` 時列出名冊供選；每 3 秒 `GET /api/chat?after=`。
- 點員工或任務（現有詳細面板）加「工作日誌」區：列出 `/api/log?role=` 或 `?task=` 的結果，點一筆打開完整內容（等寬字、可捲動）。
- 手機寬度（≤ 640px）：側欄改成全寬，3D 場景高度 40vh。

- [ ] **Step 1**：實作。
- [ ] **Step 2**：用無頭 Chrome（`"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome" --headless=new --user-data-dir=<scratchpad>/chrome-prof`）對暫存公司截圖：主畫面、設定抽屜、聊天分頁、日誌面板各一張，存到 scratchpad 檢查，沒有破版、沒有 console 錯誤（另用 `--enable-logging=stderr --v=0` 看錯誤）。暫存公司的 `office run` 只能在 8790 空著時跑；8790 被佔用時改用 `httptest` 等級的 Go 小程式直接 `web.Handler` 開在隨機埠，只給無頭瀏覽器用。
- [ ] **Step 3**：commit `feat: 網頁設定面板、定時任務、聊天分頁、工作日誌`。

### Task 17: 手冊、README、實機驗收

**Files:**
- Modify: `docs/manual.md`、`README.md`、`docs/superpowers/plans/2026-11-08-ai-office-mvp.md`（勾掉已完成項）
- Create: `docs/e2e.md`

- [ ] **Step 1**：manual 補齊：聊天室與發問、工作日誌、定時任務、Telegram 設定（含 BotFather 步驟）、背景服務、Windows 安裝；每節都寫網頁上的對應位置。README 特色清單加聊天、Telegram、定時任務、三平台。
- [ ] **Step 2**：**停下來問老闆**能不能花 AI 額度做實機驗收（約 3～5 次 Claude 呼叫）。同意後：Mac 上用 Claude 跑 spec 第 10 節情境 1（工程師發問 → 設計師回答 → 接續完成 → 審查員通過），確認 `calls.log` 等價的實際行為：第二次執行有 `--resume`。Telegram 實機需要老闆提供 bot token，同樣先問。結果寫進 `docs/e2e.md`。
- [ ] **Step 3**：`go vet ./...`、`go test ./...`、三個 GOOS 編譯 → commit `docs: 手冊補上交流、日誌、定時、Telegram、背景服務`。
