//go:build !windows

package motion

func Reduced() bool {
	return false
}
