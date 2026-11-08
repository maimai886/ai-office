# AI Office 使用手冊

AI Office 把你電腦上的 AI 命令列工具（Claude Code、Codex、Gemini、Cursor）當成一間公司的員工。你只跟 CEO 講要做什麼，CEO 開任務，`office run` 把任務派給對的員工，員工做完自動交接給下一位，需要你決定時停下來等你。

## 1. 需要什麼

- macOS、Linux 或 Windows 10 以上。
- 至少一個已經登入、可以用的 AI 命令列工具：`claude`、`codex`、`gemini` 或 `cursor-agent`。
- 不用裝 Python、Node 或其他執行環境。
- 專案建議都放在 git 裡，員工改了什麼才看得出來。

## 2. 安裝

```bash
curl -fsSL https://raw.githubusercontent.com/maimai886/ai-office/main/install.sh | sh
```

macOS 或 Linux 用上面這行，腳本會判斷平台，把 `office` 放進 `~/.local/bin`。

Windows 在 PowerShell 執行：

```powershell
irm https://raw.githubusercontent.com/maimai886/ai-office/main/install.ps1 | iex
```

腳本會把 `office.exe` 放進 `%LOCALAPPDATA%\Programs\ai-office`，並加進使用者的 PATH。加完後重新開一個終端機視窗。

也可以到 GitHub Releases 下載對應平台的壓縮檔（Windows 是 zip），解開後自己放進 PATH。

確認裝好：

```bash
office --version
```

`~/.local/bin` 不在 PATH 時，把 `export PATH="$HOME/.local/bin:$PATH"` 加進 `~/.zshrc`。

macOS 擋下手動下載的檔案、說「無法驗證開發者」時，執行：

```bash
xattr -d com.apple.quarantine ~/.local/bin/office
```

## 3. 建立公司（只做一次）

```bash
office init
```

精靈會依序問：

1. 公司資料夾放哪裡（預設 `~/ai-company`）。
2. 公司名稱。
3. 偵測到哪些 AI 工具，員工預設用哪一個。
4. CEO 加新員工前要不要先問你（預設：要）。
5. 同時最多幾個員工在跑（預設 2）。

不想回答問題可以一次給完：

```bash
office init --dir ~/ai-company --name 我的公司 --engine claude --hiring ask --parallel 2 --yes
```

完成後公司資料夾裡有：

| 檔案 | 用途 |
|---|---|
| `office.json` | 公司設定 |
| `AGENTS.md`、`CLAUDE.md`、`GEMINI.md` | CEO 的工作說明，各家 AI 工具會自動讀 |
| `rules.md` | 所有員工都要遵守的公司規則 |
| `roles/` | 員工名冊，一開始只有 CEO |
| `workflows/` | 流程範本（寫程式、先研究再做、寫文章） |
| `board/` | 任務板，每個任務一個檔案 |
| `log/` | 每次執行的紀錄 |

`office` 找公司資料夾的順序：環境變數 `OFFICE_HOME` → 目前資料夾往上找 `office.json` → `~/ai-company`。

## 4. 登記專案

```bash
office project add ~/code/shop --name shop --priority high --notes "接案，客戶 A"
office project add ~/code/blog
office project list
```

一次登記一個資料夾底下的所有專案，會逐一問要不要加入：

```bash
office project scan ~/code
```

## 5. 寫公司規則（建議）

編輯公司資料夾的 `rules.md`，例如：

```markdown
- 用繁體中文回報。
- 測試資料庫一次只能一個專案重置。
- 接案專案優先。
```

## 6. 開工

開一個終端機視窗，讓調度器一直跑：

```bash
office run
```

畫面會印出派工和回報。辦公室網頁在 `http://127.0.0.1:8790`，可以看到每位員工在做什麼。不要網頁就加 `--no-web`，換埠號用 `--port`。

網頁右上角的「設定」按鈕會打開設定抽屜，裡面有一般設定、定時任務、Telegram、背景服務四塊。側欄有「聊天」分頁，點員工或任務可以看工作日誌。後面每一節都會寫網頁上的對應位置。

## 7. 跟 CEO 講話

