//go:build windows

package keyboard

import (
	"errors"
	"fmt"
	"slices"
	"unicode/utf16"
	"unicode/utf8"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/term"
)

var (
	kernel32              = windows.NewLazySystemDLL("kernel32.dll")
	procPeekConsoleInputW = kernel32.NewProc("PeekConsoleInputW")
	procReadConsoleInputW = kernel32.NewProc("ReadConsoleInputW")
)

// inputRecord is the INPUT_RECORD structure of the console API with the
// KEY_EVENT_RECORD member of its union spelled out.
type inputRecord struct {
	eventType       uint16
	_               uint16
	keyDown         int32
	repeatCount     uint16
	virtualKeyCode  uint16
	virtualScanCode uint16
	unicodeChar     uint16
	controlKeyState uint32
}

// windowsTerminal reads raw input from the console input buffer (CONIN$).
//
// Read waits on the console handle and on a cancel event, so Cancel can
// interrupt it without a read in flight. The console handle is signaled for
// mouse, focus and window events too, so Read only calls ReadConsoleW when a
// key press is in the buffer and drops the other records. A ReadConsoleW that
// still blocks is interrupted with CancelIoEx.
type windowsTerminal struct {
	cancelOnce

	handle windows.Handle
	event  windows.Handle
	state  *term.State
	// surrogate holds the first half of a UTF-16 surrogate pair that ended a read.
	surrogate uint16
}

func openSystemTerminal() (terminal, error) {
	if !term.IsTerminal(int(windows.Stdin)) {
		return nil, ErrNoTerminal
	}

	return openSystemConsole()
}

// openSystemConsole opens the console of the process, whatever stdin is.
func openSystemConsole() (terminal, error) {
	name, err := windows.UTF16PtrFromString("CONIN$")
	if err != nil {
		return nil, fmt.Errorf("keyboard: failed to open console input: %w", err)
	}

	handle, err := windows.CreateFile(name, windows.GENERIC_READ|windows.GENERIC_WRITE,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		return nil, fmt.Errorf("keyboard: failed to open console input: %w", err)
	}

	t, err := newWindowsTerminal(handle)
	if err != nil {
		_ = windows.CloseHandle(handle)

		return nil, err
	}

	return t, nil
}

func newWindowsTerminal(handle windows.Handle) (*windowsTerminal, error) {
	event, err := windows.CreateEvent(nil, 1, 0, nil)
	if err != nil {
		return nil, fmt.Errorf("keyboard: failed to create cancel event: %w", err)
	}

	// Raw mode turns off processed input, so Ctrl+C arrives as a key press
	// instead of a signal, and turns on virtual terminal input sequences.
	state, err := term.MakeRaw(int(handle))
	if err != nil {
		_ = windows.CloseHandle(event)

		return nil, fmt.Errorf("keyboard: failed to set raw mode: %w", err)
	}

	// Mouse and window events only wake Read up for nothing.
	var mode uint32
	if windows.GetConsoleMode(handle, &mode) == nil {
		_ = windows.SetConsoleMode(handle, mode&^(windows.ENABLE_MOUSE_INPUT|windows.ENABLE_WINDOW_INPUT))
	}

	return &windowsTerminal{handle: handle, event: event, state: state}, nil
}

func (t *windowsTerminal) Read(p []byte) (int, error) {
	for {
		if t.canceled.Load() {
			return 0, errCanceled
		}

		ready, err := windows.WaitForMultipleObjects([]windows.Handle{t.handle, t.event}, false, windows.INFINITE)
		if err != nil {
			return 0, fmt.Errorf("keyboard: failed to wait for console input: %w", err)
		}

		// The wait reports the console handle when both handles are signaled,
		// so a key press that arrives together with the cancellation must not
		// be read: it stays in the buffer for the next terminal.
		if ready != windows.WAIT_OBJECT_0 || t.canceled.Load() {
			return 0, errCanceled
		}

		hasKey, err := t.dropNonKeyRecords()
		if err != nil {
			return 0, err
		}

		if !hasKey {
			continue
		}

		n, err := t.readConsole(p)
		if err != nil && t.canceled.Load() {
			return 0, errCanceled
		}

		if err != nil || n > 0 {
			return n, err
		}
	}
}

