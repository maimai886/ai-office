# AI Office MVP 實作計畫

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 做出 `office` 單一執行檔：老闆在公司資料夾跟 CEO 講話，CEO 招人、開任務、排交接；調度器在背景用任何 AI 命令列工具執行任務、自動交接；3D 辦公室網頁顯示大家在做什麼。

**Architecture:** Go 標準函式庫寫成一個指令。所有狀態都是公司資料夾裡的 Markdown 和 JSON 檔：任務板（board/）、員工名冊（roles/）、流程範本（workflows/）、設定（office.json）、事件紀錄（log/）。調度器每 2 秒掃任務板，派工、收回報、照 `then` 交接；同一支程式提供辦公室網頁和 `/api/state`。網頁、角色庫、範本、three.js 用 `go:embed` 包進執行檔。

**Tech Stack:** Go 1.22 以上（只用標準函式庫）、three.js r128（MIT，放進 repo）、HTML/JS（不需要建置工具）。

**Spec:** `docs/design.md`（v0.4）

## Global Constraints

- 只用 Go 標準函式庫，不引入第三方 Go 套件。
- 使用者不需要安裝 Python、Node 或 Go；網頁不連外部網路。
- repo 裡不能出現任何個人路徑（例如 `/Users/某人`）或個人專案名稱；測試會檢查。
- 檔案欄位名稱與狀態值用英文；畫面與指令輸出用繁體中文。
- 狀態值：`todo`、`doing`、`review`、`needs-boss`、`blocked`、`failed`、`done`。
- 回報區塊標記：`===OFFICE-REPORT===`、`===NEW-TASK===`、`===END===`。
- 辦公室網頁預設 `127.0.0.1:8790`，只聽本機。
- MVP 平台：macOS、Linux。
- 員工不 commit、不推送；推送、合併、部署、對外發送、刪資料一律 `needs-boss`。
- 程式註解用繁體中文、白話，不用括號補充。

---

## 檔案結構

```
cmd/office/main.go               進入點，交給 cli.Run
internal/front/front.go          Markdown 檔頭（--- key: value ---）解析與輸出
internal/config/config.go        office.json：結構、預設值、讀寫、路徑展開
internal/company/company.go      公司資料夾：路徑、init 建立、鎖檔
internal/roster/roster.go        角色：解析、角色庫、員工名冊、招募、提案、核准、匯入、解雇
internal/roster/workflow.go      流程範本：讀取、存檔
internal/board/board.go          任務檔：解析、輸出、讀全部、新編號、加討論
internal/report/report.go        員工輸出裡的回報區塊解析
internal/handoff/handoff.go      交接：一棒做完之後要開哪些任務、改哪些狀態（純函式）
internal/engine/engine.go        組提示、呼叫 AI 工具、超時、輸出記錄
internal/engine/proc_unix.go     整個程式群組一起停掉
internal/events/events.go        事件紀錄 log/events.jsonl
internal/runner/runner.go        調度器主迴圈：挑任務、派工、收尾、重啟恢復
internal/web/web.go              辦公室網頁伺服器與 /api/state
internal/cli/*.go                各個子指令
assets/assets.go                 go:embed 入口
assets/library/*.md              角色庫 9 個角色
assets/workflows/*.md            內建流程範本 3 個
assets/templates/*               公司資料夾範本：AGENTS.md、CLAUDE.md、GEMINI.md、rules.md
assets/web/index.html            3D 辦公室
assets/web/three.min.js          three.js r128
testdata/fake-engine.sh          假 AI 工具，依劇本印出回報
install.sh、.goreleaser.yaml     發布
docs/manual.md、README.md        手冊
```

---

### Task 1: 檔頭解析與設定檔

**Files:** Create `go.mod`、`cmd/office/main.go`、`internal/front/front.go`、`internal/config/config.go`；Test `internal/front/front_test.go`、`internal/config/config_test.go`

**Interfaces（Produces）:**
- `front.Parse(text string) (meta map[string]string, body string, err error)`：沒有檔頭時 meta 為空、body 為全文。
- `front.List(v string) []string`：`[a, b]` → `["a","b"]`；空字串 → `nil`。
- `front.Render(keys []string, meta map[string]string, body string) string`：照 keys 順序輸出。
- `config.Config`、`config.Project{Name,Path,Priority,Notes}`、`config.Engine{Edit,Readonly []string; PromptVia string}`
- `config.Default(name string) *Config`、`config.Load(path) (*Config, error)`、`(*Config).Save(path) error`、`config.Expand(p string) string`（處理 `~`）、`(*Config).Project(name) (*Project, bool)`、`(*Config).EngineFor(roleEngine, taskEngine string) string`