再開一個終端機視窗，在公司資料夾開 AI 對話，這個對話就是 CEO：

```bash
cd ~/ai-company
claude          # 或 codex、gemini
```

也可以直接在網頁側欄的「聊天」分頁對員工講話，見第 10 節。

直接講你要什麼：

> shop 的登入頁加上忘記密碼；blog 的首頁載入太慢，先查原因再修。

CEO 會開任務、排好交接順序，`office run` 就會派出去。

## 8. 看進度

```bash
office status
```

```
專案  狀態    目前作業                                    待決策事項
shop  執行中  審查員（codex）：忘記密碼，已執行 3 分鐘        —
blog  待決策  —                                           T0011：研究員找到 2 個方案，請選 A 或 B
```

狀態有：閒置、佇列中、執行中、受阻、待決策。下面還會列出所有等你決定的任務。也可以打開辦公室網頁，或直接問 CEO「現在進度如何」。

## 9. 處理「等老闆」

員工需要你決定、或檢查來回太多輪時，任務會停在「等老闆」。

```bash
office task show T0011                 # 看全文
office task reply T0011 "用方案 A"      # 回覆後任務回到待派
office task approve T0011              # 直接通過，流程繼續
```

或直接跟 CEO 說「T0011 用方案 A」。

網頁上：側欄「待決策／活動紀錄」分頁只列出等老闆的任務，並附上可以複製的指令：要確認的任務附 `office task approve` 與 `office task reply`，其他任務只附 `office task reply`。網頁本身不能回覆。在手機上回覆要用 Telegram，直接回覆機器人推來的「【等你決定】」那則訊息，見第 15 節。

## 10. 聊天室與發問

員工之間的對話都在公司聊天室，你也可以直接加入。

網頁上：側欄的「聊天」分頁就是聊天室，在輸入框打字送出就是以老闆身分發言。

指令版：

```bash
office chat "@engineer 登入頁做到哪了"   # 以老闆身分發言，@代號 叫人
office chat --tail 20                    # 看最近 20 則
office chat --thread 20261108-0003       # 看同一串對話
```

- 被 @ 到的員工會開一個「回覆聊天」任務，在下一輪排程時回覆，回覆裡再 @ 別人就會繼續傳下去。
- 同一串對話最多來回 `chat_thread_max` 次，預設 5，一天最多 `chat_daily_max` 次，預設 30，同一串到了單串上限，聊天室會出現系統訊息，這一串就停下來，你的下一則新訊息會開新的一串。每天的上限對所有人都算，包括老闆說的話，到了會出現「今天聊天次數已達 N 次上限」，隔天才重新計算。
- 員工做事做到一半不確定時可以發問。任務會變成「等回答」，被問的人收到問題任務，答完後原來的員工接著做。`office status` 的「目前作業」會顯示「工程師 等 設計師 回答」。
- 同一個任務最多發問 `ask_max` 次，預設 3，問題沒人答出來就轉成「等老闆」。
- 接續原本的對話靠引擎設定的 `session_args` 和 `resume_args`。這兩項是附加在一般指令後面的參數，不是完整指令，`{session}` 會換成對話代號。接續失敗時任務會自動用完整交代重新開始。

## 11. 工作日誌

網頁上：在辦公室裡點一位員工，側欄會出現「工作日誌」，列出他最近 7 天的執行。點一個任務或有任務在跑的專案，看到的是這個任務整條交接鏈。點其中一筆會打開完整內容。

每次員工做事，完整過程都會存成一個檔：`log/runs/2026-11-08/T0012-engineer-1.md`。檔名最後的數字是這個任務這位員工的第幾次執行，重啟排程器也不會覆蓋舊的。

檔案分三塊。最上面是檔頭，寫任務、專案、角色、AI、對話代號、種類、開始與結束時間、結果和改了哪些檔。接著是「交代」，接續做的那次叫「接續內容」。最後是「完整輸出」。

指令版：

```bash
office log                          # 今天全公司，一行一次執行
office log engineer                 # 工程師最近 7 天
office log T0012                    # 這個任務整條交接鏈，含問答和相關聊天，依時間排
office log --date 2026-11-07        # 指定日期
office log --full T0012-engineer-1.md   # 印出完整內容
```

