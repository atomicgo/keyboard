package keyboard

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"atomicgo.dev/keyboard/keys"
)

// ErrAlreadyListening is returned by Listen when another Listen call is still running.
// Only one listener can own the terminal and the simulated key presses at a time.
var ErrAlreadyListening = errors.New("keyboard: a listener is already running")

// errNoTerminal is returned by openTerminal when stdin is not an interactive terminal.
var errNoTerminal = errors.New("keyboard: stdin is not a terminal")

// errCanceled is returned by terminal.Read after terminal.Cancel was called.
var errCanceled = errors.New("keyboard: read canceled")

const (
	// escapeTimeout is how long input that ends in the middle of an escape
	// sequence or a UTF-8 encoded rune waits for the rest before it is parsed
	// as it is. A lone Escape key press arrives this way.
	escapeTimeout = 50 * time.Millisecond

	// readerShutdownTimeout bounds how long Listen waits for the terminal reader
	// to return after it was canceled. On Unix the reader always returns at once;
	// the timeout only guards platforms where canceling a blocked read is best effort.
	readerShutdownTimeout = time.Second

	// readBufferSize is the size of a single read from the input.
	readBufferSize = 256
)

var (
	listening   atomic.Bool
	mockChannel = make(chan keys.Key)

	// openTerminal is a variable so tests can replace the system terminal.
	openTerminal = openSystemTerminal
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
// Raw mode also turns off output processing on Unix: write "\r\n" instead of
// "\n" to start a new line while ListenContext runs. The previous terminal mode
// is always restored before ListenContext returns, including when ctx is done,
// the callback returns an error, or it panics.
//
// Terminal answers that arrive on the input, such as cursor position reports,
// device attributes and OSC replies, are dropped instead of being delivered as
// key presses. Text pasted while bracketed paste mode is on is delivered with
// keys.Key.Paste set. An Escape key press is delivered after a short delay that
// tells it apart from the start of an escape sequence.
//
// Key presses sent with SimulateKeyPress are delivered as well. If stdin is not a
// terminal, only simulated key presses are delivered.
//
// ListenContext returns nil when the callback stops it, the callback's error if
// it returns one, ctx.Err() when ctx is done, and an error if reading from the
// terminal fails. It can be called any number of times, one after another. It
// returns ErrAlreadyListening if it is called while another call of Listen or
// ListenContext is still running, for example from inside the callback.
func ListenContext(ctx context.Context, onKeyPress func(key keys.Key) (stop bool, err error)) (err error) {
	if ctxErr := ctx.Err(); ctxErr != nil {
		return ctxErr
	}

	if !listening.CompareAndSwap(false, true) {
		return ErrAlreadyListening
	}
	defer listening.Store(false)

	l := &listener{
		parser:    parser{groupRunes: true},
		simulated: mockChannel,
		readError: func(err error) error {
			return fmt.Errorf("keyboard: failed to read from terminal: %w", err)
		},
	}

	term, openErr := openTerminal()

	switch {
	case openErr == nil:
		l.reader = startReader(term)

		defer func() {
			l.reader.stop()
			term.Cancel()

			select {
			case <-l.reader.exited:
			case <-time.After(readerShutdownTimeout):
			}

			if closeErr := term.Close(); closeErr != nil && err == nil {
				err = fmt.Errorf("keyboard: failed to restore terminal: %w", closeErr)
			}
		}()

	case errors.Is(openErr, errNoTerminal):
		// Without a terminal only simulated key presses can arrive.
	default:
		return openErr
	}

	return l.run(ctx, onKeyPress)
}

// ListenReader calls a callback function for every key press read from r. It
// is ListenReaderContext with a context that is never done.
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
// onKeyPress stops it or returns an error, ctx is done, or r is exhausted.
//
// Unlike ListenContext, it does not touch the terminal and ignores simulated key
// presses. It is meant for tests and for input that is not an interactive
// terminal, such as a pipe. Input is parsed like terminal input, except that
// every rune is delivered as a separate key, and "\r", "\n" and "\r\n" are each
// delivered as one keys.Enter.
//
// ListenReaderContext returns nil when the callback stops it, the callback's
// error if it returns one, ctx.Err() when ctx is done, io.EOF if r is exhausted
// first, and an error if reading from r fails.
//
// r is read on a separate goroutine, and only while ListenReaderContext waits for
// input. If ctx is done during a read that blocks, ListenReaderContext returns at
// once; the goroutine returns when the read does, and drops what it read. Close r
// to end such a read.
func ListenReaderContext(ctx context.Context, r io.Reader, onKeyPress func(key keys.Key) (stop bool, err error)) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	l := &listener{
		parser: parser{lineInput: true},
		reader: startReader(r),
		readError: func(err error) error {
			if errors.Is(err, io.EOF) {
				return io.EOF
			}

			return fmt.Errorf("keyboard: failed to read input: %w", err)
		},
	}
	defer l.reader.stop()

	return l.run(ctx, onKeyPress)
}

