//go:build aix || dragonfly || freebsd || linux || netbsd || openbsd || solaris

package keyboard

import "golang.org/x/sys/unix"

// checkWaitable reports whether waitReadable can wait on the given file
// descriptors. poll(2) has no limit on their values.
func checkWaitable(...int) error {
	return nil
}

// waitReadable blocks until the terminal or the wake-up pipe can be read or has
// hung up, and returns the file descriptor that is ready, preferring wake.
func waitReadable(fd, wake int) (int, error) {
	fds := []unix.PollFd{
		{Fd: int32(fd), Events: unix.POLLIN},   //nolint:gosec // file descriptors fit in int32
		{Fd: int32(wake), Events: unix.POLLIN}, //nolint:gosec // file descriptors fit in int32
	}

	if _, err := unix.Poll(fds, -1); err != nil {
		return -1, err
	}

	if fds[1].Revents != 0 {
		return wake, nil
	}

	return fd, nil
}
