//go:build darwin || linux

package keyboard

import (
	"context"
	"errors"
	"io"
	"os/signal"
	"reflect"
	"sync/atomic"
	"testing"
	"time"

	"atomicgo.dev/keyboard/keys"
	"golang.org/x/sys/unix"
	"golang.org/x/term"
)

func openTTY(t *testing.T, name string) int {
	t.Helper()

	tty, err := unix.Open(name, unix.O_RDWR|unix.O_NOCTTY|unix.O_CLOEXEC, 0)
	if err != nil {
		t.Fatalf("opening %s: %v", name, err)
	}

	t.Cleanup(func() { _ = unix.Close(tty) })

	return tty
}

func termios(t *testing.T, fd int) *unix.Termios {
	t.Helper()

	state, err := unix.IoctlGetTermios(fd, termiosGet)
	if err != nil {
		t.Fatalf("getting the terminal mode: %v", err)
	}

	return state
}

// checkRestored fails the test if the terminal mode differs from before. The
// PENDIN flag is ignored: BSD kernels set it whenever canonical mode is turned
// back on.
func checkRestored(t *testing.T, name string, before *unix.Termios, fd int) {
	t.Helper()

	after := termios(t, fd)
	if after.Iflag != before.Iflag || after.Oflag != before.Oflag || after.Cflag != before.Cflag ||
		after.Lflag&^unix.PENDIN != before.Lflag&^unix.PENDIN {
		t.Errorf("%s left the terminal mode at %+v; want %+v", name, *after, *before)
	}
}

func TestUnixTerminal(t *testing.T) {
	controller, tty := openPTY(t)
	before := termios(t, tty)

	ut, err := newUnixTerminal(tty, false)
	if err != nil {
		t.Fatalf("newUnixTerminal() = %v; want nil", err)
	}

	raw := termios(t, tty)
	if raw.Lflag&(unix.ICANON|unix.ECHO|unix.ISIG) != 0 {
		t.Error("newUnixTerminal() left canonical mode, echo or signals on")
	}

	// Programs print "\n" while they listen and expect it to start a new line.
	if before.Oflag&unix.OPOST == 0 {
		t.Fatal("the pseudo terminal starts without output processing")
	}

	if raw.Oflag != before.Oflag {
		t.Errorf("newUnixTerminal() changed the output flags from %#x to %#x", before.Oflag, raw.Oflag)
	}

	// Ctrl+C has to arrive as a byte instead of raising SIGINT.
	_, err = unix.Write(controller, []byte{0x03})
	if err != nil {
		t.Fatal(err)
	}

	buf := make([]byte, 16)

	n, err := ut.Read(buf)
	if err != nil || n != 1 || buf[0] != 0x03 {
		t.Errorf("Read() = %q, %v; want %q, nil", buf[:n], err, "\x03")
	}

	// Cancel has to unblock a pending Read, whether or not it has started yet.
	readErr := make(chan error, 1)

	go func() {
		_, err := ut.Read(buf)
		readErr <- err
	}()

	ut.Cancel()
	ut.Cancel()

	if err := <-readErr; !errors.Is(err, errCanceled) {
		t.Errorf("Read() after Cancel = %v; want %v", err, errCanceled)
	}

	if err := ut.Close(); err != nil {
		t.Fatalf("Close() = %v; want nil", err)
	}

	checkRestored(t, "Close()", before, tty)

	if !term.IsTerminal(tty) {
		t.Error("Close() closed a file descriptor it does not own")
	}
}

func TestUnixTerminalCancelLeavesInput(t *testing.T) {
	controller, tty := openPTY(t)

	ut, err := newUnixTerminal(tty, false)
	if err != nil {
		t.Fatalf("newUnixTerminal() = %v; want nil", err)
	}

	// A key press that waits in the terminal when the read is canceled is not
	// read: it stays there for the next terminal.
	_, err = unix.Write(controller, []byte("a"))
	if err != nil {
		t.Fatal(err)
	}

	ut.Cancel()

	buf := make([]byte, 16)

	n, err := ut.Read(buf)
	if !errors.Is(err, errCanceled) || n != 0 {
		t.Fatalf("Read() after Cancel = %q, %v; want no input, %v", buf[:n], err, errCanceled)
	}

	err = ut.Close()
	if err != nil {
		t.Fatalf("Close() = %v; want nil", err)
	}

	next, err := newUnixTerminal(tty, false)
	if err != nil {
		t.Fatalf("newUnixTerminal() = %v; want nil", err)
	}

	defer next.Close()

	n, err = next.Read(buf)
	if err != nil || string(buf[:n]) != "a" {
		t.Errorf("Read() of the next terminal = %q, %v; want %q, nil", buf[:n], err, "a")
	}
}

// trackedTerminal counts the Read calls that have not returned yet.
type trackedTerminal struct {
	terminal

	reading atomic.Int32
}

