//go:build !windows

package system

// BoostProcessPriority is a no-op on non-Windows platforms.
func BoostProcessPriority() func() {
	return func() {}
}
