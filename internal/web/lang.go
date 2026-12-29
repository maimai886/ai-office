package web

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"sort"
	"strings"
)

// 語言檔：text 換掉網頁原始碼裡的字，data 是伺服器資料的固定句型，交給網頁用正規表示式換。
type langFile struct {
	Text map[string]string `json:"text"`
	Data json.RawMessage   `json:"data"`
}

func readLang(static fs.FS, lang string) (langFile, error) {
	var l langFile
	b, err := fs.ReadFile(static, lang+".json")
	if err == nil {
		err = json.Unmarshal(b, &l)
	}
	return l, err
}

// replacer 長的句子先換，短的字才不會把長句切壞。
func (l langFile) replacer() *strings.Replacer {
	keys := make([]string, 0, len(l.Text))
	for k := range l.Text {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if len(keys[i]) != len(keys[j]) {
			return len(keys[i]) > len(keys[j])
		}
		return keys[i] < keys[j]
	})
	pairs := make([]string, 0, 2*len(keys))
	for _, k := range keys {
		pairs = append(pairs, k, l.Text[k])
	}
	return strings.NewReplacer(pairs...)
}

// localized 回傳換成指定語言的首頁。
func localized(static fs.FS, lang string) ([]byte, error) {
	l, err := readLang(static, lang)
	if err != nil {
		return nil, err
	}
	page, err := fs.ReadFile(static, "index.html")
	if err != nil {
		return nil, err
	}
	var list [][2]string
	if err := json.Unmarshal(l.Data, &list); err != nil {
		return nil, err
	}
	var js bytes.Buffer
	js.WriteString("const TR = [")
	for i, p := range list {
		re, _ := json.Marshal(p[0])
		to, _ := json.Marshal(p[1])
		if i > 0 {
			js.WriteString(",")
		}
		js.WriteString("[new RegExp(" + string(re) + ")," + string(to) + "]")
	}
	js.WriteString("];")
	out := l.replacer().Replace(string(page))
	return []byte(strings.Replace(out, "const TR = [];", js.String(), 1)), nil
}