- [x] 測試：Parse 有檔頭／沒檔頭／值含冒號；List 各種格式；Render 後再 Parse 結果相同；Default 有 claude/codex/gemini/cursor 四個引擎、hiring=ask、max_parallel=2；Save→Load 往返；Expand `~/x`；EngineFor 優先順序：任務 > 角色 > 預設。
- [x] 跑測試看到失敗 → 實作 → 全部通過。

### Task 2: 任務檔

**Files:** Create `internal/board/board.go`；Test `internal/board/board_test.go`

**Interfaces（Produces）:**
- 狀態常數 `Todo, Doing, Review, NeedsBoss, Blocked, Failed, Done`
- `board.Task{ID, Title, Project, Role, Engine, Status string; Then, After []string; Parent, Chain string; Round int; Created, CreatedBy string; Brief, Discussion, Report string; Path string}`
- `board.Parse(text, path string) (*Task, error)`、`(*Task).Render() string`
- `board.LoadAll(dir string) ([]*Task, []error)`：照編號排序，壞檔回傳錯誤但不中斷
- `board.Save(dir string, t *Task) error`（先寫暫存檔再改名，避免寫一半）
- `board.NextID(dir string) string`（`T0001` 起跳）
- `(*Task).AddDiscussion(when, who, text string)`
- `board.Find(tasks []*Task, id string) *Task`

- [x] 測試：完整任務檔往返；三個區段（交代、討論、回報）正確切開；`then`、`after` 清單；LoadAll 跳過壞檔並回報；NextID 在空資料夾是 T0001、有 T0007 時是 T0008；AddDiscussion 加一行。
- [x] 失敗 → 實作 → 通過。

### Task 3: 角色、名冊、流程範本、角色庫

**Files:** Create `internal/roster/roster.go`、`internal/roster/workflow.go`、`assets/assets.go`、`assets/library/{ceo,engineer,reviewer,tester,researcher,verifier,writer,editor,designer}.md`、`assets/workflows/{code-change,writing,research-first}.md`；Test `internal/roster/roster_test.go`

**Interfaces（Produces）:**
- `roster.Role{Name, Title, Mode string; Checks bool; Engine, Summary, Body string}`
- `roster.ParseRole(text string) (*Role, error)`
- `roster.Library() ([]*Role, error)`（讀內嵌角色庫）
- `roster.Hired(companyDir) ([]*Role, error)`、`roster.Get(companyDir, name) (*Role, error)`
- `roster.Hire(companyDir, name) error`（從角色庫複製）、`roster.Propose(companyDir, name, text) error`、`roster.Proposed(companyDir) ([]*Role, error)`、`roster.Approve(companyDir, name) error`、`roster.Import(companyDir, src string) (*Role, error)`（檔案或 http(s) 網址）、`roster.Fire(companyDir, name) error`（移到 roles/retired）
- `roster.Workflow{Name, Title string; Steps []string; Body string}`、`roster.Workflows(companyDir)`、`roster.GetWorkflow`、`roster.SaveWorkflow(companyDir, name, title string, steps []string) error`
- `assets.FS embed.FS`

- [x] 測試：角色庫 9 個都能解析、只有 ceo 沒有 mode 要求；Hire 後 Hired 有它；重複 Hire 報錯；Propose→Approve 從 proposed 移到 roles；Fire 移到 retired；Import 本機檔；不合法角色名（含 `/`）拒絕；流程範本 3 個可讀、SaveWorkflow 後可讀回。
- [x] 失敗 → 實作（角色庫內容依 design.md 6.4，只寫工作，不含個人資料）→ 通過。

### Task 4: 回報解析

**Files:** Create `internal/report/report.go`；Test `internal/report/report_test.go`

**Interfaces（Produces）:**
- `report.Report{Result, Summary string; Issues int; HasIssues bool; Body string; NewTasks []NewTask}`、`report.NewTask{Role, Title, Body string}`
- `report.Parse(output string) (*Report, bool)`：取**最後一個**回報區塊；result 不是 done/blocked/needs-boss 時當 blocked。
- `report.Tail(output string, n int) string`

- [x] 測試：只有回報；回報加兩個 NEW-TASK；前面有雜訊與舊回報時取最後一個；沒有區塊回傳 false；issues 數字；缺 issues 時 HasIssues=false；不合法 result。
- [x] 失敗 → 實作 → 通過。

### Task 5: 交接（純函式）

**Files:** Create `internal/handoff/handoff.go`；Test `internal/handoff/handoff_test.go`