一行長這樣：`09:00–09:14 T0012 工程師 claude 完成 改了 2 個檔`，後面接檔名，方便複製給 `--full`。

- `--full` 可以給檔名，也可以給路徑，但路徑必須在 `log/runs` 底下。
- 保留天數由 `log_days` 決定（預設 30）。`office run` 啟動時，以及之後每天過了 00:05，會刪掉超過天數的日誌和聊天紀錄。想留久一點：`office config set log_days 90`。

## 12. 定時任務

固定時間要做的事，設一次就會自動開任務。時間用五欄 cron：分 時 日 月 週。

網頁上：右上角「設定」按鈕，抽屜裡的「定時任務」可以新增、暫停、恢復、馬上執行和刪除。

指令版：

```bash
office schedule add --cron "0 9 * * 1-5" --project shop --role researcher --title "查競品" --body "看對手本週價格" --then reviewer
office schedule list               # S001  週一到週五 09:00  shop  研究員  查競品  下次 11/09 09:00
office schedule pause S001         # 暫停，列表會標 [暫停]
office schedule resume S001        # 恢復，暫停期間的不補跑
office schedule run S001           # 馬上開一個任務，不影響原本的時間表
office schedule remove S001
```

- 寫法：`*` 每個、`5` 數字、`1,3` 多個、`1-5` 範圍、`*/15` 每隔幾分鐘。週日寫 0 或 7。
- 要開著 `office run` 才會到點開任務，時間是電腦的本地時區。
- 排程器沒開的時間錯過了不補跑，啟動時聊天室會寫「錯過 N 次」。
- 上一次開的任務還沒結束，這次會跳過，聊天室會寫「上次還沒做完，這次跳過」。
- 也可以直接跟 CEO 說，它會幫你設定。

## 13. 員工

一開始只有 CEO。要新員工時，跟 CEO 說要什麼樣的人，或自己加：

```bash
office role list --library            # 看角色範本庫
office role add writer                # 開職務研究任務
office role add translator --desc "中英翻譯"   # 範本庫沒有的角色也可以
office role approve writer            # 研究完成後核准，正式加入
office role import <檔案或網址>         # 匯入別人分享的角色
office role remove writer             # 移除，角色檔移到 roles/retired/，不刪除
```

角色範本庫有：CEO、設計師、編輯、工程師、職務研究員、研究員、審查員、測試員、驗證員、寫手。

`role add` 會先開一個職務研究任務，職務研究員調查這個職務實際怎麼做事，寫好角色檔；範本庫有的角色會拿範本當參考。`hiring` 是 `ask` 時要你 `role approve` 才加入，是 `auto` 時研究完直接加入。

## 14. 手動開任務，不經過 CEO

```bash
office task add --project shop --role engineer --then reviewer,boss \
  --title "加忘記密碼" --body "登入頁加忘記密碼連結，寄重設信"
```

| 參數 | 意思 |
|---|---|
| `--then a,b,boss` | 做完依序交給誰；`boss` 代表最後給你確認 |
| `--workflow W` | 直接套流程範本，例如 `code-change` |
| `--after T0001,T0002` | 等這些任務完成才開始 |
| `--engine codex` | 這個任務指定用哪家 AI |
| `--body-file 檔案` | 任務內容從檔案讀，`-` 代表從標準輸入讀 |

存一個自己的流程範本：

```bash
office workflow save my-flow --title "寫完先審再給我" --steps engineer,reviewer,boss
office workflow list
```

## 15. Telegram

用手機看進度、回覆等老闆的任務、在聊天室發言。

網頁上：右上角「設定」按鈕，抽屜裡的「Telegram」可以貼 token、驗證、看綁定狀態、改通知模式、送測試訊息和解除綁定。網頁就是由 `office run` 提供的，所以在網頁上設定不需要先停掉它。

**第一次設定，指令版**

