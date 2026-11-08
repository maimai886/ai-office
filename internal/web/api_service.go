package web

import "net/http"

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
	status := func() {
		installed, running, detail := a.d.Service.Status()
		writeJSON(w, http.StatusOK, map[string]any{"installed": installed, "running": running, "detail": detail})
	}
	if action == "" {
		if allow(w, r, http.MethodGet) {
			status()
		}
		return
	}
	if !post(w, r) {
		return
	}
	do := a.d.Service.Install
	if action == "uninstall" {
		do = a.d.Service.Uninstall
	}
	if err := do(); err != nil {
		jsonErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	status()
}
