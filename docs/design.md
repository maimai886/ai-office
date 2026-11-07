# AI Office 設計書

> 版本：草稿 v0.4（2026-11-08）：辦公室改成 three.js 3D 場景、溫馨 Q 版小動物風格；加入 Cursor；MVP 先只用 Claude 驗收
> v0.3：一開始只有 CEO，員工由 CEO 依任務招募；交接流程由 CEO 每次排，不寫死
> v0.2：改成 Go 單一執行檔，使用者不用裝任何執行環境
> 狀態：等老闆審核。審核通過前不寫程式。

---

## 0. 一句話

**AI Office 讓一個人用「跟 CEO 講一句話」的方式，管理自己電腦上各種專案（程式、文件、設計、音樂…任何資料夾都行）；CEO 依工作需要招募 AI 員工（Claude、Codex、Gemini…都可以）、排好交接順序，員工之間自己交接、互相檢查，老闆只處理需要拍板的事，並在一個 pixel 辦公室畫面上看到大家在做什麼。**

### 0.1 要解決的問題

| 現在的痛點 | AI Office 的做法 |
|---|---|
| 每個專案都要自己開對話、自己交代、自己盯 | 只跟 CEO 講，CEO 派工、追進度、回報 |
| 做完要自己找人檢查、自己轉交下一個人 | CEO 開任務時就排好交接順序（例如工程師 → 審查員、寫手 → 編輯），員工自動接力，檢查不過自動退回 |
| 角色、流程寫死，只適合某一種工作 | 一開始只有 CEO；需要什麼員工 CEO 就從角色庫招，角色庫沒有就自己寫新角色 |
| 只能綁死一家 AI | 角色和任務都是純文字檔，任何 AI 命令列工具都能當員工 |
| 不知道誰在做什麼、誰在等我 | 辦公室畫面 + 一行一專案的狀態表 |
| 設定跟個人環境綁死，沒辦法給別人用 | 程式（開源）和公司資料（個人）完全分開，安裝時用精靈產生個人設定 |

### 0.2 不做什麼（刻意排除）

- 不做雲端服務、不需要帳號、不連外部資料庫：全部在本機，用檔案存。
- 不取代各家 AI 工具本身：AI Office 只負責「派工、交接、記錄、顯示」，寫程式還是交給 AI 工具。
- 不自動推送、合併、部署、對外發訊息：這些永遠要老闆點頭。
- MVP 不做：背景常駐服務、Windows 支援、各家 AI 專屬功能（子代理、hook）的整合、網頁上的操作按鈕。

---

## 1. 設計原則

1. **AI 中立**：所有角色、任務、回報都是 Markdown 檔。任何 AI 只要能「讀一段文字、在資料夾裡做事、印出文字」就能當員工。各家 AI 的差別只放在設定檔的一行指令範本。
2. **檔案就是真相**：任務板就是一個資料夾的 Markdown 檔。人、CEO、員工、調度器、辦公室畫面全部讀寫同一批檔案；不需要資料庫。打開檔案就看得懂。
3. **程式和個人資料分開**：開源的 repo 裡沒有任何個人路徑、專案名稱或帳號。個人的一切放在「公司資料夾」，由安裝精靈產生。
4. **老闆只跟 CEO 講**：其他角色老闆可以不認識。
5. **安全預設**：員工預設不能推送、不能刪資料、不能碰正式環境；只讀的角色用只讀模式執行。
6. **不寫死用途**：程式裡沒有「一定要有工程師」「一定先寫程式再審查」這種規則。角色和交接順序都是資料，由 CEO 依每件工作決定。
7. **零依賴單一執行檔**：用 Go 寫，編譯成一個檔案。使用者下載就能跑，不用裝 Python、Node 或任何執行環境；辦公室網頁也包在同一個檔案裡。

---

## 2. 名詞

| 名詞 | 意思 | 例子 |
|---|---|---|
| 老闆 | 使用這套系統的人 | 你 |
| 公司資料夾 | 放這間公司所有個人資料的資料夾：設定、任務板、紀錄、自訂角色 | `~/ai-company` |
| 專案 | 老闆電腦上的一個資料夾，登記在公司設定裡；內容不限程式 | `~/code/shop`、`~/Documents/wedding` |
| 角色 | 一種員工的工作說明（一個 Markdown 檔） | CEO、工程師、文案 |
| 角色庫 | 內建在程式裡的現成角色範本，CEO 招人時先從這裡挑 | 工程師、審查員、文案、編輯… |
| 員工名冊 | 這間公司已經招進來的角色（公司資料夾 `roles/`） | 這間公司目前有 CEO、工程師、審查員 |
| 交接順序 | 一個任務做完之後依序交給誰，CEO 開任務時排 | `工程師 → 審查員 → 老闆確認` |
| 流程範本 | 存起來重複用的交接順序 | 「改程式」＝工程師 → 審查員 |
| 任務 | 一件交給某個角色、在某個專案裡做的事（一個 Markdown 檔） | `T0007.md` |
| 引擎 | 實際幹活的 AI 命令列工具 | `claude`、`codex`、`gemini` |
| 調度器 | 一直在跑的小程式：看任務板、啟動引擎、收回報、推動流程 | `office run` |
| 辦公室 | 網頁畫面，顯示誰在做什麼 | `http://127.0.0.1:8790` |

---

## 3. 整體架構

```
                     ┌──────────────────────────────┐
  老闆 ──對話──▶  CEO（任何 AI 工具，開在公司資料夾）
                     │  寫任務檔、讀回報、整理給老闆   │
                     └──────────────┬───────────────┘
                                    │ 寫入
                                    ▼
        公司資料夾/board/  ←──────── 任務板（Markdown 檔）──────────┐
                                    │ 讀取                          │ 寫回報、開新任務
                                    ▼                               │
                     ┌──────────────────────────────┐             │
                     │ 調度器 office run              │─────────────┘
                     │ 1. 挑可以開始的任務            │
                     │ 2. 用設定的引擎在專案資料夾執行 │──▶ claude -p / codex exec / gemini -p
                     │ 3. 收回報、照流程開下一個任務   │        （在專案資料夾裡做事）
                     │ 4. 寫事件紀錄                  │
                     └──────────────┬───────────────┘
                                    │ 提供資料
                                    ▼
                     辦公室畫面 http://127.0.0.1:8790（只讀）
```

