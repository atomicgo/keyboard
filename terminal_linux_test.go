package keyboard

import (
	"os"
	"os/signal"
	"runtime"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

func TestUnixTerminalReadRetriesAfterSignal(t *testing.T) {
	controller, tty := openPTY(t)

	ut, err := newUnixTerminal(tty, false)
	if err != nil {
		t.Fatalf("newUnixTerminal() = %v; want nil", err)
	}

	defer ut.Close()

	// Catch the signal, so it interrupts the wait without ending the test.
	signals := make(chan os.Signal, 64)

	signal.Notify(signals, unix.SIGUSR1)
	defer signal.Stop(signals)

	type result struct {
		data string
		err  error
	}

	thread := make(chan int, 1)
	done := make(chan result, 1)

	go func() {
		// The signals are sent to this thread, which then waits in Read.
		runtime.LockOSThread()

		defer runtime.UnlockOSThread()

		thread <- unix.Gettid()

		buf := make([]byte, 16)
		n, err := ut.Read(buf)

		done <- result{string(buf[:n]), err}
	}()

	tid := <-thread

	for range 50 {
		if err := unix.Tgkill(unix.Getpid(), tid, unix.SIGUSR1); err != nil {
			t.Fatal(err)
		}

		time.Sleep(time.Millisecond)
	}

	select {
	case r := <-done:
		t.Fatalf("Read() = %q, %v while signals arrived; want it to keep waiting", r.data, r.err)
	default:
	}

	if len(signals) == 0 {
		t.Fatal("no signal arrived")
	}

	if _, err := unix.Write(controller, []byte("z")); err != nil {
		t.Fatal(err)
	}

	if r := <-done; r.err != nil || r.data != "z" {
		t.Errorf("Read() after the signals = %q, %v; want %q, nil", r.data, r.err, "z")
	}
}
