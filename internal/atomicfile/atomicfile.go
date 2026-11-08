// Package atomicfile 先寫暫存檔再改名，別的程式同時讀也不會讀到寫一半的檔。
package atomicfile

import (
	"os"
	"path/filepath"
	"time"
)

// 下面兩個變數測試時換掉，模擬改名失敗、不真的等。
var (
	rename = os.Rename
	sleep  = time.Sleep
)

const (
	tries     = 10
	retryWait = 10 * time.Millisecond
)

// Rename 改名失敗時每 10 毫秒再試，最多 10 次。
// Windows 上別的程式正開著目標檔時改名會被拒絕，通常等一下就好。
func Rename(oldPath, newPath string) error {
	var err error
	for i := 0; i < tries; i++ {
		if i > 0 {
			sleep(retryWait)
		}
		if err = rename(oldPath, newPath); err == nil {
			return nil
		}
	}
	return err
}

// Write 在同一個資料夾建一個名字不重複的暫存檔，寫完再改名蓋掉 path。
// 暫存檔名不重複，兩個程式同時存同一個檔也不會互相搶。
func Write(path string, data []byte, perm os.FileMode) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+"-*.tmp")
	if err != nil {
		return err
	}
	name := tmp.Name()
	_, werr := tmp.Write(data)
	cerr := tmp.Close()
	if werr == nil {
		werr = cerr
	}
	if werr == nil {
		werr = os.Chmod(name, perm)
	}
	if werr == nil {
		werr = Rename(name, path)
	}
	if werr != nil {
		os.Remove(name)
	}
	return werr
}
