# AI 辦公室：員工交流、工作日誌、定時任務、Telegram、Windows 支援

日期：2026-11-08
狀態：老闆已口頭同意四段設計，等老闆審規格檔

## 0. 目標

讓 AI 辦公室像一間真的公司：

1. 員工做事中可以問同事，也可以在公司聊天室互相 @。
2. 每位員工做了什麼都留下完整紀錄，隨時可以查。
3. 員工可以照時間自動開工。
4. 老闆出門在外用 Telegram 看進度、收通知、下指令。
5. macOS、Linux、Windows 三個平台都能用。

不做：開會討論、員工每天寫心得、LINE、公開網址、Tailscale。

## 1. 共同原則

- **有事才叫醒 AI**：沒人 @、沒人發問就不花額度。每一次叫醒 AI 都經過調度器，受 `max_parallel` 限制。
- **全部是純文字檔**：聊天、日誌、排程都放在公司資料夾，人可以直接讀。
- **跨平台**：只用 Go 標準函式庫，加上 `golang.org/x/sys`（Windows 的 Job Object 和防睡眠會用到）。不靠系統的 cron、shell 腳本或 Unix 專用的系統呼叫。
- **系統自己會講話的地方不花 AI**：開工、完成、卡住、定時任務開工這些通知由程式產生。

## 2. Windows 支援（實作步驟 1）

| 問題 | 修法 |
|---|---|
| `internal/engine/proc_unix.go` 用 process group 停掉子程序 | 新增 `proc_windows.go`：子程序放進 Job Object，設 `JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE`，停止時關閉 job |
| `internal/company/company.go:97` 用 `syscall.Kill(pid, 0)` 檢查鎖檔 | 抽成 `processAlive(pid)`，Unix 與 Windows 各一版（Windows 用 `OpenProcess` 加 `GetExitCodeProcess`） |
| `internal/cli/run.go` 監聽 `syscall.SIGTERM` | 拆成檔案：Unix 監聽 Interrupt 加 SIGTERM，Windows 只監聽 Interrupt |
| 引擎設定 `PromptVia: "arg"`（gemini、cursor） | Windows 上 `.cmd` 包裝檔的命令列上限是 8191 字。Windows 一律改用 stdin 送 prompt；某個引擎不支援 stdin 時，`doctor` 會警告 |
| `testdata/fake-engine.sh` | 改成 Go 寫的 `testdata/fakeengine/main.go`，測試前先 `go build` 再用 |
| 只有 `install.sh` | 新增 `install.ps1`：下載 zip，放到 `%LOCALAPPDATA%\Programs\ai-office`，再加進使用者的 PATH |
| `.goreleaser.yaml` 只有 darwin、linux | 加 windows amd64、arm64，用 zip 打包 |

驗收：新增 `.github/workflows/test.yml`，在 `macos-latest`、`ubuntu-latest`、`windows-latest` 跑 `go vet ./...` 和 `go test ./...`，三個都要過。

## 3. 員工交流（實作步驟 2）

### 3.1 公司聊天室

**儲存**：`chat/YYYY-MM-DD.jsonl`，一行一則訊息：

```json
{"id":"20261108-0001","ts":"2026-11-08 09:12:03","from":"engineer","text":"@designer 按鈕要什麼顏色？","reply_to":"","thread":"20261108-0001","task":"T0012","kind":"chat"}
```

- `from`：角色代號、`boss` 或 `system`。
- `kind`：`chat` 是一般發言；`system` 是系統通知；`ask`、`answer` 是做事中發問的問與答。
- `thread`：一串對話的第一則訊息編號，用來算接力次數。
- 寫入時加鎖。`internal/chat` 套件提供 `Append`、`Recent(n)`、`Since(id)`、`Thread(id)`。

**系統通知**：調度器在開工、完成、卡住、等老闆、交接、定時任務開工時寫一則 `kind: system`，不花 AI。

**@ 叫醒**：
- 調度器每次 Tick 讀新訊息，找出 `@角色代號`（必須是名冊裡的角色）。
- 每個被 @ 的角色開一個「聊天回覆」任務：`kind: chat-reply`、`role` 是被 @ 的人、`chat_msg` 是原訊息編號。
- 聊天回覆任務：只讀、逾時 5 分鐘、不跟同專案改檔任務搶位置，但算進 `max_parallel`。
- prompt 內容：角色說明、公司規則、這串對話全文、最近 30 則聊天。輸出格式是 `===OFFICE-CHAT===` 區塊，裡面只有回覆文字。系統把回覆寫回聊天室，`reply_to` 填原訊息。
- 回覆裡又 @ 別人，就照同樣規則繼續。

