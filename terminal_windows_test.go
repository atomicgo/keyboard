//go:build windows

package keyboard

import (
	"errors"
	"testing"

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
