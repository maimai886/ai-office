package web

import (
	"net/http"

	"github.com/maimai886/ai-office/internal/company"
	"github.com/maimai886/ai-office/internal/config"
)

type settingView struct {
	Key     string   `json:"key"`
	Label   string   `json:"label"`
	Kind    string   `json:"kind"`
	Choices []string `json:"choices"`
	Value   string   `json:"value"`
}

// getSettings 依 config.Settings 的順序列出所有設定，網頁照這份清單產生表單。
func getSettings(w http.ResponseWriter, c *company.Company) {
	co, err := company.Open(c.Dir)
	if err != nil {
		jsonErr(w, http.StatusInternalServerError, "讀設定失敗："+err.Error())
		return
	}
	out := []settingView{}
	for _, s := range config.Settings {
		choices := append([]string{}, s.Choices...)
		out = append(out, settingView{Key: s.Key, Label: s.Label, Kind: s.Kind(), Choices: choices, Value: s.Get(co.Cfg)})
	}
	writeJSON(w, http.StatusOK, out)
}