**上限**（寫在 `office.json`，可以改）：
- `chat_thread_max: 5`：同一串對話最多叫醒 5 次。
- `chat_daily_max: 30`：全公司每天最多叫醒 30 次，以本地時間 00:00 為界重算。
- 超過時寫一則系統訊息「已達上限，等老闆開口」，不開任務。老闆發的訊息不受 thread 上限限制，會重新開一串。

**發言入口**：`office chat "<訊息>"`、`office chat --tail 20`、網頁側欄的聊天輸入框、Telegram。

### 3.2 做事中發問

**回報格式**：多一個區塊，放在回報區塊裡面：

```
===OFFICE-REPORT===
result: asking
summary: 需要確認按鈕顏色
===ASK===
to: designer
登入頁的主要按鈕要用什麼顏色？品牌色還是灰色？
===END===
```

**流程**：
1. 調度器解析到 `result: asking`，在這個任務的 `asks` 計數加 1。
2. 計數 ≤ `ask_max`（預設 3）時：開一個問題任務（`kind: question`、`role` 是 `to`、只讀、逾時 10 分鐘），原任務狀態改成 `waiting`，`after` 加上問題任務編號。問題同時以 `kind: ask` 寫進聊天室。
3. 問題任務的回報 `summary` 和內文就是答案，以 `kind: answer` 寫進聊天室，同時寫進原任務的「討論」區段。
4. 問題任務完成後，原任務因為 `after` 都完成，自動回到待派。
5. 計數超過 `ask_max` 時，原任務改成 `needs-boss`，問題轉給老闆。
6. `to` 不在名冊時，原任務改成 `needs-boss`，討論區段寫明「沒有這個角色」。

**新狀態**：`board.Waiting = "waiting"`，中文「等回答」。`Open()` 視為未結束；`office status` 顯示「等 designer 回答」。

### 3.3 接續原本的對話

- `config.Engine` 新增：
  - `SessionArgs []string`：開工時帶的參數，`{session}` 會換成對話編號。
  - `ResumeArgs []string`：接續時用的完整指令，`{session}` 會換成對話編號。
- 預設值：
  - claude：`SessionArgs: ["--session-id", "{session}"]`，`ResumeArgs` 是在原本指令後加 `--resume {session}`。
  - codex：`ResumeArgs: ["codex","exec","resume","{session}","-"]`，實作時用真的 Codex 確認語法；確認不了就留空。
  - gemini、cursor：留空，代表不支援接續。
- 任務檔頭新增 `session:`。開工時產生 UUID 寫進去。
- 任務從 `waiting` 回到待派時，若引擎支援接續而且有 `session`，就用 `ResumeArgs`。這時 prompt 只送「同事的回答」加上回報格式提醒，不重送整份交代。
- 接續失敗（指令結束碼不是 0，而且沒有回報區塊）時，自動退回用完整 prompt 重新開工一次，討論區段記一行「接續失敗，重新開始」。

## 4. 工作日誌（實作步驟 3）

- 每次執行完寫 `log/runs/YYYY-MM-DD/<任務編號>-<角色>-<第幾次>.md`：

```markdown
---
task: T0012
project: shop
role: engineer
engine: claude
session: 7f3c...
kind: work
start: 2026-11-08 09:00:12
end: 2026-11-08 09:14:40
result: asking
changed: src/login.ts, src/login.test.ts
---

## 交代（或：接續內容）
...

## 完整輸出
...
```

- 指令：
  - `office log`：今天全公司，一行一次執行，依時間排序。
  - `office log <角色>`：這位員工最近 7 天。
  - `office log <任務編號>`：這個任務整條交接鏈的所有執行、問答、相關聊天，依時間排。
  - `office log --date 2026-11-07`：指定日期。
  - `office log --full <檔名>`：印出完整內容。
- 網頁：點員工或任務，側欄顯示上面同樣的內容。新增 API `/api/log?role=` 與 `/api/log?task=`。
- 保留天數：`log_days`（預設 30）。`office run` 啟動時和每天 00:05 刪掉超過天數的日期資料夾，聊天紀錄 `chat/` 用同樣的規則。

## 5. 定時任務（實作步驟 4）

- 儲存：公司資料夾 `schedules.json`：

```json
[{"id":"S001","cron":"0 9 * * 1-5","project":"shop","role":"researcher","title":"查競品","body":"...","then":[],"paused":false,"last_run":"2026-11-07 09:00","last_task":"T0040"}]
```

