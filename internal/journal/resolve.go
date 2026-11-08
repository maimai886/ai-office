package journal

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// ErrNotFound 代表找不到這份日誌。
var ErrNotFound = errors.New("找不到日誌")

// ErrOutside 代表路徑落在日誌資料夾外面。
var ErrOutside = errors.New("只能查看日誌資料夾底下的檔案")

// ResolveFile 找出 runsDir 底下的一份日誌，回傳真實路徑。
// 純檔名會在裡面找，同名檔取最新的一天，其他天的寫法放在 others；有斜線的當成路徑，
// 跟著捷徑解開之後還必須落在 runsDir 裡面，否則回 ErrOutside。
func ResolveFile(runsDir, name string) (path string, others []string, err error) {
	root, err := filepath.EvalSymlinks(runsDir)
	if err != nil {
		return "", nil, fmt.Errorf("%w：日誌資料夾 %s 不存在", ErrNotFound, runsDir)
	}
	if abs, err := filepath.Abs(root); err == nil {
		root = abs
	}
	var target string
	if !strings.ContainsAny(name, `/\`) {
		var found []string
		for _, n := range []string{name, name + ".md"} {
			filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
				if err == nil && !d.IsDir() && d.Name() == n {
					found = append(found, p)
				}
				return nil
			})
			if len(found) > 0 {
				break
			}
		}
		// 每天編號重新算，同名檔取最新的一天
		sort.Strings(found)
		if len(found) > 0 {
			target = found[len(found)-1]
			for _, p := range found[:len(found)-1] {
				others = append(others, filepath.Base(filepath.Dir(p))+"/"+filepath.Base(p))
			}
		}
	} else {
		cands := []string{name}
		if !filepath.IsAbs(name) {
			cands = append(cands, filepath.Join(root, name))
		}
		for _, cand := range cands {
			if st, err := os.Stat(cand); err == nil && !st.IsDir() {
				target = cand
				break
			}
		}
	}
	if target == "" {
		return "", nil, fmt.Errorf("%w %s", ErrNotFound, name)
	}
	real, err := filepath.EvalSymlinks(target)
	if err != nil {
		return "", nil, fmt.Errorf("%w %s", ErrNotFound, name)
	}
	if abs, err := filepath.Abs(real); err == nil {
		real = abs
	}
	rel, err := filepath.Rel(root, real)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return "", nil, fmt.Errorf("%w：%s", ErrOutside, runsDir)
	}
	return real, others, nil
}