1. 在 Telegram 搜尋 `@BotFather`，傳 `/newbot`。
2. 依指示取名字，帳號名稱要以 `bot` 結尾，例如 `my_office_bot`。
3. BotFather 會給一串 token，長得像 `123456789:ABC-DEF...`，複製下來。
4. 用指令設定前先停掉 `office run`，在它的視窗按 Ctrl-C。
5. 電腦上執行 `office telegram setup`，貼上 token。
6. 畫面出現「請用手機傳 /start 給 @你的機器人」後，5 分鐘內在手機上找到它傳 `/start`。要私訊機器人，不要在群組裡傳 /start，群組裡的 /start 不會被接受。
7. 手機收到「已綁定」就完成。之後開著 `office run`，機器人就會一起運作。

token 存在公司資料夾的 `secrets.json`，在 macOS 和 Linux 上權限是 0600，只有你能讀，也會自動加進 `.gitignore`。畫面上只會顯示末 4 碼。員工回覆聊天時在空的 `log/chat-work` 資料夾裡跑，看不到這個檔。

```bash
office telegram status    # 機器人名稱、是否綁定、token 末 4 碼、通知範圍、日報時間
office telegram test      # 送一則「AI 辦公室測試訊息」到手機
office telegram unbind    # 解除手機綁定，token 保留；重新綁定再跑一次 setup
```

**手機上能做的事**

| 傳什麼 | 做什麼 |
|---|---|
| 一般文字 | 以老闆身分送到聊天室，@ 規則照常 |
| 回覆一則「【等你決定】」通知 | 等於 `office task reply 編號 文字` |
| `/status` | 各專案狀態 |
| `/log`、`/log engineer`、`/log T0012` | 工作日誌，太長會截斷，完整內容到電腦上看 |
| `/approve T0012`、`/cancel T0012`、`/retry T0012` | 同名指令 |
| `/schedule` | 定時任務清單 |
| `/mute`、`/unmute`、`/verbose` | 聊天室通知：全部靜音、只推重要的、全部都推 |
| `/help` | 指令說明 |

只有綁定的那支手機帳號傳的訊息會被處理，其他人傳的一律不理。

**機器人會主動推送**

- 任務變成等老闆：馬上推「【等你決定】」，直接回覆那則訊息就是回覆任務。同一個任務只推一次，重開 `office run` 也不會重推。
- 聊天室：預設只推系統訊息裡的完成、受阻、等老闆、失敗。`/mute` 之後聊天室都不推，但等老闆的任務仍然會推。
- 每日日報：預設每天 09:00，內容是昨天完成的任務、正在跑的、等你決定的、今天會觸發的定時任務。改時間 `office config set telegram_daily 08:30`，不要日報就設成空字串。

token 失效時機器人會停下來，聊天室會出現「Telegram token 失效，請重新設定」，請重新執行 `office telegram setup`。網路斷線會自動重試，間隔從 2 秒逐步拉長到最多 60 秒，不用處理。

## 16. 背景服務

想讓 `office run` 在登入後自動執行，裝成背景服務。

網頁上：右上角「設定」按鈕，抽屜裡的「背景服務」可以安裝、看狀態和移除。

指令版：

```bash
office service install     安裝並立刻啟動
office service status      看有沒有在跑
office service uninstall   停止並移除
```

- macOS：寫入 `~/Library/LaunchAgents/com.ai-office.run.plist`，登入後自動執行，掛掉會自動重開。
- Linux：寫入 `~/.config/systemd/user/ai-office.service`。想在沒登入時也執行，另外執行一次 `loginctl enable-linger $USER`。
- Windows：建立名為 AIOffice 的排程工作，登入時執行，不會留黑視窗。
- 服務會記住安裝當下的 PATH，所以要先在找得到 claude 等 AI 指令的終端機裡安裝；之後新裝了 AI 指令，重新執行一次 `office service install`。
- 安裝時如果前景已經有 `office run` 在跑，背景服務會每 30 秒再試一次，等你關掉前景那個就自動接手。
- 服務的輸出都在 `log/service.log`，每次服務啟動時超過 5MB 會改名成 `service.log.1`，只留一份舊的。
- `office doctor` 會顯示服務有沒有安裝、有沒有在跑。

**防睡眠**

