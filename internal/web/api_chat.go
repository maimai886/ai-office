package web

import (
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/maimai886/ai-office/internal/chat"
)

// chatMaxRunes 是網頁一則發言的字數上限。
const chatMaxRunes = 4000

// chat：GET 不帶 after 回最近 50 則，帶 after 回那則之後的新訊息；POST 以老闆身分發言。
func (a *api) chat(w http.ResponseWriter, r *http.Request) {
	if !allow(w, r, http.MethodGet, http.MethodPost) {
		return
	}
	if r.Method == http.MethodGet {
		var msgs []chat.Message
		var err error
		if after := r.URL.Query().Get("after"); after != "" {
			if msgs, err = chat.After(a.c.Chat(), after); err != nil {
				jsonErr(w, http.StatusBadRequest, "after 的訊息編號格式不對，要像 20261108-0001")
				return
			}
		} else if msgs, err = chat.Recent(a.c.Chat(), 50); err != nil {
			jsonErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		if msgs == nil {
			msgs = []chat.Message{}
		}
		writeJSON(w, http.StatusOK, msgs)
		return
	}
	if !post(w, r) {
		return
	}
	var req struct {
		Text string `json:"text"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	text := strings.TrimSpace(req.Text)
	if text == "" {
		jsonErr(w, http.StatusBadRequest, "訊息是空的")
		return
	}
	if utf8.RuneCountInString(text) > chatMaxRunes {
		jsonErr(w, http.StatusBadRequest, "訊息太長，最多 4000 字")
		return
	}
	m, err := chat.Append(a.c.Chat(), chat.Message{From: "boss", Text: text, Kind: chat.KindChat}, time.Now())
	if err != nil {
		jsonErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, m)
}