**三個程式元件**（都在同一個 `office` 指令裡）：

| 元件 | 做什麼 | 依賴什麼 |
|---|---|---|
| 指令列 `office` | init、加專案、加任務、看狀態 | 公司資料夾 |
| 調度器 `office run` | 派工、收回報、跑流程、同時提供辦公室網頁 | 公司資料夾、引擎指令 |
| 辦公室網頁 | 畫出辦公室，只讀 | 調度器提供的 `/api/state` |

---

## 4. 資料夾結構

### 4.1 程式 repo（開源的部分）

```
ai-office/
├── cmd/office/main.go      # 執行入口：office 指令
├── internal/
│   ├── cli/                # 指令列：init / project / task / status / run / doctor
│   ├── config/             # 讀寫 office.json
│   ├── board/              # 任務檔的讀、寫、解析
│   ├── runner/             # 調度器主迴圈：派工、超時、重試、鎖檔、重啟恢復
│   ├── engine/             # 把任務組成提示、呼叫 AI 工具、收輸出
│   ├── report/             # 解析員工回報區塊
│   ├── workflow/           # 交接：照任務的交接順序開下一棒、檢查不過退回
│   ├── roster/             # 員工名冊：招募、提案、核准
│   └── web/                # 辦公室網頁的 HTTP 伺服器
├── assets/                 # 用 go:embed 包進執行檔
│   ├── web/index.html      # 辦公室畫面
│   ├── web/three.min.js    # three.js（MIT），包進執行檔，不連外部網路
│   ├── library/            # 角色庫：現成角色範本（只寫工作，不含任何個人資料）
│   │   ├── ceo.md          #   唯一一開始就在職的角色
│   │   ├── engineer.md     #   工程師
│   │   ├── reviewer.md     #   審查員
│   │   ├── tester.md       #   測試員
│   │   ├── researcher.md   #   研究員
│   │   ├── verifier.md     #   驗證員
│   │   ├── writer.md       #   寫手
│   │   ├── editor.md       #   編輯
│   │   └── designer.md     #   設計師
│   ├── workflows/          # 內建流程範本：改程式、寫文章、先研究再動手
│   └── templates/          # init 用的範本：公司 AGENTS.md、規則檔
├── testdata/fake-engine/   # 假的 AI 工具，測試用（不花 AI 用量）
├── docs/
│   ├── design.md           # 本文件
│   └── manual.md           # 使用手冊（第 15 章整理出來）
├── .goreleaser.yaml        # 發布設定：一次編出各平台執行檔
├── go.mod                  # 只用 Go 標準函式庫，不引入第三方套件
└── README.md
```

**為什麼用 Go**：編譯出來是一個不依賴任何東西的執行檔；同一份程式可以編出 macOS（Intel、Apple 晶片）、Linux、Windows 版本；標準函式庫就有 HTTP 伺服器、JSON、啟動與停止外部程式所需的一切。任務板用每 2 秒掃一次資料夾的方式偵測變化，不需要第三方的檔案監看套件。

**發布方式**：
| 管道 | 使用者怎麼裝 |
|---|---|
| GitHub Releases | 下載對應平台的壓縮檔，解開就是 `office` 一個檔案 |
| Homebrew | `brew install <owner>/tap/ai-office` |
| 安裝腳本 | `curl -fsSL https://<網址>/install.sh \| sh`（自動判斷平台、下載、放進 `~/.local/bin`） |

### 4.2 公司資料夾（個人的部分，不進 repo）

```
~/ai-company/               # 位置由 init 時決定
├── office.json             # 公司設定：專案清單、引擎、流程、上限
├── AGENTS.md               # CEO 的說明（init 產生；Codex、Gemini 等工具讀這個）
├── CLAUDE.md               # 一行 @AGENTS.md（給 Claude Code）
├── GEMINI.md               # 一行 @AGENTS.md（給 Gemini CLI）
├── rules.md                # 老闆自己的公司規則（每個員工都會收到）
├── roles/                  # 員工名冊：已經在職的角色（init 時只有 ceo.md）
│   └── proposed/           # CEO 提案、等老闆核准的新角色
├── workflows/              # 這間公司的流程範本（init 時複製內建的，CEO 可以新增）
├── board/                  # 任務板：一個任務一個檔
│   ├── T0001.md
│   └── T0002.md
└── log/
    ├── events.jsonl        # 事件紀錄（給辦公室畫面和除錯）
    └── runs/T0001-1.log    # 每次執行引擎的完整輸出
```

---

## 5. 公司設定 office.json

init 精靈產生，老闆也可以手改。範例：

```json
{
  "version": 1,
  "company_name": "我的 AI 公司",
  "language": "zh-TW",
  "projects": [
    { "name": "shop", "path": "~/code/shop", "priority": "high", "notes": "接案，客戶 A" },
    { "name": "blog", "path": "~/code/blog", "priority": "normal", "notes": "" }
  ],
  "engines": {
    "claude": {
      "edit":     ["claude", "-p", "--permission-mode", "acceptEdits"],
      "readonly": ["claude", "-p", "--permission-mode", "plan"],
      "prompt_via": "stdin"
    },
    "codex": {
      "edit":     ["codex", "exec", "--sandbox", "workspace-write", "-"],
      "readonly": ["codex", "exec", "--sandbox", "read-only", "-"],
      "prompt_via": "stdin"
    },
    "gemini": {
      "edit":     ["gemini", "--approval-mode", "auto_edit", "-p", "{prompt}"],
      "readonly": ["gemini", "--approval-mode", "plan", "-p", "{prompt}"],
      "prompt_via": "arg"
    },
    "cursor": {
      "edit":     ["cursor-agent", "-p", "--force", "--output-format", "text", "{prompt}"],
      "readonly": ["cursor-agent", "-p", "--output-format", "text", "{prompt}"],
      "prompt_via": "arg"
    }
  },
  "default_engine": "claude",
  "hiring": "ask",
  "handoff": { "max_rounds": 3 },
  "limits": {
    "max_parallel": 2,
    "one_task_per_project": true,
    "task_timeout_minutes": 30,
    "retry_on_crash": 1
  },
  "web": { "host": "127.0.0.1", "port": 8790 }
}
```

