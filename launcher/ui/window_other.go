//go:build !darwin && !windows

package ui

func (o Window) native(url string) bool { return false }
