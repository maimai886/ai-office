package front

import (
	"reflect"
	"testing"
)

func TestParseWithHeader(t *testing.T) {
	meta, body, err := Parse("---\nid: T0001\ntitle: 修 bug: 登入\nthen: [reviewer, boss]\n---\n\n## 交代\n內容\n")
	if err != nil {
		t.Fatal(err)
	}
	if meta["id"] != "T0001" || meta["title"] != "修 bug: 登入" || meta["then"] != "[reviewer, boss]" {
		t.Fatalf("meta = %#v", meta)
	}
	if body != "## 交代\n內容\n" {
		t.Fatalf("body = %q", body)
	}
}

func TestParseWithoutHeader(t *testing.T) {
	meta, body, err := Parse("只有內文")
	if err != nil || len(meta) != 0 || body != "只有內文" {
		t.Fatalf("meta=%v body=%q err=%v", meta, body, err)
	}
}

func TestParseUnclosedHeader(t *testing.T) {
	if _, _, err := Parse("---\nid: T1\n沒有結尾"); err == nil {
		t.Fatal("沒有結尾的檔頭應該報錯")
	}
}

func TestList(t *testing.T) {
	cases := map[string][]string{
		"":                 nil,
		"[]":               nil,
		"[a]":              {"a"},
		"[reviewer, boss]": {"reviewer", "boss"},
		"reviewer,boss":    {"reviewer", "boss"},
		"[ a ,  , b ]":     {"a", "b"},
	}
	for in, want := range cases {
		if got := List(in); !reflect.DeepEqual(got, want) {
			t.Errorf("List(%q) = %#v, want %#v", in, got, want)
		}
	}
}

func TestRenderRoundTrip(t *testing.T) {
	meta := map[string]string{"id": "T0002", "then": "[a, b]", "engine": ""}
	text := Render([]string{"id", "engine", "then"}, meta, "## 交代\nx\n")
	if text != "---\nid: T0002\nengine:\nthen: [a, b]\n---\n\n## 交代\nx\n" {
		t.Fatalf("render = %q", text)
	}
	m2, b2, err := Parse(text)
	if err != nil || m2["then"] != "[a, b]" || m2["engine"] != "" || b2 != "## 交代\nx\n" {
		t.Fatalf("round trip m=%v b=%q err=%v", m2, b2, err)
	}
}

func TestFormatList(t *testing.T) {
	if FormatList(nil) != "[]" || FormatList([]string{"a", "b"}) != "[a, b]" {
		t.Fatal(FormatList([]string{"a", "b"}))
	}
}