### 5.1 欄位說明

| 欄位 | 說明 |
|---|---|
| `projects[].name` | 專案代號，任務檔用這個名字指專案；只能用英數和 `-` |
| `projects[].path` | 專案資料夾，可用 `~` |
| `projects[].priority` | `high` 先派；同優先度照任務建立順序 |
| `engines.*.edit` / `readonly` | 呼叫這個 AI 的指令。`readonly` 給不准改檔的角色用 |
| `engines.*.prompt_via` | `stdin`：提示從標準輸入送；`arg`：把指令裡的 `{prompt}` 換成提示 |
| `default_engine` | 員工預設用哪個 AI。角色檔或任務檔可以另外指定（見 6.1、7.1） |
| `hiring` | 招募新角色：`ask` 每次問老闆（預設）；`auto` CEO 直接招 |
| `handoff.max_rounds` | 檢查不過退回重做的上限，超過就交給老闆 |
| `limits.max_parallel` | 全公司同時最多幾個員工在跑（控制用量） |
| `limits.one_task_per_project` | 同一個專案同時只跑一個任務（避免兩個員工改同一份檔） |
| `limits.task_timeout_minutes` | 一個任務最多跑多久，超過就停掉標成失敗 |
| `limits.retry_on_crash` | 引擎非正常結束時自動重試幾次 |

> 引擎指令範本是**預設值**。MVP 開發時實測 Claude；Codex、Gemini、Cursor（需要 Cursor 的命令列工具 `cursor-agent`，跟 Cursor 用同一個帳號）等老闆裝了再實測，以實測結果為準寫進範本。加一家新的 AI = 在 `engines` 加一段，不用改程式。

---

## 6. 角色

### 6.1 角色檔格式

```markdown
---
name: reviewer
title: 審查員
mode: readonly
checks: true
engine:
summary: 檢查別人改完的程式，找會出錯的地方。只讀不改。
---

（以下是工作說明：做什麼、回報什麼、不做什麼）
```

| 欄位 | 說明 |
|---|---|
| `name` | 角色代號（英文），任務檔和交接順序用這個 |
| `title` | 顯示名稱 |
| `mode` | `edit`：可以改專案檔案；`readonly`：只能看 |
| `checks` | `true` 代表這是「檢查型」角色：回報有問題時，交接會退回上一棒重做（見 9.2） |
| `engine` | 這個角色固定用哪個 AI；留空 = 用公司的 `default_engine` |
| `summary` | 一句話，CEO 招人、派工時用來判斷 |

角色檔**只寫這個角色要做的事**，不寫任何專案、路徑、個人規則。個人規則寫在公司資料夾的 `rules.md`，執行時一起送給員工。

### 6.2 一開始只有 CEO

`office init` 建好公司時，員工名冊（公司資料夾 `roles/`）裡**只有 `ceo.md`**。其他員工都是之後依工作需要招進來的，所以這間公司長什麼樣子，完全看老闆交代過哪些工作。

### 6.3 角色從哪裡來

| 來源 | 怎麼來 | 誰決定 |
|---|---|---|
| 角色庫（內建） | 跟著程式一起發布的現成角色。第一版內建 9 個（見 6.4）；開源後別人可以投稿新角色，審過收進下一版 | 專案維護者 |
| CEO 現場寫 | 角色庫沒有合適的，CEO 依這件工作需要寫一個新角色檔 | 老闆核准（`hiring: ask`）或 CEO 直接用（`hiring: auto`） |
| 老闆自己加 | 從檔案或網址匯入別人分享的角色：`office role import <檔案或網址>`；或直接把角色檔放進 `roles/` | 老闆 |

### 6.4 第一版角色庫

| 角色 | 顯示名稱 | 模式 | 檢查型 | 做什麼 |
|---|---|---|---|---|
| `ceo` | CEO | 不由調度器執行 | — | 跟老闆對話、招人、拆工作、排交接、讀回報 |
| `engineer` | 工程師 | edit | 否 | 實際改程式、跑專案自己的測試 |
| `reviewer` | 審查員 | readonly | 是 | 讀這次的改動，找會出錯的地方 |
| `tester` | 測試員 | edit（只准新增測試檔） | 是 | 實際跑測試、操作畫面，回報沒驗到的部分 |
| `researcher` | 研究員 | readonly | 否 | 動手前查做法，列 2～3 個方案和來源 |
| `verifier` | 驗證員 | readonly | 是 | 試著推翻別人的結論 |
| `writer` | 寫手 | edit | 否 | 寫文章、文件、信件、說明 |
| `editor` | 編輯 | readonly | 是 | 檢查文字：錯字、語氣、事實、讀者看不看得懂 |
| `designer` | 設計師 | edit | 否 | 畫面、版面、配色、素材規格 |

### 6.5 招募流程

```
CEO 判斷這件工作需要「文案」
   │
   ├─ 員工名冊已經有 → 直接派工
   │
   ├─ 角色庫有 writer → office role hire writer
   │                     （hiring: ask 時先問老闆；老闆說好才複製進 roles/）
   │
   └─ 角色庫也沒有 → CEO 寫 roles/proposed/translator.md
                      office role propose translator
                      → 出現在「等老闆」清單
                      → 老闆：office role approve translator（或跟 CEO 說好）
                      → 移進 roles/，可以派工
```

招進來的角色就是這間公司的員工，之後可以一直用；老闆也可以改角色檔調整做法，或 `office role fire <name>` 解雇（移到 `roles/retired/`，不刪除）。

## 7. 任務

### 7.1 任務檔格式

`board/T0007.md`：

