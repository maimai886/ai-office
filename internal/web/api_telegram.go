package web

import (
	"net/http"
	"strings"
)

// telegram：GET status；POST setup、test、unbind。回應裡永遠沒有完整 token。
func (a *api) telegram(w http.ResponseWriter, r *http.Request) {
	action := r.PathValue("action")
	switch action {
	case "status", "setup", "test", "unbind":
	default:
		jsonErr(w, http.StatusNotFound, errNotFound)
		return
	}
	if a.d.Telegram == nil {
		jsonErr(w, http.StatusServiceUnavailable, "這裡沒有啟用 Telegram 設定")
		return
	}
	if action == "status" {
		if allow(w, r, http.MethodGet) {
			writeJSON(w, http.StatusOK, a.d.Telegram.Status())
		}
		return
	}
	if !post(w, r) {
		return
	}
	switch action {
	case "setup":
		var req struct {
			Token string `json:"token"`
		}
		if !readJSON(w, r, &req) {
			return
		}
		token := strings.TrimSpace(req.Token)
		if token == "" {
			jsonErr(w, http.StatusBadRequest, "請貼上 BotFather 給的 token")
			return
		}
		name, err := a.d.Telegram.Setup(token)
		if err != nil {
			jsonErr(w, http.StatusBadRequest, strings.ReplaceAll(err.Error(), token, "****"))
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"bot_name": name})
	case "test":
		if err := a.d.Telegram.Test(); err != nil {
			jsonErr(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	case "unbind":
		if err := a.d.Telegram.Unbind(); err != nil {
			jsonErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, a.d.Telegram.Status())
	}
}
