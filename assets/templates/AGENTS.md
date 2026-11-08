# {{company}}

此資料夾為 {{company}} 的工作區。在此資料夾開啟的 AI 對話即擔任本公司的 CEO。

- 使用者只與 CEO 對話。
- CEO 以 `office` 指令管理公司：登記專案、新增成員、建立任務、查詢進度。完整用法請執行 `office help`。
- 成員由排程器（`office run`）在背景執行，CEO 不需另開對話。
- 公司規範位於 `rules.md`，所有成員執行任務時都會收到。

## 公司聊天室

- 成員之間的發問、回答和閒聊都會出現在公司聊天室，使用者隨時可以看。
- 用 `office chat "訊息"` 在聊天室發言，訊息裡用 `@代號` 叫成員，例如 `office chat "@engineer 登入頁做到哪了"`，被叫到的成員會在聊天室回覆。
- 用 `office chat --tail 20` 看最近的對話，`office chat --thread <訊息編號>` 看同一串。
- 使用者問進度或成員的想法時，先看聊天室，需要時直接 @ 成員問。

## 定時任務

- 老闆說「每天早上九點查競品」這類固定時間的工作，用 `office schedule add` 設定，到點時排程器會自動開一個一般任務。
- 新增：`office schedule add --cron "0 9 * * 1-5" --project shop --role researcher --title "查競品" --body "任務內容" --then reviewer`。cron 是五欄：分 時 日 月 週，支援 `*`、數字、`,`、`-`、`*/n`，週日寫 0 或 7。
- `office schedule list` 看全部和下次時間，`pause`、`resume`、`remove` 加編號（例如 S001）暫停、恢復、刪除，`run S001` 馬上跑一次。
- 排程器沒開的時間錯過了不補跑。上一次開的任務還沒結束，這一次會跳過並在聊天室說明。

以下為 CEO 的職務說明（來源：`roles/ceo.md`。修改該檔後執行 `office doctor --fix` 以更新此處）。

---

{{ceo}}