```markdown
---
id: T0007
title: 登入頁加上忘記密碼
project: shop
role: engineer
engine:
status: todo
then: [reviewer, boss]
after: [T0006]
parent: T0005
chain: T0005
round: 1
created: 2026-11-08 10:00
created_by: ceo
---

## 交代
要做什麼、為什麼、範圍、完成標準、不要碰什麼。

## 討論
- 2026-11-08 10:42 reviewer：密碼重設信的連結沒有過期時間。
- 2026-11-08 10:55 engineer：已加上 30 分鐘過期。

## 回報
（員工做完後由調度器寫入）
```

| 欄位 | 說明 |
|---|---|
| `id` | `T` + 四位數，調度器或 `office task add` 自動編 |
| `project` | 專案代號；研究類任務可以留空（在公司資料夾執行） |
| `role` | 交給哪個角色 |
| `engine` | 留空 = 用角色或公司預設的 AI |
| `then` | 交接順序：這個任務做完之後依序交給誰。可以是角色代號，或 `boss`（老闆確認）。空的 = 做完就結束 |
| `chain` | 同一串交接的第一個任務編號，用來把整串的討論集中在一起 |
| `status` | 見 7.2 |
| `after` | 這些任務做完才能開始 |
| `parent` | 誰開出這個任務（追溯用） |
| `round` | 第幾輪（審查退回會加一） |

欄位名稱和狀態值用英文（給程式讀、跨語言穩定）；畫面和 `office status` 顯示中文。

### 7.2 狀態

```
          ┌────────── 老闆或 CEO 補充後改回 todo ──────────┐
          ▼                                                │
todo ──▶ doing ──▶ done                                    │
  ▲        │  ├──▶ review（等審查結果）──▶ done / todo(退回) │
  │        │  ├──▶ needs-boss（要老闆決定）─────────────────┤
  │        │  └──▶ blocked（員工卡住，說明原因）────────────┘
  │        └──▶ failed（超時或引擎錯誤，重試用完）
  └── 調度器重新啟動時，發現 doing 但程式已經不在 → 重試或 failed
```

| 狀態 | 顯示 | 意思 |
|---|---|---|
| `todo` | 待派 | 等調度器派出去 |
| `doing` | 進行中 | 有員工正在做 |
| `review` | 交接中 | 自己這棒做完，等後面的人（例如等審查員檢查）|
| `needs-boss` | 等老闆 | 需要老闆拍板（例如要推送、規格不清楚） |
| `blocked` | 卡住 | 員工做不下去，回報裡寫原因 |
| `failed` | 失敗 | 超時或引擎錯誤，重試也失敗 |
| `done` | 做完 | 完成 |

### 7.3 什麼時候可以派

調度器每輪檢查 `todo` 的任務，同時符合才派：
1. `after` 裡的任務都是 `done`。
2. 專案沒有其他 `doing` 的任務（`one_task_per_project` 開著時）。
3. 全公司 `doing` 的數量小於 `max_parallel`。
4. 任務的角色在員工名冊裡（不在就標 `needs-boss`：「需要先招 writer」）。
5. 引擎指令存在（找不到就標 `blocked`，回報寫「沒安裝 codex」）。

挑選順序：專案 `priority` 高的先，再照任務編號。

---

## 8. 員工怎麼做事（調度器執行一個任務）

### 8.1 步驟

1. 把任務狀態改成 `doing`，記下開始時間和程式編號。
2. 專案是 git 資料夾時，記下目前的 `git status`。
3. 組提示（8.2），用設定的引擎在**專案資料夾**執行，輸出存到 `log/runs/T0007-1.log`。
4. 引擎結束後：
   - 從輸出找回報區塊（8.3），寫進任務檔的「回報」和「討論」。
   - 比對 `git status`，把這次改了哪些檔案附在回報後面。
   - 照回報的結果改狀態，交給流程（第 9 章）決定下一步。
5. 超時：停掉引擎，狀態 `failed`，回報寫「超過 30 分鐘」。
6. 找不到回報區塊：視為 `blocked`，回報放輸出的最後 50 行。

### 8.2 送給員工的提示

依序組成一段純文字：

```
[角色工作說明]        ← roles/engineer.md 的內容
[公司規則]            ← 公司資料夾 rules.md
[這次的任務]          ← 任務檔全文（含交代與之前的討論）
[相關任務的回報]       ← parent 與 after 任務的回報（例如審查員的意見）
[回報方式]            ← 固定說明：做完要印出回報區塊，格式如 8.3
```

專案自己的 `AGENTS.md`、`CLAUDE.md` 等，由各家 AI 工具在專案資料夾執行時自動讀取，不用另外送。

### 8.3 回報區塊（員工輸出的最後一段）

```
===OFFICE-REPORT===
result: done
summary: 忘記密碼功能完成，連結 30 分鐘過期
---
詳細回報：做了什麼、驗證了什麼、沒驗到什麼。
===NEW-TASK===
role: tester
title: 實際測試忘記密碼流程
---
交代內容……
===END===
```

| 欄位 | 值 |
|---|---|
| `result` | `done`、`blocked`、`needs-boss` |
| `summary` | 一句話，顯示在狀態表和辦公室泡泡 |
| `issues` | 只有檢查型角色要寫：找到幾個問題；`0` 代表通過（見 9.2） |
| `NEW-TASK` | 可以有零到多個；員工要請別的角色幫忙時用。調度器會在**同一個專案**開新任務，`parent` 指回這個任務 |

員工不直接寫任務板檔案（有些 AI 的沙盒不准寫專案以外的資料夾）；一律印出來，由調度器代寫。這也讓任何 AI 都能用。

---

## 9. 交接（員工之間自動接力）

這一章就是「員工互相交流、不用老闆調度」的部分。程式不規定誰接誰，**交接順序寫在任務的 `then` 欄位，由 CEO 每次依工作排**。

### 9.1 怎麼接力

