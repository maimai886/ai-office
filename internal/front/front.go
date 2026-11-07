// Package front 處理 Markdown 檔最上面的檔頭：
//
//	---
//	key: value
//	---
//
// 任務檔、角色檔、流程範本都用這種格式，人看得懂、任何 AI 也寫得出來。
package front

import (
	"errors"
	"strings"
)

// Parse 把檔頭拆成 key/value，回傳檔頭之後的內文。沒有檔頭時整份都是內文。
func Parse(text string) (map[string]string, string, error) {
	meta := map[string]string{}
	text = strings.ReplaceAll(text, "\r\n", "\n")
	if !strings.HasPrefix(text, "---\n") {
		return meta, text, nil
	}
	rest := text[4:]
	end := strings.Index(rest, "\n---\n")
	if end < 0 {
		if strings.HasSuffix(rest, "\n---") {
			end = len(rest) - 4
		} else {
			return nil, "", errors.New("檔頭沒有用 --- 結尾")
		}
	}
	for _, line := range strings.Split(rest[:end], "\n") {
		if strings.TrimSpace(line) == "" || strings.HasPrefix(strings.TrimSpace(line), "#") {
			continue
		}
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		meta[strings.TrimSpace(key)] = strings.TrimSpace(value)
	}
	body := ""
	if end+5 <= len(rest) {
		body = rest[end+5:]
	}
	return meta, strings.TrimLeft(body, "\n"), nil
}

// List 把 "[a, b]" 或 "a,b" 拆成清單，空的回傳 nil。
func List(v string) []string {
	v = strings.TrimSpace(v)
	v = strings.TrimPrefix(v, "[")
	v = strings.TrimSuffix(v, "]")
	var out []string
	for _, part := range strings.Split(v, ",") {
		if p := strings.TrimSpace(part); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// FormatList 把清單寫成 "[a, b]"。
func FormatList(items []string) string {
	return "[" + strings.Join(items, ", ") + "]"
}

// Render 照 keys 的順序寫出檔頭，再接內文。
func Render(keys []string, meta map[string]string, body string) string {
	var b strings.Builder
	b.WriteString("---\n")
	for _, k := range keys {
		v := meta[k]
		if v == "" {
			b.WriteString(k + ":\n")
		} else {
			b.WriteString(k + ": " + v + "\n")
		}
	}
	b.WriteString("---\n\n")
	b.WriteString(body)
	return b.String()
}