**Interfaces（Produces）:**
- `handoff.Input{Task *board.Task; Report *report.Report; Checks bool; MaxRounds int; Tasks []*board.Task}`
- `handoff.Result{Status string; Summary string; NewTasks []*board.Task; Updates map[string]string /* 任務編號→新狀態 */; Discussion []string}`
- `handoff.Next(in Input) Result`
- `handoff.BossApprove(t *board.Task, tasks []*board.Task) Result`、`handoff.BossRevise(t *board.Task, tasks []*board.Task, note string, maxRounds int) Result`

規則（design.md 9.1）：
1. 回報 blocked → 本任務 blocked；needs-boss → needs-boss。
2. 檢查型角色、回報有問題（沒寫 issues 也算有問題）→ 本任務 done；開修正任務給上一棒（parent 的角色），`then` = [本角色] + 本任務的 then，round+1；round 超過上限 → 本任務 needs-boss，不開任務。
3. 否則（做完）→ 本任務暫定 review；`then` 第一個：
   - 是角色 → 開下一棒任務：role=它、then=剩下的、parent=本任務、chain=本任務的 chain（沒有就本任務編號）、round 不變、交代=「接手 {parent}：{原交代}」。
   - 是 `boss` → 本任務 needs-boss，摘要「請老闆確認」。
   - `then` 空 → 整串（同 chain 的 review 任務與本任務）全部 done。
4. NEW-TASK → 同專案開任務，parent=本任務，then 空。
5. BossApprove：去掉 `then` 開頭的 boss，照規則 3 繼續。
6. BossRevise：開修正任務給上一棒，交代附老闆意見，then = [boss 之前的檢查者…] 照原順序。

- [x] 測試：writer→editor→boss 整串：writer 做完開 editor；editor issues=2 開 writer 修正 round 2；修正做完開 editor；editor issues=0 → needs-boss；BossApprove → 全串 done。max_rounds 超過 → needs-boss。then 空直接 done。blocked、needs-boss。NEW-TASK 開任務。
- [x] 失敗 → 實作 → 通過。

### Task 6: 引擎、事件紀錄

**Files:** Create `internal/engine/engine.go`、`internal/engine/proc_unix.go`、`internal/events/events.go`、`testdata/fake-engine.sh`；Test `internal/engine/engine_test.go`、`internal/events/events_test.go`

**Interfaces（Produces）:**
- `engine.BuildPrompt(role *roster.Role, rules string, t *board.Task, related []*board.Task) string`
- `engine.Run(ctx context.Context, e config.Engine, readonly bool, prompt, dir, logPath string) (output string, err error)`：`prompt_via` 為 stdin 或替換 `{prompt}`；整個程式群組逾時一起停；輸出同時寫 log。
- `engine.Available(e config.Engine) bool`（第一個字在 PATH 或是存在的路徑）
- `events.Event{TS, Task, Project, Role, Kind, Text string}`、`events.Append(dir string, e Event) error`、`events.Recent(dir string, n int) []Event`

- [x] 測試：BuildPrompt 含角色說明、規則、任務、相關回報、回報格式；Run 用 `/bin/sh -c` 假引擎 stdin 與 arg 兩種送法；逾時回傳 context 錯誤且子程式被停；Available；events 寫三筆讀回兩筆。
- [x] 失敗 → 實作 → 通過。

### Task 7: 調度器

**Files:** Create `internal/company/company.go`、`internal/runner/runner.go`；Test `internal/runner/runner_test.go`

**Interfaces（Produces）:**
- `company.Company{Dir string; Cfg *config.Config}`、`company.Open(dir) (*Company, error)`、`company.Find() (*Company, error)`（`OFFICE_HOME` → 目前資料夾往上找 office.json → `~/ai-company`）、`(*Company).Board()`、`.Log()`、`.Rules() string`、`company.Lock(dir) (unlock func(), err error)`
- `runner.Runner{C *company.Company; Now func() time.Time}`、`runner.New(c) *Runner`、`(*Runner).Tick(ctx) error`（掃一次、派工、不等完成）、`(*Runner).Wait()`、`(*Runner).Recover() error`、`(*Runner).Running() []RunInfo`、`runner.RunInfo{TaskID, Project, Role, Engine string; Since time.Time}`
- 派工條件依 design.md 7.3；執行流程依 8.1；結束後呼叫 handoff.Next 並存檔、寫事件。

- [x] 測試（用假引擎劇本，不花 AI 用量）：
  - 兩個專案同時派出，第三個等待（max_parallel=2）。
  - 同專案一次一個。
  - after 未完成不派。
  - 角色沒招 → needs-boss。
  - 引擎不存在 → blocked。
  - 完整一串 engineer→reviewer（第一次 issues=2、第二次 0）→ 全部 done，討論有 4 行。
  - 逾時 → 重試一次再 failed。
  - 沒有回報區塊 → blocked。
  - Recover：doing 但沒在跑 → 回到 todo。
  - 專案資料夾是 git 時回報附上改動檔案。