```
CEO 開任務：role: writer，then: [editor, boss]
   │
   ▼
寫手做完（result: done）
   │  then 還有人 → 開下一棒任務給 editor，原任務改成「交接中」
   ▼
編輯檢查
   ├─ 沒問題 → 下一棒是 boss → 原任務改成「等老闆」，請老闆確認
   │                         老闆確認後 → 整串 done
   └─ 有問題（檢查型角色回報 issues > 0）
         → 退回：開修正任務給上一棒（writer，round + 1，附編輯的意見）
         → 修完再交給 editor
         → 超過 handoff.max_rounds 輪 → 等老闆裁決
```

規則：
1. 一棒做完、`then` 還有下一個，就開下一棒的任務；下一棒收到前面所有人的回報。
2. 下一棒是檢查型角色（`checks: true`）而且回報有問題，就退回上一棒重做，修完再回到這個檢查者。
3. `boss` 代表交給老闆確認；老闆回覆前整串停在「等老闆」。
4. `then` 走完，整串結束。

### 9.2 檢查型角色怎麼回報有沒有問題

檢查型角色的回報區塊多一個欄位：`issues: 0`（沒問題）或 `issues: 2`（有 2 個問題）。缺這個欄位時當作有問題。

### 9.3 例子

| 工作 | CEO 排的交接順序 |
|---|---|
| 修一個小 bug | `engineer → reviewer` |
| 做一個新功能 | `researcher → engineer → reviewer → tester → boss` |
| 寫婚禮邀請信 | `writer → editor → boss` |
| 換網站配色 | `designer → boss → engineer → reviewer` |
| 查某個做法可不可行 | `researcher → verifier` |

### 9.4 流程範本

常用的交接順序可以存起來，下次直接套用。範本是公司資料夾 `workflows/` 裡的檔案：

```markdown
---
name: code-change
title: 改程式
steps: [engineer, reviewer]
---
適用：要改程式碼的工作。小改動用這個；大功能前面加 researcher、後面加 tester。
```

- init 時複製內建的 3 個範本：改程式、寫文章、先研究再動手。
- CEO 開任務時可以套範本：`office task add --workflow code-change ...`，等於第一棒是 `engineer`、`then: [reviewer]`。
- CEO 排出新的順序、而且老闆覺得好用時，CEO 可以存成新範本：`office workflow save <name> --steps writer,editor,boss`。

### 9.5 討論紀錄

每一次交接，調度器都在**整串的第一個任務**（`chain`）的「討論」區加一行，例如：

```
- 10:42 editor：有 2 個問題（日期寫錯、語氣太正式）
- 10:55 writer：已修正 2 個問題
- 11:03 editor：沒有問題
- 11:03 等老闆確認
```

老闆或 CEO 打開第一個任務檔，就看得到整串來回。

### 9.6 員工主動找人

除了排好的順序，員工也可以在回報裡用 `NEW-TASK` 請別的角色幫忙，例如工程師寫「請研究員查金流 API 的退款規則」。對方不在員工名冊時，這個請求會轉給 CEO 決定要不要招人。

## 10. CEO

### 10.1 怎麼開 CEO

老闆在**公司資料夾**用任何一個 AI 工具開對話：

| 工具 | 指令 |
|---|---|
| Claude Code | `cd ~/ai-company && claude` |
| Codex CLI | `cd ~/ai-company && codex` |
| Gemini CLI | `cd ~/ai-company && gemini` |
| 其他讀 AGENTS.md 的工具 | 開在公司資料夾即可 |

公司資料夾的 `AGENTS.md`（`CLAUDE.md`、`GEMINI.md` 指向它）告訴 AI：你是 CEO，以及這間公司有哪些專案、哪些角色。

### 10.2 CEO 做的事

1. **聽懂**：老闆要什麼、做到什麼程度算完成、急不急；不清楚只問一個最關鍵的問題。
2. **找專案**：從 `office project list` 找到對應的專案；新的資料夾先請老闆確認再登記。
3. **招人**：看這件工作需要哪些角色。員工名冊沒有的，先從角色庫招（`office role hire`）；角色庫也沒有，就寫新角色提案（`office role propose`）。依 `hiring` 設定決定要不要先問老闆。
4. **排交接**：決定第一棒是誰、做完依序交給誰（`then`）。有合適的流程範本就套用。
5. **開任務**：交代寫完整（要做什麼、為什麼、範圍、完成標準、不要碰什麼）：
   ```
   office task add --project shop --role engineer --then reviewer,boss \
     --title "登入頁加上忘記密碼" --body-file -
   ```
6. **回報**：老闆問進度時跑 `office status` 或讀任務檔，整理成一個專案一行。
7. **處理等老闆**：把問題整理給老闆，老闆回答後寫回任務，任務繼續：
   ```
   office task reply T0007 "可以，用 30 分鐘過期"
   ```
8. **整理公司**：老闆覺得好用的交接順序存成流程範本；長期用不到的角色建議老闆解雇。

### 10.3 CEO 不做的事

- 不自己做專案裡的工作（改程式、寫文件都交給員工）。
- 不替老闆做決定。
- 不推送、不部署、不對外發送。

---

## 11. 辦公室畫面

### 11.1 資料來源

只讀公司資料夾（任務板 + 事件紀錄）和調度器目前在跑的員工，**不依賴任何 AI 工具的專屬功能**，所以不管員工用哪家 AI 都看得到。

`GET /api/state` 回傳：

```json
{
  "now": "2026-11-08 10:43:02",
  "company": "我的 AI 公司",
  "projects": [
    { "name": "shop", "priority": "high",
      "current": { "id": "T0008", "role": "reviewer", "engine": "codex", "title": "審查忘記密碼", "since": "10:40" },
      "counts": { "todo": 1, "doing": 1, "review": 1, "needs-boss": 0, "done": 4 } }
  ],
  "roles": [ { "name": "reviewer", "title": "審查員", "busy_in": "shop" } ],
  "needs_boss": [ { "id": "T0011", "project": "blog", "summary": "要不要換掉留言系統" } ],
  "events": [ { "ts": "10:42", "task": "T0008", "role": "reviewer", "text": "有 2 個問題" } ]
}
```

