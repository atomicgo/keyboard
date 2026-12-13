package keyboard

import (
	"context"
	"errors"
	"fmt"
	"io"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"atomicgo.dev/keyboard/keys"
)

// ErrAlreadyListening is returned by Listen, ListenContext and Reader.Listen
// when another call on the same input is still running. Only one listener can
// read an input at a time.
var ErrAlreadyListening = errors.New("keyboard: a listener is already running")

// ErrNoTerminal is returned by Listen and ListenContext when stdin is not an
// interactive terminal, for example because it is a pipe or a file. Use a
// Reader to read key presses from such an input.
var ErrNoTerminal = errors.New("keyboard: stdin is not a terminal")

// errCanceled is returned by terminal.Read after terminal.Cancel was called.
var errCanceled = errors.New("keyboard: read canceled")

const (
	// escapeTimeout is how long terminal input that is a key press on its own
	// and also the start of an escape sequence waits for the rest of the
	// sequence. A lone Escape key press arrives this way.
	escapeTimeout = 50 * time.Millisecond

	// sequenceTimeout is how long the start of an escape sequence that is no
	// key press on its own waits for its rest before it is dropped. A terminal
	// writes a sequence in one piece, so a pause in the middle of one comes
	// from the connection, and the rest still follows.
	sequenceTimeout = time.Second

	// readerShutdownTimeout bounds how long Listen waits for the terminal reader
	// to return after it was canceled. On Unix the reader always returns at once;
	// the timeout only guards platforms where canceling a blocked read is best effort.
	readerShutdownTimeout = time.Second

	// readBufferSize is the size of a single read from the input.
	readBufferSize = 256
)

var (
	mockChannel = make(chan keys.Key)

	// openTerminal is a variable so tests can replace the system terminal.
	openTerminal = openSystemTerminal

	// inTest reports whether the program is a test binary. It is a variable so
	// the tests of this package can act as an ordinary program.
	inTest = testing.Testing

	// terminalInput reads the key presses of every Listen and ListenContext
	// call. Its input is the terminal that the running call has opened.
	terminalInput = &Reader{terminal: true, parser: parser{groupRunes: true}}
)

// terminal is an interactive input device that has been switched to raw mode.
type terminal interface {
	// Read blocks until input is available. It returns errCanceled after Cancel was called.
	Read(p []byte) (int, error)
	// Cancel unblocks a pending Read. It is safe to call from another goroutine.
	Cancel()
	// Close restores the original terminal mode and releases all resources.
	Close() error
}

// Listen calls a callback function when a key is pressed. It is ListenContext
// with a context that is never done.
//
// Simple example:
//
//	keyboard.Listen(func(key keys.Key) (stop bool, err error) {
//		if key.Code == keys.CtrlC {
//			return true, nil // Stop listener by returning true on Ctrl+C
//		}
//
//		fmt.Println("\r" + key.String()) // Print every key press
//		return false, nil // Return false to continue listening
//	})
func Listen(onKeyPress func(key keys.Key) (stop bool, err error)) error {
	return ListenContext(context.Background(), onKeyPress)
}

// ListenContext calls onKeyPress for every key pressed in the terminal until
// onKeyPress stops it or returns an error, or ctx is done.
//
// The terminal is switched to raw mode while ListenContext runs, so Ctrl+C is
// delivered to the callback as keys.CtrlC instead of interrupting the program.
// Only input is raw: output is processed as before, so "\n" still starts a new
// line. The previous terminal mode is always restored before ListenContext
// returns, including when ctx is done, the callback returns an error, or it
// panics.
//
// The mode is not restored if the program ends while ListenContext runs, which
// leaves the shell without echo. Do not call os.Exit in the callback. SIGTERM
// and SIGHUP end the program as well: catch them, for example with
// signal.NotifyContext, and cancel ctx.
//
// Terminal answers that arrive on the input, such as cursor position reports,
// device attributes and OSC replies, are dropped instead of being delivered as
// key presses. A listener cannot receive them, so a program that queries the
// terminal reads the answer before it listens. The cursor position report for
// row 1 looks like a function key: "\x1b[1;2R" is delivered as keys.F15 and
// "\x1b[1;3R" as Alt+F3. Query the position with "\x1b[?6n", whose answer
// matches no key.
//
// Text pasted while bracketed paste mode is on is delivered as one key with
// keys.Key.Paste set.
//
// An Escape key press is delivered 50 milliseconds after it arrives, unless
// more input follows it in that time: an escape also starts the sequences that
// other keys send. The same holds for Alt+[ and Alt+O, which send the first two
// bytes of such a sequence. An escape sequence that is cut off after more than
// that is not typed out as text: it is dropped if its rest does not arrive
// within a second.
//
// Key presses sent with SimulateKeyPress are delivered as well.
//
// If stdin is not a terminal, ListenContext returns ErrNoTerminal at once and
// leaves the input alone. A test binary is the exception: tests run without a
// terminal, so there ListenContext waits for simulated key presses.
//
// ListenContext returns nil when the callback stops it, the callback's error if
// it returns one, ctx.Err() when ctx is done, and an error if reading from the
// terminal fails. It returns ErrAlreadyListening if it is called while another
// call of Listen or ListenContext is still running, for example from inside the
// callback.
//
// ListenContext can be called any number of times, one after another. Input that
// a call has read but not delivered goes to the next call, so key presses that
// were typed ahead for the next prompt are not lost.
func ListenContext(ctx context.Context, onKeyPress func(key keys.Key) (stop bool, err error)) (err error) {
	if ctxErr := ctx.Err(); ctxErr != nil {
		return ctxErr
	}

	in := terminalInput

	if !in.busy.CompareAndSwap(false, true) {
		return ErrAlreadyListening
	}
	defer in.busy.Store(false)

	term, openErr := openTerminal()

	switch {
	case openErr == nil:
		in.src = term

		defer func() {
			in.src = nil

			term.Cancel()
			in.finishRead()

			if closeErr := term.Close(); closeErr != nil && err == nil {
				err = fmt.Errorf("keyboard: failed to restore terminal: %w", closeErr)
			}
		}()

	case errors.Is(openErr, ErrNoTerminal) && inTest():
		// A test has no terminal and sends its key presses with SimulateKeyPress.
	default:
		return openErr
	}

	return in.listen(ctx, onKeyPress)
}

