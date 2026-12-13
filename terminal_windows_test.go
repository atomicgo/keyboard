//go:build windows

package keyboard

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"atomicgo.dev/keyboard/keys"
	"golang.org/x/sys/windows"
)

var procWriteConsoleInputW = kernel32.NewProc("WriteConsoleInputW")

// openConsole opens the console input of the test process, or skips the test
// if the process has no console.
func openConsole(t *testing.T) *windowsTerminal {
	t.Helper()

	name, err := windows.UTF16PtrFromString("CONIN$")
	if err != nil {
		t.Fatal(err)
	}

	handle, err := windows.CreateFile(name, windows.GENERIC_READ|windows.GENERIC_WRITE,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		t.Skipf("no console: %v", err)
	}

	var mode uint32

	err = windows.GetConsoleMode(handle, &mode)
	if err != nil {
		_ = windows.CloseHandle(handle)

		t.Skipf("no console: %v", err)
	}

	err = windows.FlushConsoleInputBuffer(handle)
	if err != nil {
		t.Fatal(err)
	}

	wt, err := newWindowsTerminal(handle)
	if err != nil {
		_ = windows.CloseHandle(handle)

		t.Fatalf("newWindowsTerminal() = %v; want nil", err)
	}

	var raw uint32
	if err := windows.GetConsoleMode(handle, &raw); err != nil || raw == mode {
		t.Errorf("newWindowsTerminal() left the console mode at %#x", raw)
	}

	t.Cleanup(func() {
		if err := windows.FlushConsoleInputBuffer(handle); err != nil {
			t.Error(err)
		}

		if err := wt.Close(); err != nil {
			t.Errorf("Close() = %v; want nil", err)
		}

		// Close closed the handle, so check the mode through a new one.
		restored, err := windows.CreateFile(name, windows.GENERIC_READ|windows.GENERIC_WRITE,
			windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil, windows.OPEN_EXISTING, 0, 0)
		if err != nil {
			t.Fatal(err)
		}
		defer windows.CloseHandle(restored)

		var after uint32
		if err := windows.GetConsoleMode(restored, &after); err != nil || after != mode {
			t.Errorf("Close() left the console mode at %#x; want %#x", after, mode)
		}
	})

	return wt
}

func writeRecords(t *testing.T, wt *windowsTerminal, records ...inputRecord) {
	t.Helper()

	if _, err := consoleInput(procWriteConsoleInputW, wt.handle, records); err != nil {
		t.Fatalf("WriteConsoleInputW() = %v; want nil", err)
	}
}

func keyRecord(down bool, vk, char uint16) inputRecord {
	record := inputRecord{eventType: windows.KEY_EVENT, repeatCount: 1, virtualKeyCode: vk, unicodeChar: char}
	if down {
		record.keyDown = 1
	}

	return record
}

func TestWindowsTerminalRead(t *testing.T) {
	wt := openConsole(t)

	writeRecords(t, wt,
		inputRecord{eventType: windows.FOCUS_EVENT},
		keyRecord(true, windows.VK_SHIFT, 0),
		keyRecord(true, 'A', 'a'),
		keyRecord(false, 'A', 'a'),
		keyRecord(true, 0, 0xd83d), // 😀 as a UTF-16 surrogate pair
		keyRecord(true, 0, 0xde00),
		keyRecord(true, 'Z', 0x1a), // Ctrl+Z
	)

	var got []byte

	buf := make([]byte, readBufferSize)

	for len(got) < len("a😀\x1a") {
		n, err := wt.Read(buf)
		if err != nil {
			t.Fatalf("Read() = %v; want nil", err)
		}

		got = append(got, buf[:n]...)
	}

	if want := "a😀\x1a"; string(got) != want {
		t.Errorf("Read() = %q; want %q", got, want)
	}
}

func TestWindowsTerminalCancel(t *testing.T) {
	wt := openConsole(t)

	// Records that ReadConsoleW skips must not make Read block in it.
	writeRecords(t, wt, inputRecord{eventType: windows.FOCUS_EVENT}, keyRecord(true, windows.VK_SHIFT, 0))

	readErr := make(chan error, 1)

	go func() {
		_, err := wt.Read(make([]byte, readBufferSize))
		readErr <- err
	}()

	wt.Cancel()
	wt.Cancel()

	if err := <-readErr; !errors.Is(err, errCanceled) {
		t.Errorf("Read() after Cancel = %v; want %v", err, errCanceled)
	}
}