### 11.2 畫面風格

**three.js 做的 3D 溫馨 Q 版小動物辦公室**：從斜上方看下去的一間 3D 辦公室（正交相機，看起來像 2.5D），可以用滑鼠拖曳旋轉視角；有兩面牆和木頭地板，家具、牆、角色都是立體模型，有柔和的光影；奶油色牆、窗外有藍天和草地，窗光斜照在地板上；家具圓圓胖胖、顏色柔和；員工都是圓頭圓身的小動物。美術全部原創，不使用任何遊戲的角色、圖片或音樂。

| 元素 | 畫面 |
|---|---|
| 角色外觀 | 每個角色固定一種小動物和衣服顏色，例如 CEO 是打領帶的熊、審查員是拿板夾的狐狸、編輯是貓、研究員是抱著書的兔子。CEO 提案的新角色由名稱決定動物和顏色，每次都一樣 |
| 牆面 | 窗戶的天色跟著真實時間（白天藍天、傍晚橘色、晚上星星），牆上的時鐘顯示現在時間 |
| 地毯 | 每個區域一塊圓角地毯：CEO 粉色、休息區薄荷綠、專案桌米色 |
| 小動作 | 工作中：坐在桌前打字，身體輕輕晃；檢查中：站在桌邊拿板夾；休息：看書、喝咖啡（杯子冒煙）、午睡（頭上飄 z） |
| 泡泡 | 頭上的白色圓角泡泡顯示回報的一句話；要老闆處理的泡泡是橘色框 |
| 名牌 | 桌子前的圓角名牌：專案名稱 + 狀態（進行中綠色、等老闆橘色、空著米色、卡住紅色） |
| 員工名牌 | 點一下動物，顯示「審查員 · codex」和現在在做的任務 |

### 11.3 畫面配置

- **CEO 區**（左上）：熊老闆坐在大桌前；有「等老闆」的事時站起來，頭上橘色泡泡寫「等你決定 N 件」。
- **休息區**（右上）：沙發、茶几、盆栽。員工名冊裡沒在工作的角色在這裡看書、喝咖啡、午睡。剛招進來的從門口走進來；被解雇的走出去。
- **專案區**（下方）：每個專案一張桌子。有任務在跑時，負責的角色從休息區走過來坐下；交接時前一棒走回休息區、下一棒走過來。檢查不過退回時，前一棒被叫回桌前。專案多時自動換行，畫面往下延伸。
- **側欄**：「等老闆」清單、今天的動態；點專案或動物看詳細任務。

### 11.4 技術

- 用 **three.js**（MIT 授權）畫 3D 場景。three.js 的程式檔放進 repo、包進執行檔，畫面不連外部網路也能開。
- 正交相機從斜上方看，預設 45 度；拖曳可以左右旋轉，滾輪縮放。
- 所有模型用程式組出來（方塊、圓柱、球、圓錐），不需要模型檔；小動物由身體、頭、耳朵、眼睛、腮紅等基本形狀組成，依角色決定動物種類和顏色。之後要換成美術做的模型檔（glTF），只換建模函式，不動資料。
- 光線：環境光加一盞暖色主光、柔和陰影；窗外天色跟著真實時間。
- 文字（名牌、泡泡）用畫成圖片的看板，永遠面向鏡頭。
- 角色走路沿著地板路徑移動：從休息區走到專案桌、從門口走進來；走路時身體上下跳動、轉向前進方向。
- 每 2 秒向 `/api/state` 取一次資料；資料沒變時只跑動畫、不重排位置。
- 尊重系統的「減少動態效果」設定：開啟時停掉晃動與跳動，只保留位置變化。
- 舊電腦或不支援 WebGL 時，顯示文字版的狀態表。
- MVP 的畫面只看不操作；所有操作走 CEO 或 `office` 指令。

---

## 12. 安全與權限

| 項目 | 規則 |
|---|---|
| 只讀角色 | 一律用引擎的 `readonly` 指令執行 |
| 推送、合併、開 PR、部署 | 員工不准做；角色說明和公司規則都寫明；需要時回報 `needs-boss` |
| commit | MVP 員工不 commit；回報列出改了哪些檔案，由老闆決定 |
| 刪除檔案 | 角色說明要求移到垃圾桶或回報 `needs-boss` |
| 祕密資料 | 任務檔和事件紀錄不存密碼、金鑰；回報裡出現疑似金鑰的字串時遮掉 |
| 網頁 | 只聽 `127.0.0.1`，外面連不到 |
| 引擎的權限模式 | 由設定檔決定，預設用各家工具最保守、又能完成任務的模式 |

> 提醒：`edit` 模式代表 AI 可以不經詢問修改專案檔案。建議專案都放在 git 裡，出錯可以還原。安裝精靈會提醒這件事。

---

## 13. 錯誤處理

| 狀況 | 調度器的處理 | 老闆看到什麼 |
|---|---|---|
| 引擎指令不存在 | 任務 `blocked` | 「沒安裝 codex，請安裝或改用別的 AI」 |
| 引擎非 0 結束 | 重試 `retry_on_crash` 次，仍失敗就 `failed` | 失敗原因 + 輸出最後 50 行 |
| 超時 | 停掉引擎，`failed` | 「超過 30 分鐘」 |
| 沒有回報區塊 | `blocked` | 輸出最後 50 行 |
| 任務檔格式錯 | 跳過這個檔，事件紀錄寫錯誤 | 狀態表標「格式錯誤」 |
| 專案資料夾不存在 | `blocked` | 「找不到 ~/code/shop」 |
| 調度器被關掉再開 | `doing` 但程式已不在的任務 → 重試或 `failed` | 事件紀錄 |
| 兩個調度器同時開 | 公司資料夾放鎖檔，第二個直接結束 | 「調度器已經在跑」 |
| 檢查來回超過上限 | `needs-boss` | 「編輯檢查 3 輪仍有問題，請決定」 |
| 任務指定的角色還沒招 | `needs-boss` | 「需要先招 writer，要招嗎？」 |
| `then` 裡的角色不存在 | 開任務時就拒絕 | `office task add` 直接報錯，列出員工名冊 |

