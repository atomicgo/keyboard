//go:build darwin

package keyboard

import (
	"fmt"

	"golang.org/x/sys/unix"
)

// fdSetSize is the number of file descriptors a unix.FdSet holds.
const fdSetSize = len(unix.FdSet{}.Bits) * 32

// checkWaitable reports whether waitReadable can wait on the given file
// descriptors. select(2) is used because poll(2) does not support terminal
// devices on macOS, and it only takes file descriptors below fdSetSize.
func checkWaitable(fds ...int) error {
	for _, fd := range fds {
		if fd >= fdSetSize {
			return fmt.Errorf("keyboard: file descriptor %d is too large for select", fd)
		}
	}

	return nil
}

// waitReadable blocks until the terminal or the wake-up pipe can be read or has
// hung up, and returns the file descriptor that is ready, preferring wake.
func waitReadable(fd, wake int) (int, error) {
	var readSet unix.FdSet

	readSet.Zero()
	readSet.Set(fd)
	readSet.Set(wake)

	if _, err := unix.Select(max(fd, wake)+1, &readSet, nil, nil, nil); err != nil {
		return -1, err
	}

	if readSet.IsSet(wake) {
		return wake, nil
	}

	return fd, nil
}
