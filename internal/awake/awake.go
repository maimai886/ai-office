// Package awake 在有工作時阻止電腦睡眠。
package awake

import "errors"

// ErrUnsupported 代表這個系統沒有可用的防睡眠方法。
var ErrUnsupported = errors.New("這個系統不支援防睡眠")

// Hold 阻止睡眠，回傳的 release 可以重複呼叫。enable 為 false 時什麼都不做。
func Hold(enable bool) (release func(), err error) {
	if !enable {
		return func() {}, nil
	}
	return hold()
}

// Supported 回報這台電腦能不能防睡眠。
func Supported() bool { return supported() }
