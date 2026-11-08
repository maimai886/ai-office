package cli

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// 開源前確認 repo 裡沒有寫死某個人電腦上的路徑，例如 /Users/阿明/...。
func TestNoPersonalPaths(t *testing.T) {
	root, _ := filepath.Abs("../..")
	// 拆開寫，避免這個測試檔自己被抓到。
	pattern := regexp.MustCompile("/(" + "Users" + "|" + "home" + ")/[A-Za-z0-9_.-]+")
	skipDirs := map[string]bool{".git": true, ".superpowers": true, "data": true, "logs": true, "dist": true, "node_modules": true}
	textExt := map[string]bool{".go": true, ".md": true, ".sh": true, ".html": true, ".json": true, ".yaml": true, ".yml": true, ".txt": true, ".mod": true, ".ps1": true}

	filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if skipDirs[d.Name()] {
				return filepath.SkipDir
			}
			return nil
		}
		if !textExt[filepath.Ext(path)] || strings.HasSuffix(path, ".min.js") {
			return nil
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return nil
		}
		for i, line := range strings.Split(string(b), "\n") {
			if m := pattern.FindString(line); m != "" {
				rel, _ := filepath.Rel(root, path)
				t.Errorf("%s:%d 出現個人路徑 %q", rel, i+1, m)
			}
		}
		return nil
	})
}
