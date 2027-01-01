//go:build !darwin && !windows

package main

func keepAwake()         {}
func totalMemoryGB() int { return 0 }
