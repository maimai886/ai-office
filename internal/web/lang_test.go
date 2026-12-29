package web

import (
	"io/fs"
	"regexp"
	"strings"
	"testing"

	"github.com/maimai886/ai-office/assets"
	"github.com/maimai886/ai-office/internal/config"
)

// 網頁每一句中文都要有日文，漏翻就失敗。註解不算。
func TestJapanesePageHasNoMissingText(t *testing.T) {
	static, _ := fs.Sub(assets.FS, "web")
	b, err := fs.ReadFile(static, "index.html")
	if err != nil {
		t.Fatal(err)
	}
	l, err := readLang(static, "ja")
	if err != nil {
		t.Fatal(err)
	}
	page := regexp.MustCompile(`(?s)/\*.*?\*/`).ReplaceAllString(string(b), "")
	page = regexp.MustCompile(`(?m)(^\s*//.*$|[;,{}] // .*$)`).ReplaceAllString(page, "")
	for k := range l.Text {
		l.Text[k] = ""
	}
	for i, line := range strings.Split(l.replacer().Replace(page), "\n") {
		if regexp.MustCompile(`\p{Han}`).MatchString(line) {
			t.Errorf("第 %d 行沒有日文：%s", i+1, strings.TrimSpace(line))
		}
	}
	for _, s := range config.Settings {
		if !strings.Contains(string(l.Data), strings.SplitN(s.Label, "（", 2)[0]) {
			t.Errorf("設定項目沒有日文：%s", s.Label)
		}
	}
}

func TestLocalizedPage(t *testing.T) {
	static, _ := fs.Sub(assets.FS, "web")
	b, err := localized(static, "ja")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`lang="ja"`, "確認待ち", "const TR = [[new RegExp("} {
		if !strings.Contains(string(b), want) {
			t.Errorf("日文頁少了 %q", want)
		}
	}
}
