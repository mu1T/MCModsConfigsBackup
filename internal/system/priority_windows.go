//go:build windows

package system

import "golang.org/x/sys/windows"

// BoostProcessPriority temporarily raises the process priority during heavy archive I/O.
// Returns a restore function that resets the priority back to normal.
func BoostProcessPriority() func() {
	handle := windows.CurrentProcess()
	_ = windows.SetPriorityClass(handle, windows.HIGH_PRIORITY_CLASS)
	return func() {
		_ = windows.SetPriorityClass(handle, windows.NORMAL_PRIORITY_CLASS)
	}
}
