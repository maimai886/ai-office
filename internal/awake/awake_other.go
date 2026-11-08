//go:build !darwin && !linux && !windows

package awake

func supported() bool { return false }

func hold() (func(), error) { return nil, ErrUnsupported }
