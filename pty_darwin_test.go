package keyboard

import (
	"bytes"
	"testing"
	"unsafe"

	"golang.org/x/sys/unix"
)

// openPTY opens a pseudo terminal pair and returns the controller and the terminal side.
func openPTY(t *testing.T) (int, int) {
	t.Helper()

	controller, err := unix.Open("/dev/ptmx", unix.O_RDWR|unix.O_NOCTTY|unix.O_CLOEXEC, 0)
	if err != nil {
		t.Skipf("pseudo terminals are not available: %v", err)
	}

	t.Cleanup(func() { _ = unix.Close(controller) })

	for _, req := range []uint{unix.TIOCPTYGRANT, unix.TIOCPTYUNLK} {
		if err := unix.IoctlSetInt(controller, req, 0); err != nil {
			t.Fatalf("preparing the pseudo terminal: %v", err)
		}
	}

	// TIOCPTYGNAME writes the terminal name into a 128 byte buffer, which no
	// typed ioctl wrapper in x/sys/unix supports.
	var name [128]byte

	_, _, errno := unix.Syscall(unix.SYS_IOCTL, uintptr(controller), uintptr(unix.TIOCPTYGNAME), uintptr(unsafe.Pointer(&name[0]))) //nolint:gosec,staticcheck // x/sys/unix has no wrapper for this ioctl; the buffer has the size it expects
	if errno != 0 {
		t.Fatalf("getting the pseudo terminal name: %v", errno)
	}

	return controller, openTTY(t, string(name[:bytes.IndexByte(name[:], 0)]))
}

const termiosGet = unix.TIOCGETA