- 時間格式：5 欄 cron（分 時 日 月 週），支援 `*`、數字、`,`、`-`、`*/n`。週日可以寫 0 或 7。自己寫解析器，放在 `internal/schedule`。
- 指令：`office schedule add --cron C --project P --role R --title T [--body|--body-file] [--then a,b]`、`list`、`pause ID`、`resume ID`、`remove ID`、`run ID`（馬上跑一次）。
- `office run` 每次 Tick 檢查：從 `last_run` 之後到現在，有到點的時間就開一個一般任務，`created_by: schedule:S001`，並寫一則聊天系統訊息。
- 錯過的不補跑：`office run` 啟動時，把每個排程的 `last_run` 設成「現在」之前最近的到點時間，日誌記「錯過 N 次」。
- 上一次開的任務（`last_task`）還沒結束時，這一次跳過，日誌記「上次還沒做完，跳過」。
- 時區：電腦本地時區。
- CEO 的說明檔（`assets/templates/*.md`）加入定時任務的指令用法，老闆可以直接叫 CEO 設定。

## 6. Telegram 機器人（實作步驟 5）

**設定**：`office telegram setup`
1. 提示老闆找 @BotFather 建機器人，貼上 token。
2. 呼叫 `getMe` 驗證 token。
3. 提示老闆用手機傳 `/start`。等到第一個 `/start`，記下 `chat_id` 和 `user_id`，回覆「已綁定」。
4. 寫進 `secrets.json`：`{"telegram":{"token":"...","chat_id":123,"user_id":456}}`。Unix 上權限 0600。公司資料夾有 `.gitignore` 就加一行 `secrets.json`，沒有就新建。

**連線**：`office run` 開一個 goroutine 用 `getUpdates` 長輪詢（timeout 30 秒）。網路錯誤時依 2、4、8……秒退避重試，最長 60 秒。`user_id` 不符的訊息一律忽略。

**推送給老闆**：
- 任務進入 `needs-boss`：馬上推送，附任務編號、專案、摘要。訊息編號和任務編號的對照存在 `log/telegram-map.json`。
- 聊天室：預設只推 `system` 類的完成、卡住、等老闆；`/mute` 全部靜音、`/unmute` 恢復、`/verbose` 推所有聊天。
- 每日日報：`telegram_daily: "09:00"`，由程式產生，內容是昨天完成的任務、正在跑的、等老闆的、今天會觸發的定時任務。

**老闆傳來的訊息**：

| 輸入 | 動作 |
|---|---|
| 一般文字 | 以 `from: boss` 寫進聊天室（@ 規則照常） |
| 回覆某則「等老闆」通知 | 等同 `office task reply <編號> <文字>` |
| `/status` | `office status` 的內容 |
| `/log <角色或任務>` | `office log` 的摘要，每則最多 3500 字，超過就截斷並提示用電腦看 |
| `/approve <編號>`、`/cancel <編號>`、`/retry <編號>` | 同名指令 |
| `/schedule` | 定時任務清單 |
| `/help` | 指令說明 |

- 指令邏輯直接呼叫 `internal/cli` 裡現有的函式，不另外複製一份。輸出用純文字送出，不用 Markdown 解析，避免特殊字元出錯。

## 7. 背景服務與防睡眠（實作步驟 6）

- `office service install|uninstall|status`：
  - macOS：寫 `~/Library/LaunchAgents/com.ai-office.run.plist`，`RunAtLoad`、`KeepAlive`，再執行 `launchctl bootstrap gui/<uid>`。
  - Linux：寫 `~/.config/systemd/user/ai-office.service`，執行 `systemctl --user enable --now`，並提示 `loginctl enable-linger` 可以在登出後繼續跑。
  - Windows：用 `schtasks /Create /SC ONLOGON` 建立工作，執行 `office run --no-console`。
  - 服務的工作目錄是公司資料夾，同時設 `OFFICE_HOME`。輸出寫到 `log/service.log`。
- 防睡眠（`office run` 執行期間，有任務在跑或 Telegram 有開時）：
  - macOS：啟動子程序 `caffeinate -i -w <office 的 pid>`。
  - Linux：有 `systemd-inhibit` 就用 `systemd-inhibit --what=sleep` 包住；沒有就在 `doctor` 提示。
  - Windows：呼叫 `SetThreadExecutionState(ES_CONTINUOUS | ES_SYSTEM_REQUIRED)`。
  - 設定 `prevent_sleep: true`（預設開）。