設定項目是 `prevent_sleep`，網頁上在「一般設定」。預設開啟。`office run` 只在有任務正在執行，或 Telegram 已綁定時擋住電腦睡眠，兩者都沒有就放開。macOS 用 caffeinate，Linux 用 systemd-inhibit，沒安裝會警告一次，Windows 用系統的執行狀態設定。不想擋就執行 `office config set prevent_sleep false`。

## 17. 其他常用指令

| 指令 | 做什麼 |
|---|---|
| `office task list [--project shop] [--status todo] [--all]` | 列任務 |
| `office task cancel T0007` | 取消，正在跑的會停掉 |
| `office task retry T0007` | 失敗或卡住的任務重跑 |
| `office project remove shop` | 取消登記，不刪專案檔案 |
| `office config get` | 看所有設定 |
| `office config set max_parallel 3` | 改設定 |
| `office chat "@engineer 進度如何"` | 在聊天室以老闆身分發言，見第 10 節 |
| `office chat --tail 20` | 看聊天室最近 20 則 |
| `office log [角色代號或 T編號]` | 查工作日誌，見第 11 節 |
| `office schedule list` | 列定時任務，另有 add、pause、resume、remove、run，見第 12 節 |
| `office telegram status` | 看 Telegram 綁定狀態，另有 setup、test、unbind，見第 15 節 |
| `office service status` | 看背景服務有沒有在跑，另有 install、uninstall，見第 16 節 |
| `office doctor` | 檢查設定、AI 工具、專案資料夾是否都正常 |

常用設定如下，網頁上在「設定」按鈕裡的「一般設定」，用 `office config get` 看完整清單：

| 設定 | 預設 | 意思 |
|---|---|---|
| `company_name` | 建立時填的名稱 | 公司名稱 |
| `projects_root` | 空 | 網頁加入專案時預設列出的資料夾 |
| `max_parallel` | 2 | 同時最多幾個員工在跑 |
| `hiring` | ask | 加新員工前要不要先問你；`auto` 直接加 |
| `default_engine` | claude | 員工預設用哪家 AI |
| `max_rounds` | 3 | 檢查沒過最多退回幾輪，超過就等老闆 |
| `task_timeout_minutes` | 30 | 單一任務最多跑多久 |
| `project_mode` | serial | 同專案任務一個一個跑；`parallel` 讓只讀角色可以同時跑 |
| `chat_thread_max` | 5 | 同一串聊天最多來回幾次 |
| `chat_daily_max` | 30 | 聊天室每天最多觸發幾次成員回覆 |
| `ask_max` | 3 | 一個任務最多向同事發問幾次 |
| `log_days` | 30 | 日誌與聊天紀錄保留天數 |
| `telegram_daily` | 09:00 | 每日日報時間，空字串代表不送 |
| `telegram_notify` | important | `all` 全部推送，`mute` 不通知 |
| `prevent_sleep` | true | 執行期間是否阻止電腦睡眠 |

## 18. 停止與移除

- 停止：在 `office run` 的視窗按 Ctrl-C。正在跑的員工會被停掉，任務回到待派。
- 移除：刪掉 `office` 執行檔。公司資料夾是你的資料，要不要刪自己決定。AI Office 不改動任何 AI 工具的全域設定。

## 19. 常見問題

| 問題 | 解法 |
|---|---|
| 任務一直是「待派」 | 跑 `office doctor`；確認 `office run` 開著、專案沒有別的任務在跑、沒超過同時上限 |
| 員工說沒權限 | 該引擎的指令權限不夠，改 `office.json` 的 `engines` |
| Windows 上任務被擋，說「是批次檔」 | 這個 AI 是 `.cmd` 或 `.bat`，prompt 放命令列會被 cmd.exe 當成指令，所以拒絕執行。改 `office.json` 的 `engines`：指令裡拿掉 `{prompt}`，`prompt_via` 改成 `stdin`。新建的公司 Windows 上 gemini 和 cursor 預設就是這樣 |
| 想讓某個任務用別家 AI | `office task add --engine codex`，或任務檔 `engine:` 填 `codex` |
| CEO 一直問要不要加人 | `office config set hiring auto` |
| 用量花太快 | `office config set max_parallel 1`，或請 CEO 排比較短的交接順序 |