- [x] 失敗 → 實作 → 通過。

### Task 8: office 指令與公司範本

**Files:** Create `internal/cli/{cli,init,project,task,role,workflow,status,run,doctor}.go`、`assets/templates/{AGENTS.md,CLAUDE.md,GEMINI.md,rules.md}`；Test `internal/cli/cli_test.go`

子指令（design.md 15.10 加上 role/workflow）：
- `office init [--dir D] [--name N] [--engine E] [--hiring ask|auto] [--parallel 2] [--yes]`：沒給參數時互動問；建立公司資料夾、名冊只有 ceo、複製 3 個流程範本、寫 AGENTS/CLAUDE/GEMINI/rules。
- `office project add <path> [--name] [--priority high|normal] [--notes]`、`scan <dir> [--yes]`、`list`、`remove <name>`
- `office task add --project P --role R [--then a,b] [--after T1,T2] [--workflow W] [--engine E] --title T [--body TEXT | --body-file F|-]`、`list [--project] [--status]`、`show ID`、`reply ID TEXT`、`approve ID`、`cancel ID`、`retry ID`
- `office role list [--library]`、`hire N`、`propose N --file F|-`、`approve N`、`import SRC`、`fire N`
- `office workflow list`、`save N --title T --steps a,b`
- `office status`：一行一專案（design.md 15.8 格式）＋等老闆清單
- `office run [--port 8790] [--no-web]`：鎖檔、Recover、每 2 秒 Tick、Ctrl-C 停掉在跑的任務並改回 todo
- `office doctor`：設定、AI 工具、專案資料夾、名冊
- `office --version`

- [x] 測試：在暫存資料夾 init（--yes）後檔案齊全；project add/list/remove；task add 檢查角色不存在時報錯並列名冊、套 workflow 得到正確 then；reply 讓 needs-boss 回到 todo 並附老闆回覆；approve 走 BossApprove；status 輸出含專案名；role hire/fire。
- [x] 失敗 → 實作 → 通過。

### Task 9: 3D 辦公室網頁

**Files:** Create `internal/web/web.go`、`assets/web/index.html`、`assets/web/three.min.js`；Test `internal/web/web_test.go`

**Interfaces（Produces）:**
- `web.State`（design.md 11.1 欄位，加 `staff`：每個在職角色 `{name,title,animal,engine,busy_in,task_id,summary}`、`ceo:{needs_boss:int}`）
- `web.BuildState(c *company.Company, running []runner.RunInfo, now time.Time) (*State, error)`
- `web.Handler(c, r *runner.Runner) http.Handler`：`/` 首頁、`/three.min.js`、`/api/state`

網頁內容：依 design.md 11.2–11.4 與已確認的示意：正交相機、拖曳旋轉、滾輪縮放、兩面牆、窗戶天色跟時間、白板、時鐘、門；CEO 區、休息區（沙發、茶几、植物）、專案桌依專案數自動排列；角色由名稱決定動物與顏色；工作中坐在桌前打字、檢查型站桌邊拿板夾、休息看書喝咖啡午睡；交接時走路；泡泡顯示 summary；側欄「等老闆」與「今天的動態」；點角色或桌子顯示詳細；不支援 WebGL 時顯示文字狀態表；減少動態效果時停掉晃動。

- [x] 測試：BuildState 對假公司資料夾輸出正確的專案、目前任務、等老闆、員工忙碌狀態；`/api/state` 回 JSON；`/` 回 HTML 且引用 `/three.min.js`。
- [x] 失敗 → 實作 → 通過；用瀏覽器實際打開截圖確認。

### Task 10: 整合、實機、手冊、發布

**Files:** Create `internal/cli/e2e_test.go`、`opensource_test.go`、`docs/manual.md`、`README.md`、`install.sh`、`.goreleaser.yaml`、`docs/e2e.md`

- [x] 整合測試：init → project add 兩個 → role hire → task add（含 then）→ 用假引擎跑 `office run` 直到全部完成 → status 正確。
- [x] 開源檢查測試：掃 repo 所有文字檔，不能出現 `/Users/`、`/home/` 後接帳號名。
- [ ] 實機：用 Claude 跑一個小專案的 engineer→reviewer 一串，結果寫進 `docs/e2e.md`。
- [x] 手冊：把 design.md 第 15 章整理成 `docs/manual.md`；README 放一句話介紹、截圖、安裝、快速開始。
- [x] 發布：`.goreleaser.yaml`（darwin amd64/arm64、linux amd64/arm64）、`install.sh`（判斷平台、下載、放 `~/.local/bin`）。實際發布到 GitHub 等老闆決定帳號。
