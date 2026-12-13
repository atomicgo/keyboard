//go:build darwin || dragonfly || freebsd || netbsd || openbsd

package keyboard

import "golang.org/x/sys/unix"

// The ioctl requests that read and write the terminal mode.
const (
	termiosGet = unix.TIOCGETA
	termiosSet = unix.TIOCSETA
)