---

## 14. 測試計畫

1. **單元測試**（`go test ./...`）：任務檔解析與寫回、回報區塊解析、狀態轉換、派工條件、流程（審查退回、上限）。
2. **假引擎整合測試**：`testdata/fake-engine` 是一個假的 AI 工具，照腳本印出回報區塊，模擬做完、有問題、卡住、超時、崩潰。跑完整流程不花任何 AI 用量。
3. **實機測試**（開發時手動跑一次，記在 `docs/e2e.md`）：用 Claude、Codex、Gemini 各跑一個小任務；至少兩家實際走完「工程師 → 審查員 → 退回 → 修正 → 做完」。
4. **開源檢查**：測試會掃整個 repo，出現個人路徑（例如 `/Users/某人`）就失敗。

---

## 15. 使用手冊

### 15.1 需要什麼

- macOS 或 Linux（Windows 在 v0.5）。
- 至少一個 AI 命令列工具，已經登入可以用：`claude`、`codex`、`gemini` 擇一或多個。
- 不用裝 Python、Node 或其他執行環境。
- 專案建議都放在 git 裡。

### 15.2 安裝

三選一：

```bash
# A. 安裝腳本（自動判斷平台）
curl -fsSL https://<網址>/install.sh | sh

# B. Homebrew
brew install <owner>/tap/ai-office

# C. 手動：到 GitHub Releases 下載對應平台的檔案，解開後放進 PATH
mkdir -p ~/.local/bin && mv office ~/.local/bin/
```

確認裝好：

```bash
office --version
```

`~/.local/bin` 不在 PATH 時，把 `export PATH="$HOME/.local/bin:$PATH"` 加進 `~/.zshrc`。

macOS 第一次執行手動下載的檔案，可能會被系統擋下說「無法驗證開發者」。用 Homebrew 或安裝腳本安裝不會遇到；手動下載的話執行 `xattr -d com.apple.quarantine ~/.local/bin/office`。

### 15.3 建立公司（只做一次）

```bash
office init
```

精靈會依序問：
1. 公司資料夾放哪裡（預設 `~/ai-company`）。
2. 公司名稱。
3. 偵測到哪些 AI 工具，員工預設用哪一個。
4. CEO 招新角色前要不要先問你（預設：要）。
5. 同時最多幾個員工在跑（預設 2）。

完成後產生公司資料夾：`office.json`、CEO 的說明（`AGENTS.md` 等）、`rules.md`、只有 CEO 的員工名冊、3 個流程範本、空的任務板。

### 15.4 登記專案

```bash
office project add ~/code/shop --name shop --priority high --notes "接案，客戶 A"
office project add ~/code/blog
office project list
```

一次登記一個資料夾底下的所有專案：

```bash
office project scan ~/code
```

會列出找到的資料夾，逐一問要不要加入。

### 15.5 寫公司規則（建議）

編輯公司資料夾的 `rules.md`，寫所有員工都要遵守的事，例如：

```markdown
- 用繁體中文回報。
- 測試資料庫一次只能一個專案重置。
- 接案專案優先。
```

### 15.6 開工

開一個終端機視窗，讓調度器一直跑：

```bash
office run
```

畫面會印出派工和回報；同時辦公室網頁在 `http://127.0.0.1:8790`。

### 15.7 跟 CEO 講話

再開一個終端機視窗（或你習慣的 AI 工具），在公司資料夾開對話：

```bash
cd ~/ai-company
claude          # 或 codex、gemini
```

直接講你要什麼：

> shop 的登入頁加上忘記密碼；blog 的首頁載入太慢，先查原因再修。

CEO 會開任務，調度器就會派出去。

### 15.8 看進度

```bash
office status
```

```
專案   狀態      現在                         下一步
shop   進行中    審查員（codex）審查忘記密碼     —
blog   等老闆    研究員找到 2 個方案              請選 A 或 B（T0011）
```

或打開辦公室網頁。也可以直接問 CEO「現在進度如何」。

### 15.9 處理「等老闆」

```bash
office task show T0011
office task reply T0011 "用方案 A"
```

或直接跟 CEO 說「T0011 用方案 A」。

### 15.10 其他常用指令

| 指令 | 做什麼 |
|---|---|
| `office task list [--project shop] [--status todo]` | 列任務 |
| `office task show T0007` | 看任務全文 |
| `office task add ...` | 手動開任務（不經過 CEO） |
| `office task cancel T0007` | 取消（正在跑的會停掉） |
| `office task retry T0007` | 失敗或卡住的任務重跑 |
| `office project remove shop` | 取消登記（不刪專案檔案） |
| `office role list` | 員工名冊；加 `--library` 看角色庫 |
| `office role hire writer` | 從角色庫招一個角色進來 |
| `office role approve translator` | 核准 CEO 提案的新角色 |
| `office role import <檔案或網址>` | 匯入別人分享的角色 |
| `office role fire writer` | 解雇（移到 `roles/retired/`，不刪除） |
| `office workflow list` | 流程範本清單 |
| `office doctor` | 檢查設定、AI 工具、專案資料夾是否都正常 |

### 15.11 停止與移除

- 停止：在 `office run` 的視窗按 Ctrl-C。正在跑的員工會被停掉，任務回到 `todo`。
- 移除：刪掉 `office` 執行檔（Homebrew 裝的用 `brew uninstall ai-office`）。公司資料夾是你的資料，要不要刪自己決定。AI Office 不改動任何 AI 工具的全域設定。

### 15.12 常見問題

| 問題 | 解法 |
|---|---|
| 任務一直是「待派」 | `office doctor`；確認 `office run` 開著、專案沒有別的任務在跑、沒超過同時上限 |
| 員工卡住說沒權限 | 該角色的引擎指令權限不夠，改 `office.json` 的 `engines` |
| 想讓某個任務用別家 AI | 任務檔 `engine:` 填 `codex` 等，或 `office task add --engine codex` |
| 想加新角色 | 跟 CEO 說要什麼樣的人；或 `office role hire`、`office role import`；或直接把角色檔放進公司資料夾 `roles/` |
| CEO 一直問要不要招人 | `office.json` 的 `hiring` 改成 `auto` |
| 用量花太快 | 調低 `max_parallel`，或請 CEO 排比較短的交接順序 |