// dropNonKeyRecords reports whether the input buffer holds a key press that
// ReadConsoleW returns. If it does not, it removes the records it saw, so the
// console handle is no longer signaled for them.
func (t *windowsTerminal) dropNonKeyRecords() (bool, error) {
	var records [64]inputRecord

	count, err := consoleInput(procPeekConsoleInputW, t.handle, records[:])
	if err != nil {
		return false, fmt.Errorf("keyboard: failed to peek console input: %w", err)
	}

	if slices.ContainsFunc(records[:count], isInput) {
		return true, nil
	}

	if count == 0 {
		return false, nil
	}

	_, err = consoleInput(procReadConsoleInputW, t.handle, records[:count])
	if err != nil {
		return false, fmt.Errorf("keyboard: failed to read console input: %w", err)
	}

	return false, nil
}

// isInput reports whether ReadConsoleW returns input for a record.
func isInput(record inputRecord) bool {
	switch {
	case record.eventType != windows.KEY_EVENT:
		return false
	case record.keyDown != 0:
		return record.unicodeChar != 0 || !isModifierKey(record.virtualKeyCode)
	default:
		// A character typed as Alt plus its code on the numeric keypad arrives
		// when Alt is released.
		return record.virtualKeyCode == windows.VK_MENU && record.unicodeChar != 0
	}
}

// consoleInput calls PeekConsoleInputW, ReadConsoleInputW or WriteConsoleInputW,
// which share a signature, and returns the number of records they handled.
func consoleInput(proc *windows.LazyProc, handle windows.Handle, records []inputRecord) (uint32, error) {
	var count uint32

	//nolint:gosec // the console API takes pointers to these buffers
	r, _, err := proc.Call(uintptr(handle), uintptr(unsafe.Pointer(&records[0])), uintptr(len(records)), uintptr(unsafe.Pointer(&count)))
	if r == 0 {
		return 0, err
	}

	return count, nil
}

// isModifierKey reports whether a virtual key code is a key that produces no
// input on its own, such as Shift or Caps Lock.
func isModifierKey(code uint16) bool {
	switch code {
	case windows.VK_SHIFT, windows.VK_CONTROL, windows.VK_MENU, windows.VK_CAPITAL,
		windows.VK_LWIN, windows.VK_RWIN, windows.VK_NUMLOCK, windows.VK_SCROLL,
		windows.VK_LSHIFT, windows.VK_RSHIFT, windows.VK_LCONTROL, windows.VK_RCONTROL,
		windows.VK_LMENU, windows.VK_RMENU:
		return true
	default:
		return false
	}
}

// readConsole reads UTF-16 input with ReadConsoleW and writes it to p as UTF-8.
// os.File is not used because it buffers console input, which leaves the handle
// unsignaled while data is pending, and it turns Ctrl+Z into the end of input.
func (t *windowsTerminal) readConsole(p []byte) (int, error) {
	// A UTF-16 code unit takes at most 3 bytes in UTF-8, a surrogate pair 4.
	buf := make([]uint16, max(1, len(p)/utf8.UTFMax))

	start := 0

	if t.surrogate != 0 {
		buf[0] = t.surrogate
		t.surrogate = 0
		start = 1
	}

	var read uint32

	err := windows.ReadConsole(t.handle, &buf[start], uint32(len(buf)-start), &read, nil) //nolint:gosec // the length is small
	if err != nil {
		return 0, err
	}

	units := buf[:start+int(read)]
	if len(units) > 0 && isHighSurrogate(units[len(units)-1]) {
		t.surrogate = units[len(units)-1]
		units = units[:len(units)-1]
	}

	n := 0
	for _, r := range utf16.Decode(units) {
		n += utf8.EncodeRune(p[n:], r)
	}

	return n, nil
}

// isHighSurrogate reports whether u is the first half of a UTF-16 surrogate pair.
func isHighSurrogate(u uint16) bool {
	return u >= 0xd800 && u < 0xdc00
}

func (t *windowsTerminal) Cancel() {
	t.cancel(func() {
		_ = windows.SetEvent(t.event)
		_ = windows.CancelIoEx(t.handle, nil)
	})
}

func (t *windowsTerminal) Close() error {
	return errors.Join(term.Restore(int(t.handle), t.state), windows.CloseHandle(t.event), windows.CloseHandle(t.handle))
}
