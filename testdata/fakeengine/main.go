// 假的 AI 工具，測試用，不花任何 AI 用量，三個平台都能跑。
// 從提示裡找出任務編號或聊天編號當 key，照 $FAKE_DIR 裡的劇本檔動作：
//
//	<key>          這次要印的內容，找不到就用 default
//	<key>.<n>      第 n 次呼叫這個 key 時改用這個檔，優先於 <key>
//	<key>.sleep    先睡幾秒
//	<key>.touch    在目前資料夾建立這個檔名，模擬改了檔案
//	<key>.exit     用這個代碼結束，模擬當掉
//	<key>.spawn    啟動自己的一個子程序，子程序睡 2 秒後建立標記檔，本體再睡 5 秒。
//	               檔案內容是標記檔路徑，空的就用 $FAKE_DIR/child-marker
//	echo           只要這個檔存在，就多印收到的提示與目前資料夾
//	calls.log      每次呼叫追加一行 JSON：key、n、args、prompt
//
// key 的找法：提示裡有「這次的任務 T0001」就用 T0001，否則找「# 聊天 20261108-0001」用編號。
// 提示從 stdin 讀，stdin 是空的就把命令列參數用空格接起來。
// 找不到任何輸出檔也沒有 default 時，印一份 result: done 的回報。
package main

import (
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var (
	taskRe = regexp.MustCompile(`這次的任務 (T\d+)`)
	chatRe = regexp.MustCompile(`# 聊天 (\S+)`)
)

func main() {
	if marker := os.Getenv("FAKE_CHILD_MARKER"); marker != "" {
		time.Sleep(2 * time.Second)
		os.WriteFile(marker, []byte("alive"), 0o644)
		return
	}
	dir := os.Getenv("FAKE_DIR")
	data, _ := io.ReadAll(os.Stdin)
	prompt := string(data)
	if strings.TrimSpace(prompt) == "" {
		prompt = strings.Join(os.Args[1:], " ")
	}
	key := ""
	if m := taskRe.FindStringSubmatch(prompt); m != nil {
		key = m[1]
	} else if m := chatRe.FindStringSubmatch(prompt); m != nil {
		key = m[1]
	}
	n := countCalls(dir, key) + 1
	logCall(dir, key, n, prompt)

	os.Stdout.WriteString("假成員收到 " + key + "\n")
	if exists(dir, "echo") {
		wd, _ := os.Getwd()
		os.Stdout.WriteString("提示：" + prompt + "\n工作資料夾：" + wd + "\n")
	}
	if s := readFile(dir, key+".sleep"); s != "" {
		if f, err := strconv.ParseFloat(strings.TrimSpace(s), 64); err == nil {
			time.Sleep(time.Duration(f * float64(time.Second)))
		}
	}
	if name := strings.TrimSpace(readFile(dir, key+".touch")); name != "" {
		os.WriteFile(name, nil, 0o644)
	}
	if exists(dir, key+".spawn") {
		spawnChild(dir, strings.TrimSpace(readFile(dir, key+".spawn")))
		time.Sleep(5 * time.Second)
	}
	out := filepath.Join(dir, key+"."+strconv.Itoa(n))
	if _, err := os.Stat(out); err != nil {
		out = filepath.Join(dir, key)
		if _, err := os.Stat(out); err != nil {
			out = filepath.Join(dir, "default")
		}
	}
	if b, err := os.ReadFile(out); err == nil {
		os.Stdout.Write(b)
	} else if key == "" || !exists(dir, key+".exit") {
		os.Stdout.WriteString("===OFFICE-REPORT===\nresult: done\nsummary: 假成員完成\n---\n完成\n===END===\n")
	}
	if c := strings.TrimSpace(readFile(dir, key+".exit")); c != "" {
		code, _ := strconv.Atoi(c)
		os.Exit(code)
	}
}

func spawnChild(dir, marker string) {
	if marker == "" {
		marker = filepath.Join(dir, "child-marker")
	}
	exe, err := os.Executable()
	if err != nil {
		return
	}
	cmd := exec.Command(exe)
	cmd.Env = append(os.Environ(), "FAKE_CHILD_MARKER="+marker)
	cmd.Start()
}

func exists(dir, name string) bool {
	_, err := os.Stat(filepath.Join(dir, name))
	return err == nil
}

func readFile(dir, name string) string {
	b, _ := os.ReadFile(filepath.Join(dir, name))
	return string(b)
}

type call struct {
	Key    string   `json:"key"`
	N      int      `json:"n"`
	Args   []string `json:"args"`
	Prompt string   `json:"prompt"`
}

func countCalls(dir, key string) int {
	c := 0
	for _, line := range strings.Split(readFile(dir, "calls.log"), "\n") {
		var cl call
		if json.Unmarshal([]byte(line), &cl) == nil && cl.Key == key {
			c++
		}
	}
	return c
}

func logCall(dir, key string, n int, prompt string) {
	line, _ := json.Marshal(call{Key: key, N: n, Args: os.Args[1:], Prompt: prompt})
	f, err := os.OpenFile(filepath.Join(dir, "calls.log"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	f.Write(append(line, '\n'))
}