- `office doctor` 新增檢查：服務有沒有裝、有沒有在跑；Telegram token 有沒有效；防睡眠有沒有生效。

## 8. 網頁設定（每個步驟各自做好自己的網頁部分）

原則：**能用指令改的設定，網頁都能改**。老闆不用碰終端機或 `office.json`。

- **設定面板**：網頁右上角加「設定」按鈕，打開後是一個表單。表單由後端 `config.Settings` 清單自動產生：有選項的顯示下拉，數字顯示數字框，旁邊顯示中文說明。
  - 新增 API `GET /api/settings`，回傳每個項目的 `key`、`label`、`choices`、`value`。`POST /api/settings` 沿用現有的。
  - 這次新增的設定都登記進 `config.Settings`：`chat_thread_max`、`chat_daily_max`、`ask_max`、`log_days`、`telegram_daily`、`prevent_sleep`。
  - 以後新增設定只要登記進清單，網頁自動出現。
- **定時任務頁**：列出所有排程，下一次執行時間、上次開的任務、狀態。可以新增（專案、角色用下拉選；時間除了 cron，也提供「每天／每週幾／每小時」的簡易選法，自動轉成 cron）、暫停、恢復、刪除、馬上跑一次。API：`GET/POST /api/schedules`、`POST /api/schedules/<id>/<動作>`。
- **Telegram 設定**：設定面板裡一區。貼上 token → 按「驗證」 → 畫面顯示「請用手機傳 /start 給 @機器人名稱」 → 綁定成功後顯示帳號名稱。另外有「解除綁定」和「傳一則測試訊息」按鈕。token 送出後網頁只顯示末 4 碼。API：`POST /api/telegram/setup`、`GET /api/telegram/status`、`POST /api/telegram/test`、`POST /api/telegram/unbind`。
- **背景服務**：設定面板裡一區，顯示「已安裝／執行中」，有安裝、移除按鈕，結果跟 `office service` 指令相同。
- **聊天室**：網頁側欄加「聊天」分頁，可以看、可以發言、可以 @ 員工。
- **工作日誌**：見第 4 節，點員工或任務就看得到。
- **安全**：所有會修改設定的 API 沿用現有的同源檢查（`sameOrigin`）；網頁只聽 127.0.0.1，不開到外網。

## 9. 錯誤處理

| 狀況 | 處理 |
|---|---|
| 聊天回覆或問題任務逾時、沒有回報區塊 | 聊天室寫「<角色> 沒有回應」；問題任務改成 `blocked`，原任務轉 `needs-boss` |
| `chat/*.jsonl` 有壞掉的行 | 跳過那一行，日誌記一筆，不中斷 |
| `schedules.json` 格式錯 | `office run` 照常跑但不排程，`doctor` 和聊天室都提示 |
| cron 字串不合法 | `schedule add` 直接報錯，說明正確格式 |
| Telegram token 失效 | 停止輪詢，聊天室寫系統訊息，`doctor` 顯示 ✗ |
| 接續對話失敗 | 見 3.3，退回完整重跑一次 |

## 10. 測試

- 全部用 Go 寫的假引擎，不花 AI 額度。假引擎依環境變數照劇本輸出：回報、聊天回覆、發問、接續。
- 各套件單元測試：`chat`（寫入、讀取、thread 計數、壞行）、`schedule`（cron 解析、下一次時間、錯過、跳過）、`report`（ASK 區塊）、`handoff`（asking → waiting → 回待派、超過上限轉老闆）。
- 整合測試（`internal/cli/e2e_test.go` 擴充）：
  1. 工程師發問 → 設計師回答 → 工程師用接續模式完成 → 審查員通過。
  2. 老闆在聊天室 @ 工程師 → 工程師回覆裡 @ 設計師 → 第 6 次被擋下。
  3. 定時任務到點開任務；上一次沒做完時跳過。
  4. 日誌檔案存在、`office log T…` 列出整條鏈。
- Telegram：用 `httptest` 假裝 Telegram API，測綁定、推送、回覆對應任務、陌生人被忽略、斷線重試。
- 網頁：`GET /api/settings` 列出所有登記項目；改值後寫回 `office.json`；定時任務 API 新增、暫停、刪除；Telegram API 用假伺服器測綁定流程；跨來源請求被拒。
- 背景服務：測試只驗證產生的 plist、unit、schtasks 參數內容，不真的安裝。
- 三平台 GitHub Actions 全過才算完成。
- 實機驗收：Mac 上用 Claude 跑情境 1，Telegram 收得到通知並能回覆，結果寫進 `docs/e2e.md`。
