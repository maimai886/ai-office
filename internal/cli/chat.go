package cli

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/maimai886/ai-office/internal/chat"
	"github.com/maimai886/ai-office/internal/company"
	"github.com/maimai886/ai-office/internal/roster"
)

// cmdChat 在公司聊天室以老闆身分發言，或查看最近的對話。
func cmdChat(c *ctx, co *company.Company, args []string) error {
	flags, pos := parse(args)
	text := strings.TrimSpace(strings.Join(pos, " "))
	_, hasTail := flags["tail"]
	thread, hasThread := flags["thread"]
	if text == "" || hasTail || hasThread {
		if text != "" {
			return usageError{"發言和查看不能同時使用。發言：office chat \"訊息\"；查看：office chat --tail N 或 --thread <編號>"}
		}
		var msgs []chat.Message
		var err error
		if hasThread {
			if thread == "" {
				return usageError{"--thread 後面要接訊息編號"}
			}
			msgs, err = chat.Thread(co.Chat(), thread)
		} else {
			n := 20
			if v := flags["tail"]; v != "" {
				n, err = strconv.Atoi(v)
				if err != nil || n < 1 {
					return usageError{"--tail 後面要接大於 0 的整數"}
				}
			}
			msgs, err = chat.Recent(co.Chat(), n)
		}
		if err != nil {
			return err
		}
		if len(msgs) == 0 {
			c.printf("聊天室還沒有訊息。\n")
			return nil
		}
		titles := roleTitles(co)
		for _, m := range msgs {
			c.printf("%s\n", chatLine(m, titles))
		}
		return nil
	}
	m, err := chat.Append(co.Chat(), chat.Message{From: "boss", Text: text, Kind: chat.KindChat}, time.Now())
	if err != nil {
		return err
	}
	c.printf("已送出（%s）。被 @ 到的成員會在排程器下一輪回覆。\n", m.ID)
	return nil
}

func roleTitles(co *company.Company) map[string]string {
	titles := map[string]string{"boss": "老闆"}
	if hired, err := roster.Hired(co.Dir); err == nil {
		for _, r := range hired {
			titles[r.Name] = r.Title
		}
	}
	return titles
}

// chatLine 輸出一行：時間 職稱：文字；系統訊息前面加 ·。
func chatLine(m chat.Message, titles map[string]string) string {
	clock := m.TS
	if len(clock) >= 16 {
		clock = clock[11:16]
	}
	text := strings.ReplaceAll(strings.TrimSpace(m.Text), "\n", " ")
	if m.From == "system" {
		return fmt.Sprintf("· %s %s", clock, text)
	}
	who := or(titles[m.From], m.From)
	return fmt.Sprintf("%s %s：%s", clock, who, text)
}
