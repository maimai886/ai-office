// Package assets 把角色庫、流程範本、公司範本、辦公室網頁包進執行檔。
package assets

import "embed"

//go:embed library/*.md workflows/*.md templates/* web/*
var FS embed.FS