---

## 16. MVP

### 16.1 MVP 範圍（第一版要做完的）

| # | 功能 | 對應章節 |
|---|---|---|
| 1 | `office init` 精靈、`office doctor` | 15.3、15.10 |
| 2 | 專案登記：add / scan / list / remove | 15.4 |
| 3 | 任務板：任務檔格式、`office task` 全部子指令 | 7、15.10 |
| 4 | 角色庫 9 個角色（只寫工作內容）；員工名冊：招募、提案、核准、匯入、解雇 | 6 |
| 5 | 調度器：派工條件、執行引擎、回報解析、超時、重試、鎖檔、重啟恢復 | 7.3、8、13 |
| 6 | Claude、Codex、Gemini、Cursor 引擎範本（Claude 實測；其他家裝了再實測） | 5 |
| 7 | 交接：照 `then` 接力、檢查型角色退回、老闆確認、輪數上限、員工主動找人；3 個內建流程範本 | 9 |
| 8 | CEO：公司資料夾 AGENTS.md / CLAUDE.md / GEMINI.md 範本，含招人、排交接、開任務的做法 | 10 |
| 9 | `office status` 一行一專案 | 15.8 |
| 10 | 辦公室網頁（只讀）：three.js 3D 溫馨 Q 版小動物場景（可拖曳旋轉），CEO 區、休息區、專案桌、走路與交接動畫、泡泡、等老闆清單 | 11 |
| 11 | 測試：單元測試、假引擎整合測試、開源檢查 | 14 |
| 12 | README + `docs/manual.md` 使用手冊 | 15 |
| 13 | 發布：macOS（Intel、Apple 晶片）、Linux 執行檔 + 安裝腳本；Homebrew tap | 4.1、15.2 |

### 16.2 MVP 驗收標準

全部做到才算 MVP 完成：

1. 一台沒裝過任何開發工具的 Mac（只有 AI 工具），照手冊從安裝到 CEO 開出第一個任務，不超過 10 分鐘，過程不需要安裝 Python、Node 或 Go。
2. 新公司只有 CEO。跟 CEO 說一句同時涉及程式和文字的工作，CEO 會自己招進需要的角色（`hiring: ask` 時先問老闆），並在 2 個不同專案開出任務，調度器同時派出。
3. 一串程式工作實際走完「工程師 → 審查員發現問題 → 工程師修正 → 審查員通過 → 做完」，一串文字工作走完「寫手 → 編輯 → 老闆確認」；過程老闆只在「老闆確認」那一步出手，任務檔的「討論」看得到整串來回。
4. 同一輪工作裡，工程師和審查員可以設定成不同的 AI。MVP 用 Claude 實測；另外用假引擎證明兩個不同引擎能接力。其他家 AI（Codex、Gemini、Cursor）等老闆裝了命令列工具再實測。
5. 角色庫沒有的角色，CEO 能寫出提案，老闆核准後能派工。
6. 規格不清楚的任務會變成「等老闆」，`office task reply` 後能繼續。
7. 關掉 `office run` 再打開，進行中的任務能恢復，不會重複或遺失。
8. 辦公室網頁正確顯示每個專案現在誰在做什麼、休息區（只有已招進來的角色）、等老闆清單，每 2 秒更新。
9. 單元測試和假引擎整合測試全部通過；repo 裡沒有任何個人路徑。

### 16.3 之後的版本

| 版本 | 內容 |
|---|---|
| v0.2 | 背景常駐服務（macOS launchd、Linux systemd）；辦公室網頁上的按鈕（回覆等老闆、重跑、取消） |
| v0.3 | 匯出角色成各家 AI 的原生格式（Claude 子代理、Codex 自訂代理、Gemini 子代理），讓互動對話也叫得到同一批員工 |
| v0.4 | 選用的即時細節：接各家 AI 的 hook，辦公室顯示員工正在讀哪個檔、跑哪個指令 |
| v0.5 | Windows 支援、英文介面、approve 流程（老闆核准後由員工 commit） |

---

## 17. 開工前要老闆決定的事

| # | 問題 | 建議 |
|---|---|---|
| 1 | 公司資料夾預設位置 | `~/ai-company`（可在 init 改） |
| 2 | MVP 員工能不能 commit | 不能，回報列出改動，由老闆決定 |
| 3 | 介面語言 | MVP 中文介面、檔案欄位英文；英文介面放 v0.5 |
| 4 | 專案與指令名稱 | 專案叫 AI Office，指令叫 `office` |
| 5 | 招人預設要不要問老闆 | 要（`hiring: ask`）；用順了再改 `auto` |
| 6 | 第一版角色庫放哪 9 個 | 6.4 那 9 個；要加減跟我說 |
| 7 | GitHub 帳號與 Homebrew tap 名稱（手冊裡的 `<owner>`、`<網址>`） | 你決定要發布在哪個帳號 |

---

## 附錄 A：參考資料

- AGENTS.md 開放標準與支援工具：<https://codex.danielvaughan.com/2026/04/07/agents-md-open-standard-cross-tool-portability>、<https://wearables.developer.meta.com/docs/ai-assisted-agents-md/>
- Codex CLI 非互動執行與子代理現況：<https://codex.danielvaughan.com/2026/05/08/codex-cli-state-of-play/>、<https://wal.sh/research/2026-q2-cli-coding-agents/>
- Gemini CLI 子代理與無頭模式：<https://codex.danielvaughan.com/2026/04/15/gemini-cli-subagents-launch/>、<https://developertoolkit.ai/en/comparison/gemini-cli/>
- Claude Code Agent Teams（評估後不採用為核心，因為只限 Claude 且需互動模式）：<https://code.claude.com/docs/en/agent-teams.md>