func (tt *trackedTerminal) Read(p []byte) (int, error) {
	tt.reading.Add(1)
	defer tt.reading.Add(-1)

	return tt.terminal.Read(p)
}

func TestListenContextPseudoTerminal(t *testing.T) {
	controller, tty := openPTY(t)
	before := termios(t, tty)

	var (
		tracked *trackedTerminal
		input   string
	)

	// Input is typed after the switch to raw mode, as a canonical mode terminal
	// holds it back until a newline.
	openTerminal = func() (terminal, error) {
		ut, err := newUnixTerminal(tty, false)
		if err != nil {
			return nil, err
		}

		if _, err := unix.Write(controller, []byte(input)); err != nil {
			t.Error(err)
		}

		tracked = &trackedTerminal{terminal: ut}

		return tracked, nil
	}

	t.Cleanup(func() { openTerminal = noTerminal })

	input = "\x1b[1;5Cq\x1b[?62;22c\x03"

	var got []keys.Key

	if err := Listen(collect(&got, keys.CtrlC)); err != nil {
		t.Fatalf("Listen() = %v; want nil", err)
	}

	if want := []keys.Key{{Code: keys.CtrlRight}, rk("q"), {Code: keys.CtrlC}}; !reflect.DeepEqual(got, want) {
		t.Errorf("Listen() keys = %v; want %v", got, want)
	}

	checkRestored(t, "Listen()", before, tty)

	// Cancel the context while the reader waits for input that never comes.
	ctx, cancel := context.WithCancel(t.Context())
	input = "a"

	err := ListenContext(ctx, func(keys.Key) (bool, error) {
		cancel()

		return false, nil
	})
	if !errors.Is(err, context.Canceled) {
		t.Errorf("ListenContext() = %v; want %v", err, context.Canceled)
	}

	if n := tracked.reading.Load(); n != 0 {
		t.Errorf("ListenContext() returned with %d reads still blocked", n)
	}

	checkRestored(t, "ListenContext()", before, tty)
}

func TestListenReturnsErrorOfHungUpTerminal(t *testing.T) {
	// A program that ignores SIGHUP outlives its terminal. Every read of the
	// terminal then fails at once.
	signal.Ignore(unix.SIGHUP)
	defer signal.Reset(unix.SIGHUP)

	controller, tty := openPTY(t)

	var tracked *countingTerminal

	openTerminal = func() (terminal, error) {
		ut, err := newUnixTerminal(tty, false)
		if err != nil {
			return nil, err
		}

		tracked = &countingTerminal{terminal: ut}

		return tracked, nil
	}

	t.Cleanup(func() { openTerminal = noTerminal })

	calls := 0
	errs := make(chan error, 1)

	go func() {
		errs <- Listen(func(keys.Key) (bool, error) {
			calls++

			return false, nil
		})
	}()

	// Hang up, whether the listener already waits for input or not.
	if err := unix.Close(controller); err != nil {
		t.Fatal(err)
	}

	select {
	case err := <-errs:
		// Linux fails the read with EIO, and the BSDs report the end of the input.
		if !errors.Is(err, unix.EIO) && !errors.Is(err, io.EOF) {
			t.Errorf("Listen() on a hung up terminal = %v; want %v or %v", err, unix.EIO, io.EOF)
		}

	case <-time.After(5 * time.Second):
		t.Fatal("Listen() on a hung up terminal did not return")
	}

	if calls != 0 {
		t.Errorf("Listen() called the callback %d times without input; want 0", calls)
	}

	if tracked != nil && tracked.reads.Load() > 1 {
		t.Errorf("Listen() read the hung up terminal %d times; want 1 at most", tracked.reads.Load())
	}

	// The next listener fails as well, when it opens the terminal or when it
	// reads from it.
	if err := Listen(collect(new([]keys.Key), keys.Enter)); err == nil {
		t.Error("Listen() on a terminal that is gone = nil; want an error")
	}
}

// countingTerminal counts the Read calls of a terminal.
type countingTerminal struct {
	terminal

	reads atomic.Int32
}

func (ct *countingTerminal) Read(p []byte) (int, error) {
	ct.reads.Add(1)

	return ct.terminal.Read(p)
}

func TestListenStopsWhileTerminalReadBlocks(t *testing.T) {
	_, tty := openPTY(t)
	before := termios(t, tty)

	openTerminal = func() (terminal, error) {
		return newUnixTerminal(tty, false)
	}

	t.Cleanup(func() { openTerminal = noTerminal })

	// No input arrives, so the read still blocks when the simulated key press
	// stops the listener. Interrupting it is a normal end.
	simulate(t, keys.Enter)

	if err := Listen(collect(new([]keys.Key), keys.Enter)); err != nil {
		t.Errorf("Listen() = %v; want nil", err)
	}

	checkRestored(t, "Listen()", before, tty)
}