// ListenReader calls a callback function for every key press read from r. It
// is ListenReaderContext with a context that is never done, and like it meant
// for a single listener on r.
//
// Example:
//
//	keyboard.ListenReader(strings.NewReader("y\r"), func(key keys.Key) (stop bool, err error) {
//		fmt.Println(key) // Prints "y", then "enter"
//		return key.Code == keys.Enter, nil
//	})
func ListenReader(r io.Reader, onKeyPress func(key keys.Key) (stop bool, err error)) error {
	return ListenReaderContext(context.Background(), r, onKeyPress)
}

// ListenReaderContext calls onKeyPress for every key press read from r until
// onKeyPress stops it or returns an error, ctx is done, or r is exhausted. It
// is a Reader that is used for a single Listen call.
//
// Input that ListenReaderContext has read from r but not delivered when it
// returns is discarded: key presses after the one that stopped it, and the
// result of a read that still blocks when ctx is done. To listen on the same
// input again without losing any of it, create a Reader with NewReader and
// call its Listen method every time.
func ListenReaderContext(ctx context.Context, r io.Reader, onKeyPress func(key keys.Key) (stop bool, err error)) error {
	return NewReader(r).Listen(ctx, onKeyPress)
}

// SimulateKeyPress simulate a key press. It can be used to mock user stdin and test your application.
// It accepts runes, strings (one key press per rune), keys.KeyCode and keys.Key values,
// and blocks until a running Listen call has received every key press. Runes are
// delivered like typed ones, so '\r' arrives as keys.Enter and ' ' as keys.Space.
//
// SimulateKeyPress is SimulateKeyPressContext with a context that is never done.
// It blocks forever if no Listen call receives the key presses.
//
// Example:
//
//	go func() {
//		keyboard.SimulateKeyPress("Hello")             // Simulate key press for every letter in string
//		keyboard.SimulateKeyPress(keys.Enter)          // Simulate key press for Enter
//		keyboard.SimulateKeyPress(keys.CtrlShiftRight) // Simulate key press for Ctrl+Shift+Right
//		keyboard.SimulateKeyPress('x')                 // Simulate key press for a single rune
//		keyboard.SimulateKeyPress('x', keys.Down, 'a') // Simulate key presses for multiple inputs
//	}()
func SimulateKeyPress(input ...any) error {
	return SimulateKeyPressContext(context.Background(), input...)
}

// SimulateKeyPressContext simulates key presses like SimulateKeyPress, and
// stops when ctx is done.
//
// Only Listen and ListenContext receive simulated key presses. A call blocks
// while no listener runs, and between two listeners. Key presses are handed
// over one by one, so a listener that stops early leaves the rest waiting for
// the next listener. SimulateKeyPressContext returns nil once every key press
// was received, and ctx.Err() if ctx is done first. The key presses that were
// received until then stay delivered.
//
// ListenReader, ListenReaderContext and Reader.Listen never receive simulated
// key presses. Write the input they read instead.
func SimulateKeyPressContext(ctx context.Context, input ...any) error {
	for _, in := range input {
		pressed, err := simulatedKeys(in)
		if err != nil {
			return err
		}

		for _, key := range pressed {
			select {
			case mockChannel <- key:
			case <-ctx.Done():
				return ctx.Err()
			}
		}
	}

	return nil
}

// simulatedKeys returns the key presses that an argument of SimulateKeyPress
// stands for.
func simulatedKeys(in any) ([]keys.Key, error) {
	switch key := in.(type) {
	case keys.Key:
		return []keys.Key{key}, nil
	case keys.KeyCode:
		return []keys.Key{{Code: key}}, nil
	case rune:
		return []keys.Key{runeKey(key)}, nil
	case string:
		pressed := make([]keys.Key, 0, len(key))
		for _, r := range key {
			pressed = append(pressed, runeKey(r))
		}

		return pressed, nil

	default:
		return nil, fmt.Errorf("keyboard: cannot simulate key press of type %T", in)
	}
}

// cancelOnce is embedded by terminal implementations to make Cancel idempotent.
type cancelOnce struct {
	once     sync.Once
	canceled atomic.Bool
}

func (c *cancelOnce) cancel(f func()) {
	c.once.Do(func() {
		c.canceled.Store(true)
		f()
	})
}
