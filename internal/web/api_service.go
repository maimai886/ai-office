package web

import (
	"net/http"

	"github.com/maimai886/ai-office/internal/service"
)

// service：GET /api/service 看狀態；POST /api/service/install、uninstall。
func (a *api) service(w http.ResponseWriter, r *http.Request) {
	action := r.PathValue("action")
	if action != "" && action != "install" && action != "uninstall" {
		jsonErr(w, http.StatusNotFound, errNotFound)
		return
	}
	if a.d.Service == nil {
		jsonErr(w, http.StatusServiceUnavailable, "這裡沒有啟用背景服務設定")
		return
	}
	status := func(hint string) {
		installed, running, detail := a.d.Service.Status()
		body := map[string]any{"installed": installed, "running": running, "detail": detail}
		if hint != "" {
			body["hint"] = hint
		}
		writeJSON(w, http.StatusOK, body)
	}
	if action == "" {
		if allow(w, r, http.MethodGet) {
			status("")
		}
		return
	}
	if !post(w, r) {
		return
	}
	do, hint := a.d.Service.Install, service.InstalledHint
	if action == "uninstall" {
		do, hint = a.d.Service.Uninstall, ""
	}
	if err := do(); err != nil {
		jsonErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	status(hint)
}
