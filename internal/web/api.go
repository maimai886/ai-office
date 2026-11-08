package web

import (
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"

	"github.com/maimai886/ai-office/internal/company"
)

const (
	errCrossOrigin = "只接受本機網頁送來的請求"
	errBadJSON     = "送來的內容不是正確的 JSON"
	errMethod      = "不支援這個方法"
	errNotFound    = "沒有這個功能"
)

// api 放新的 API。每個請求都重新開一份工作區，不碰排程器正在用的設定物件。
type api struct {
	c *company.Company
	d Deps
}

func (a *api) open(w http.ResponseWriter) (*company.Company, bool) {
	co, err := company.Open(a.c.Dir)
	if err != nil {
		jsonErr(w, http.StatusInternalServerError, "讀工作區失敗："+err.Error())
		return nil, false
	}
	return co, true
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

func jsonErr(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

// originOK 擋掉其他網站：Origin 只能是本機、而且埠號要和這個伺服器相同，
// 本機別的埠上的網頁也算別的網站。瀏覽器標的來源也不能是別的網站。
func originOK(r *http.Request) bool {
	switch r.Header.Get("Sec-Fetch-Site") {
	case "", "same-origin", "none":
	default:
		return false
	}
	o := r.Header.Get("Origin")
	if o == "" {
		return true
	}
	u, err := url.Parse(o)
	if err != nil || u.Scheme != "http" || u.Path != "" {
		return false
	}
	switch u.Hostname() {
	case "127.0.0.1", "localhost", "::1":
	default:
		return false
	}
	_, port, err := net.SplitHostPort(r.Host)
	if err != nil {
		port = ""
	}
	return u.Port() == port
}

// sameOrigin 只接受本機網頁送來的 JSON POST，擋掉其他網站偷送表單。
func sameOrigin(r *http.Request) bool {
	return r.Method == http.MethodPost && strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") && originOK(r)
}

// loopbackHost 確認網址是本機，擋掉把別的網域指到 127.0.0.1 來偷讀的網站。
func loopbackHost(r *http.Request) bool {
	host := r.Host
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	host = strings.Trim(host, "[]")
	return host == "127.0.0.1" || host == "localhost" || host == "::1"
}

// hostGuard 網址不是本機就回 403，擋掉把別的網域指到 127.0.0.1 來讀寫的網站。
func hostGuard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !loopbackHost(r) {
			jsonErr(w, http.StatusForbidden, "只接受用 127.0.0.1 或 localhost 開的網頁")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// allow 方法不對就回 405。
func allow(w http.ResponseWriter, r *http.Request, methods ...string) bool {
	for _, m := range methods {
		if r.Method == m {
			return true
		}
	}
	w.Header().Set("Allow", strings.Join(methods, ", "))
	jsonErr(w, http.StatusMethodNotAllowed, errMethod)
	return false
}

// post 只接受 POST，而且要通過同源檢查。
func post(w http.ResponseWriter, r *http.Request) bool {
	if !allow(w, r, http.MethodPost) {
		return false
	}
	if !sameOrigin(r) {
		jsonErr(w, http.StatusForbidden, errCrossOrigin)
		return false
	}
	return true
}

// readJSON 讀 JSON 內容，最多 1MB；空的內容當成空物件。
func readJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(v)
	if err != nil && !errors.Is(err, io.EOF) {
		jsonErr(w, http.StatusBadRequest, errBadJSON)
		return false
	}
	return true
}
