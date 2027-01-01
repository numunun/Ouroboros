//go:build darwin

package ui

import "C"

//export obTerminate
func obTerminate() {
	if onTerminate != nil {
		onTerminate()
	}
}
