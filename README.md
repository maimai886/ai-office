# AI Office

把電腦上的 AI 命令列工具（Claude Code、Codex、Gemini、Cursor）變成一間公司：你跟 CEO 講需求，員工自動分工、交接、互相檢查，需要你決定時才來問你。

![辦公室畫面](docs/images/office.png)

## 特色

- **只跟 CEO 講話**：CEO 開任務、排交接順序，例如工程師寫完交給審查員，審查沒過退回修正。
- **多家 AI 混用**：每個角色、每個任務都可以指定用哪家 AI。
- **等老闆**：需要你選方案、或來回修太多輪時才停下來問你。
- **員工互相發問與聊天室**：做到一半不確定可以問同事，也能在聊天室 @ 人，你隨時可以插話。
- **工作日誌**：每次執行的交代與完整輸出都存成檔，一個指令查今天誰做了什麼。
- **定時任務**：用 cron 寫法設定固定時間自動開任務。
- **Telegram 遠端管理**：用手機看進度、回覆等老闆的任務、收每日日報。
- **macOS、Linux、Windows 三平台**：同一份執行檔，可裝成開機自動執行的背景服務。
- **辦公室網頁**：3D 小動物辦公室，看誰在工作、誰在休息、哪些事在等你。
- **單一執行檔**：不用裝 Python、Node；資料全是純文字檔，放在你的公司資料夾。

## 安裝

macOS 或 Linux：

```bash
curl -fsSL https://raw.githubusercontent.com/maimai886/ai-office/main/install.sh | sh
```

Windows 10 以上（PowerShell）：

```powershell
irm https://raw.githubusercontent.com/maimai886/ai-office/main/install.ps1 | iex
```

需要 macOS、Linux 或 Windows 10 以上，以及至少一個已登入的 AI 命令列工具。

從原始碼編譯（需要 Go 1.22 以上）：

```bash
go install github.com/maimai886/ai-office/cmd/office@latest
```

## 快速開始

```bash
office init                                   # 建立公司資料夾（預設 ~/ai-company）
office project add ~/code/shop --name shop     # 登記專案
office run                                     # 開工，辦公室網頁在 http://127.0.0.1:8790，日文介面加 ?lang=ja
```

另開一個終端機，在公司資料夾開 AI 對話，這個對話就是 CEO：

```bash
cd ~/ai-company && claude
```

> shop 的登入頁加上忘記密碼。

看進度：

```bash
office status
```

完整說明見 [使用手冊](docs/manual.md)，設計細節見 [設計書](docs/design.md)。

## 授權

辦公室網頁使用 [three.js](https://threejs.org/)（MIT），授權條款在 `assets/web/three.LICENSE.txt`。
