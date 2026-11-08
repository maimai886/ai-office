package engine

import (
	"fmt"
	"strings"

	"github.com/maimai886/ai-office/internal/board"
	"github.com/maimai886/ai-office/internal/chat"
	"github.com/maimai886/ai-office/internal/report"
	"github.com/maimai886/ai-office/internal/roster"
)

// writeRole 寫角色說明和公司規則。
func writeRole(b *strings.Builder, role *roster.Role, rules string) {
	b.WriteString("# 你的角色\n\n")
	b.WriteString(role.Body)
	if strings.TrimSpace(rules) != "" {
		b.WriteString("\n\n# 公司規則\n\n")
		b.WriteString(strings.TrimSpace(rules))
	}
}

// BuildPrompt 組出送給成員的整段提示。colleagues 是可以發問的同事，格式「代號（中文職稱）」。
func BuildPrompt(role *roster.Role, rules string, t *board.Task, related []*board.Task, colleagues []string) string {
	return buildTaskPrompt(role, rules, t, related, colleagues, "")
}

// BuildQuestionPrompt 給被問問題的同事：一般提示加一句說明，請對方直接回答、不要改檔案。
func BuildQuestionPrompt(role *roster.Role, rules string, t *board.Task, related []*board.Task, asker, parentTitle string) string {
	note := fmt.Sprintf("同事 %s 在做 %s 時問你下面的問題，請直接回答，不要改任何檔案。\n", asker, parentTitle)
	return buildTaskPrompt(role, rules, t, related, nil, note)
}

func buildTaskPrompt(role *roster.Role, rules string, t *board.Task, related []*board.Task, colleagues []string, note string) string {
	var b strings.Builder
	writeRole(&b, role, rules)
	fmt.Fprintf(&b, "\n\n# 這次的任務 %s：%s\n\n", t.ID, t.Title)
	if t.Project != "" {
		fmt.Fprintf(&b, "專案：%s（就是你現在所在的資料夾）\n", t.Project)
	}
	if t.Round > 1 {
		fmt.Fprintf(&b, "這是第 %d 輪。\n", t.Round)
	}
	if note != "" {
		b.WriteString("\n" + note)
	}
	b.WriteString("\n## 交代\n\n")
	b.WriteString(t.Brief)
	if strings.TrimSpace(t.Discussion) != "" {
		b.WriteString("\n\n## 到目前為止的討論\n\n")
		b.WriteString(t.Discussion)
	}
	for _, r := range related {
		if strings.TrimSpace(r.Report) == "" {
			continue
		}
		fmt.Fprintf(&b, "\n\n## %s（%s）的回報\n\n%s", r.ID, r.Role, r.Report)
	}
	writeReportFormat(&b, role, colleagues)
	return b.String()
}

// BuildResumePrompt 接續上次的對話時只送同事的回答和回報格式，不重送整份交代。
func BuildResumePrompt(role *roster.Role, t *board.Task, answer string, colleagues []string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# 這次的任務 %s：%s（接續）\n\n", t.ID, t.Title)
	fmt.Fprintf(&b, "你剛才問的問題，%s 回答如下：\n\n%s\n\n", t.AskTo, strings.TrimSpace(answer))
	b.WriteString("請接著完成原本的任務，最後一樣印出回報區塊。")
	writeReportFormat(&b, role, colleagues)
	return b.String()
}

// writeReportFormat 寫回報區塊的格式說明；有同事可問時一併說明怎麼發問。
func writeReportFormat(b *strings.Builder, role *roster.Role, colleagues []string) {
	canAsk := len(colleagues) > 0
	b.WriteString("\n\n# 完成之後怎麼回報\n\n")
	b.WriteString("最後一定要印出下面這個區塊，排程器靠它知道結果。不要用程式碼區塊包起來。\n\n")
	b.WriteString(report.Begin + "\n")
	if canAsk {
		b.WriteString("result: done 或 blocked 或 needs-boss 或 asking\n")
	} else {
		b.WriteString("result: done 或 blocked 或 needs-boss\n")
	}
	b.WriteString("summary: 一句話說結果\n")
	if role != nil && role.Checks {
		b.WriteString("issues: 找到幾個問題，沒有問題寫 0\n")
	}
	b.WriteString("---\n詳細回報：做了什麼、驗證了什麼、沒驗到什麼。\n")
	b.WriteString(report.NewTask + "\n")
	b.WriteString("role: 需要別的角色幫忙時才寫這段，例如 researcher\n")
	b.WriteString("title: 要對方做的事\n---\n交代內容\n")
	b.WriteString(report.End + "\n\n")
	b.WriteString("- 完成寫 done；做不下去寫 blocked 並說明原因；需需使用者決策（規格不清楚、要推送、要刪資料、要花錢）寫 needs-boss 並列出選項。\n")
	b.WriteString("- 不需要別人幫忙就整段刪掉 " + report.NewTask + " 那一段。\n")
	if !canAsk {
		return
	}
	b.WriteString("- 需要問同事才能繼續時寫 asking，並加上 " + report.Ask + " 區塊，第一行 `to: 角色代號`，後面寫問題；一次只問一題。範例：\n\n")
	b.WriteString(report.Begin + "\nresult: asking\nsummary: 需要確認的事\n" + report.Ask + "\nto: 角色代號\n你的問題\n" + report.End + "\n\n")
	b.WriteString("可以問的同事：" + strings.Join(colleagues, "、") + "\n")
}

// BuildChatPrompt 給聊天室回覆用。thread 最後一則就是要回的那則訊息。
func BuildChatPrompt(role *roster.Role, rules string, thread []chat.Message, recent []chat.Message, colleagues []string) string {
	var b strings.Builder
	id := ""
	if len(thread) > 0 {
		id = thread[len(thread)-1].ID
	}
	fmt.Fprintf(&b, "# 聊天 %s\n\n", id)
	b.WriteString("有人在公司聊天室提到你，請回覆。只回一段話；需要同事回應就在話裡 @ 對方。這次只聊天，不要改任何檔案。\n\n")
	writeRole(&b, role, rules)
	if len(colleagues) > 0 {
		b.WriteString("\n\n# 同事\n\n" + strings.Join(colleagues, "、"))
	}
	b.WriteString("\n\n# 這串對話\n\n")
	writeMessages(&b, thread)
	if len(recent) > 0 {
		b.WriteString("\n# 最近的聊天\n\n")
		writeMessages(&b, recent)
	}
	b.WriteString("\n# 怎麼回覆\n\n只印出下面這個區塊，中間是你要說的話。不要用程式碼區塊包起來。\n\n")
	b.WriteString(report.ChatBegin + "\n你的回覆\n" + report.End + "\n")
	return b.String()
}

func writeMessages(b *strings.Builder, msgs []chat.Message) {
	for _, m := range msgs {
		fmt.Fprintf(b, "- %s %s：%s\n", m.TS, m.From, m.Text)
	}
}
