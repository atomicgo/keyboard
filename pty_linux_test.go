package keyboard

import (
	"strconv"
	"testing"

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

	err = unix.IoctlSetPointerInt(controller, unix.TIOCSPTLCK, 0)
	if err != nil {
		t.Fatalf("unlocking the pseudo terminal: %v", err)
	}

	number, err := unix.IoctlGetInt(controller, unix.TIOCGPTN)
	if err != nil {
		t.Fatalf("getting the pseudo terminal number: %v", err)
	}

	return controller, openTTY(t, "/dev/pts/"+strconv.Itoa(number))
}

const termiosGet = unix.TCGETS