// readWithin returns what the next Read of wt delivers, or fails the test if
// Read still blocks after a second.
func readWithin(t *testing.T, wt *windowsTerminal) (string, error) {
	t.Helper()

	type result struct {
		data string
		err  error
	}

	done := make(chan result, 1)

	go func() {
		buf := make([]byte, readBufferSize)
		n, err := wt.Read(buf)

		done <- result{string(buf[:n]), err}
	}()

	select {
	case r := <-done:
		return r.data, r.err
	case <-time.After(time.Second):
		wt.Cancel()
		<-done
		t.Fatal("Read() still blocks after a second")

		return "", nil
	}
}

func TestWindowsTerminalReadsCharacterOnKeyUp(t *testing.T) {
	wt := openConsole(t)

	// A character typed as Alt plus its code on the numeric keypad arrives
	// when Alt is released. The key up records of other keys repeat the
	// character of their key down record and are no input.
	writeRecords(t, wt,
		keyRecord(true, windows.VK_MENU, 0),
		keyRecord(false, windows.VK_MENU, 'é'),
		keyRecord(false, 'A', 'a'),
	)

	if got, err := readWithin(t, wt); err != nil || got != "é" {
		t.Errorf("Read() = %q, %v; want %q, nil", got, err, "é")
	}

	writeRecords(t, wt, keyRecord(true, 'B', 'b'))

	if got, err := readWithin(t, wt); err != nil || got != "b" {
		t.Errorf("Read() = %q, %v; want %q, nil", got, err, "b")
	}
}

func TestWindowsTerminalCancelLeavesInput(t *testing.T) {
	wt := openConsole(t)

	// A key press that is in the buffer when the terminal is canceled stays
	// there for the next terminal.
	writeRecords(t, wt, keyRecord(true, 'A', 'a'))
	wt.Cancel()

	if got, err := readWithin(t, wt); !errors.Is(err, errCanceled) || got != "" {
		t.Errorf("Read() after Cancel = %q, %v; want %q, %v", got, err, "", errCanceled)
	}

	var records [8]inputRecord

	count, err := consoleInput(procPeekConsoleInputW, wt.handle, records[:])
	if err != nil || count != 1 || records[0].unicodeChar != 'a' {
		t.Errorf("console input after a canceled Read holds %d records, %v; want the key press", count, err)
	}
}

func TestListenOnConsole(t *testing.T) {
	probe := openConsole(t)

	// Both answers are typed before the first listener starts.
	enter := keyRecord(true, windows.VK_RETURN, '\r')
	writeRecords(t, probe, keyRecord(true, 'Y', 'y'), enter, keyRecord(true, 'N', 'n'), enter)

	openTerminal = openSystemConsole

	t.Cleanup(func() { openTerminal = noTerminal })

	var mode uint32
	if err := windows.GetConsoleMode(probe.handle, &mode); err != nil {
		t.Fatal(err)
	}

	for _, want := range []string{"y", "n"} {
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)

		var got []keys.Key

		err := ListenContext(ctx, collect(&got, keys.Enter))

		cancel()

		if err != nil {
			t.Fatalf("ListenContext() = %v; want nil", err)
		}

		if !reflect.DeepEqual(got, []keys.Key{rk(want), {Code: keys.Enter}}) {
			t.Errorf("ListenContext() keys = %v; want [%s enter]", got, want)
		}

		var after uint32
		if err := windows.GetConsoleMode(probe.handle, &after); err != nil || after != mode {
			t.Errorf("ListenContext() left the console mode at %#x, %v; want %#x", after, err, mode)
		}
	}

	// A listener that is canceled while it waits returns and restores the mode.
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()

	if err := ListenContext(ctx, collect(new([]keys.Key), keys.Enter)); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("ListenContext() = %v; want %v", err, context.DeadlineExceeded)
	}
}
