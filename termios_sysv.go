//go:build aix || linux || solaris

package keyboard

import "golang.org/x/sys/unix"

// The ioctl requests that read and write the terminal mode.
const (
	termiosGet = unix.TCGETS
	termiosSet = unix.TCSETS
)
