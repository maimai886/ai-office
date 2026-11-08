// Package telegram 是最小的 Telegram Bot API 用戶端。
package telegram

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// ErrUnauthorized 代表 token 無效，呼叫端應停止機器人。
var ErrUnauthorized = errors.New("telegram: token 無效")

const maxRunes = 4000

// RetryError 是 Telegram 回 429 要求等一下再呼叫，RetryAfter 是要等的時間。
type RetryError struct {
	RetryAfter time.Duration
	msg        string
}

func (e *RetryError) Error() string { return e.msg }

type Client struct {
	Token string
	Base  string
	HTTP  *http.Client
}

type User struct {
	ID        int64  `json:"id"`
	Username  string `json:"username"`
	FirstName string `json:"first_name"`
}

type Chat struct {
	ID   int64  `json:"id"`
	Type string `json:"type"` // private 是私訊，group、supergroup、channel 是群組或頻道
}

type Msg struct {
	MessageID int64  `json:"message_id"`
	From      User   `json:"from"`
	Chat      Chat   `json:"chat"`
	Text      string `json:"text"`
	ReplyTo   *Msg   `json:"reply_to_message"`
}

type Update struct {
	UpdateID int64 `json:"update_id"`
	Message  *Msg  `json:"message"`
}

type envelope struct {
	OK          bool            `json:"ok"`
	Description string          `json:"description"`
	Result      json.RawMessage `json:"result"`
	Parameters  struct {
		RetryAfter int `json:"retry_after"`
	} `json:"parameters"`
}

// clean 把錯誤文字中的 token 換成 ***。
func (c *Client) clean(s string) string {
	if c.Token == "" {
		return s
	}
	return strings.ReplaceAll(s, c.Token, "***")
}

func (c *Client) fail(format string, a ...any) error {
	return errors.New(c.clean(fmt.Sprintf(format, a...)))
}

func (c *Client) call(ctx context.Context, method string, params any, out any) error {
	base := c.Base
	if base == "" {
		base = "https://api.telegram.org"
	}
	hc := c.HTTP
	if hc == nil {
		hc = &http.Client{Timeout: 40 * time.Second}
	}
	body, err := json.Marshal(params)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		base+"/bot"+c.Token+"/"+method, bytes.NewReader(body))
	if err != nil {
		return c.fail("telegram %s 建立請求失敗：%v", method, err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := hc.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return c.fail("telegram %s 連線失敗：%v", method, err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 10<<20))
	if err != nil {
		return c.fail("telegram %s 讀取回應失敗：%v", method, err)
	}
	var env envelope
	jerr := json.Unmarshal(raw, &env)
	// token 格式不對時 Telegram 回 404，當成 token 無效處理
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusNotFound {
		return fmt.Errorf("%w：%s", ErrUnauthorized, c.clean(env.Description))
	}
	if resp.StatusCode == http.StatusTooManyRequests {
		return &RetryError{
			RetryAfter: time.Duration(env.Parameters.RetryAfter) * time.Second,
			msg:        c.clean(fmt.Sprintf("telegram %s 呼叫太頻繁，%d 秒後再試：%s", method, env.Parameters.RetryAfter, env.Description)),
		}
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return c.fail("telegram %s 回應 HTTP %d：%s", method, resp.StatusCode, env.Description)
	}
	if jerr != nil {
		return c.fail("telegram %s 回應格式錯誤：%v", method, jerr)
	}
	if !env.OK {
		return c.fail("telegram %s 失敗：%s", method, env.Description)
	}
	if out == nil {
		return nil
	}
	if err := json.Unmarshal(env.Result, out); err != nil {
		return c.fail("telegram %s 結果格式錯誤：%v", method, err)
	}
	return nil
}

func (c *Client) GetMe(ctx context.Context) (User, error) {
	var u User
	err := c.call(ctx, "getMe", struct{}{}, &u)
	return u, err
}

// GetUpdates 長輪詢，timeoutSec 應小於 HTTP 逾時 40 秒。
func (c *Client) GetUpdates(ctx context.Context, offset int64, timeoutSec int) ([]Update, error) {
	var ups []Update
	err := c.call(ctx, "getUpdates", map[string]any{
		"offset":  offset,
		"timeout": timeoutSec,
	}, &ups)
	return ups, err
}

// Send 送純文字，超過 4000 字會切成多則，回傳最後一則的 message_id。
func (c *Client) Send(ctx context.Context, chatID int64, text string) (int64, error) {
	var last int64
	for _, chunk := range splitText(text) {
		var m Msg
		err := c.call(ctx, "sendMessage", map[string]any{
			"chat_id": chatID,
			"text":    chunk,
		}, &m)
		if err != nil {
			return last, err
		}
		last = m.MessageID
	}
	return last, nil
}

// splitText 依字元切塊，優先在區塊內最後一個換行處斷開。
func splitText(text string) []string {
	r := []rune(text)
	if len(r) == 0 {
		return []string{""}
	}
	var out []string
	for len(r) > maxRunes {
		cut := maxRunes
		for i := maxRunes - 1; i > 0; i-- {
			if r[i] == '\n' {
				cut = i + 1
				break
			}
		}
		out = append(out, string(r[:cut]))
		r = r[cut:]
	}
	return append(out, string(r))
}