// SimulateKeyPress simulate a key press. It can be used to mock user stdin and test your application.
// It accepts runes, strings (one key press per rune), keys.KeyCode and keys.Key values,
// and blocks until a running Listen call has received every key press. Runes are
// delivered like typed ones, so '\r' arrives as keys.Enter and ' ' as keys.Space.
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
	for _, in := range input {
		switch key := in.(type) {
		case keys.Key:
			mockChannel <- key
		case rune:
			mockChannel <- runeKey(key)
		case string:
			for _, r := range key {
				mockChannel <- runeKey(r)
			}

		case keys.KeyCode:
			mockChannel <- keys.Key{Code: key}
		default:
			return fmt.Errorf("keyboard: cannot simulate key press of type %T", in)
		}
	}

	return nil
}

// listener delivers key presses from an input reader and from simulated key
// presses to a callback.
type listener struct {
	parser    parser
	reader    *reader         // nil when only simulated key presses arrive
	simulated <-chan keys.Key // nil when simulated key presses are ignored
	readError func(error) error
}

func (l *listener) run(ctx context.Context, onKeyPress func(key keys.Key) (stop bool, err error)) error {
	var (
		chunks  <-chan chunk
		pending []byte
		timeout <-chan time.Time
	)

	timer := time.NewTimer(escapeTimeout)
	timer.Stop()

	defer timer.Stop()

	if l.reader != nil {
		chunks = l.reader.chunks
	}

	for {
		if l.reader != nil {
			l.reader.request()
		}

		var (
			pressed []keys.Key
			readErr error
		)

		select {
		case <-ctx.Done():
			return ctx.Err()

		case key := <-l.simulated:
			pressed = []keys.Key{key}

		case c := <-chunks:
			l.reader.requested = false
			readErr = c.err

			var n int

			pending = append(pending, c.data...)
			pressed, n = l.parser.parse(pending, readErr != nil)
			pending = append(pending[:0], pending[n:]...)

			// Wait a little for the rest of a cut off sequence, then take it as it is.
			timer.Stop()

			timeout = nil

			if len(pending) > 0 {
				timer.Reset(escapeTimeout)
				timeout = timer.C
			}

		case <-timeout:
			timeout = nil
			pressed, _ = l.parser.parse(pending, true)
			pending = pending[:0]
		}

		for _, key := range pressed {
			stop, err := onKeyPress(key)
			if err != nil {
				return err
			}

			if stop {
				return nil
			}
		}

		if readErr != nil {
			return l.readError(readErr)
		}
	}
}

// chunk is the result of a single read.
type chunk struct {
	data []byte
	err  error
}

// reader reads from an io.Reader on its own goroutine. It reads only after a
// request, so it never consumes input that no listener asked for. The goroutine
// returns after stop, as soon as a pending read returns.
type reader struct {
	requests  chan struct{}
	requested bool
	chunks    chan chunk
	done      chan struct{}
	exited    chan struct{}
}

func startReader(r io.Reader) *reader {
	rd := &reader{
		requests: make(chan struct{}, 1),
		chunks:   make(chan chunk),
		done:     make(chan struct{}),
		exited:   make(chan struct{}),
	}

	go rd.loop(r)

	return rd
}

func (rd *reader) loop(r io.Reader) {
	defer close(rd.exited)

	buf := make([]byte, readBufferSize)

	for {
		select {
		case <-rd.requests:
		case <-rd.done:
			return
		}

		n, err := r.Read(buf)
		if errors.Is(err, errCanceled) {
			return
		}

		select {
		case rd.chunks <- chunk{data: slices.Clone(buf[:n]), err: err}:
		case <-rd.done:
			return
		}

		if err != nil {
			return
		}
	}
}

// request starts the next read unless one is already pending.
func (rd *reader) request() {
	if !rd.requested {
		rd.requested = true
		rd.requests <- struct{}{}
	}
}

// stop tells the goroutine to return. It does not wait.
func (rd *reader) stop() {
	close(rd.done)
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
