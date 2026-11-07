// Package report 從 AI 成員的輸出裡找出回報區塊。
// 成員不直接寫任務清單，而是把回報印在輸出最後，由排程器代寫，任何 AI 都做得到。
package report

import (
	"strconv"
	"strings"

	"github.com/maimai886/ai-office/internal/front"
)

const (
	Begin   = "===OFFICE-REPORT==="
	NewTask = "===NEW-TASK==="
	End     = "===END==="
)

type Task struct {
	Role, Title, Body string
}

type Report struct {
	Result    string
	Summary   string
	Issues    int
	HasIssues bool
	Body      string
	NewTasks  []Task
}

// Parse 取輸出裡最後一個回報區塊。
func Parse(output string) (*Report, bool) {
	output = strings.ReplaceAll(output, "\r\n", "\n")
	i := strings.LastIndex(output, Begin)
	if i < 0 {
		return nil, false
	}
	block := output[i+len(Begin):]
	if j := strings.Index(block, End); j >= 0 {
		block = block[:j]
	}
	parts := strings.Split(block, NewTask)
	meta, body := splitHeader(parts[0])
	r := &Report{Result: meta["result"], Summary: meta["summary"], Body: body}
	if v, ok := meta["issues"]; ok {
		if n, err := strconv.Atoi(v); err == nil {
			r.Issues, r.HasIssues = n, true
		}
	}
	switch r.Result {
	case "done", "blocked", "needs-boss":
	default:
		r.Result = "blocked"
	}
	for _, p := range parts[1:] {
		m, b := splitHeader(p)
		if m["role"] != "" && m["title"] != "" {
			r.NewTasks = append(r.NewTasks, Task{Role: m["role"], Title: m["title"], Body: b})
		}
	}
	return r, true
}

// splitHeader 切開「key: value 幾行、--- 一行、內文」。
func splitHeader(s string) (map[string]string, string) {
	s = strings.Trim(s, "\n")
	head, body, _ := strings.Cut(s, "\n---\n")
	if strings.HasSuffix(s, "\n---") && !strings.Contains(s, "\n---\n") {
		head, body = strings.TrimSuffix(s, "\n---"), ""
	}
	meta, _, _ := front.Parse("---\n" + head + "\n---\n")
	return meta, strings.TrimSpace(body)
}

const (
	RoleBegin = "===ROLE-FILE==="
	RoleEnd   = "===END-ROLE==="
)

// RoleFile 取出職務研究員輸出的角色檔（最後一份），去掉外層的程式碼區塊標記。
func RoleFile(output string) (string, bool) {
	output = strings.ReplaceAll(output, "\r\n", "\n")
	i := strings.LastIndex(output, RoleBegin)
	if i < 0 {
		return "", false
	}
	body := output[i+len(RoleBegin):]
	j := strings.Index(body, RoleEnd)
	if j < 0 {
		return "", false
	}
	body = strings.TrimSpace(body[:j])
	body = strings.TrimPrefix(body, "```markdown")
	body = strings.TrimPrefix(body, "```md")
	body = strings.TrimPrefix(body, "```")
	body = strings.TrimSuffix(body, "```")
	return strings.TrimSpace(body) + "\n", true
}

// Tail 取最後 n 行，找不到回報時給使用者看。
func Tail(s string, n int) string {
	lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n")
}
