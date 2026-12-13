package keyboard

import (
	"context"
	"errors"
	"io"
	"os"
	"reflect"
	"strings"
	"sync"
	"testing"
	"testing/iotest"
	"testing/synctest"
	"time"

	"atomicgo.dev/keyboard/keys"
)

func TestMain(m *testing.M) {
	// Never touch the terminal the tests run in. Tests that need terminal input
	// install a fakeTerminal instead.
	openTerminal = noTerminal

	os.Exit(m.Run())
}

func noTerminal() (terminal, error) {
	return nil, ErrNoTerminal
}

// fakeTerminal is an in-memory terminal that counts how often it was restored.
// Create it inside a synctest bubble, so a blocked Read counts as idle. Every
// open returns a new fakeSession that reads from the same input.
type fakeTerminal struct {
	input   chan string
	readErr error
	// onCancel is input that a Read returns when it is canceled while it blocks.
	onCancel string

	mu     sync.Mutex
	closed int
	reads  int
}

func newFakeTerminal(input ...string) *fakeTerminal {
	ft := &fakeTerminal{input: make(chan string, 16+len(input))}

	for _, in := range input {
		ft.input <- in
	}

	return ft
}

func (ft *fakeTerminal) open() (terminal, error) {
	return &fakeSession{ft: ft, done: make(chan struct{})}, nil
}

func (ft *fakeTerminal) closeCount() int {
	ft.mu.Lock()
	defer ft.mu.Unlock()

	return ft.closed
}

func (ft *fakeTerminal) readCount() int {
	ft.mu.Lock()
	defer ft.mu.Unlock()

	return ft.reads
}

// fakeSession is a fakeTerminal between open and Close.
type fakeSession struct {
	cancelOnce

	ft   *fakeTerminal
	done chan struct{}
}

func (fs *fakeSession) Read(p []byte) (int, error) {
	fs.ft.mu.Lock()
	fs.ft.reads++
	fs.ft.mu.Unlock()

	select {
	case in := <-fs.ft.input:
		return copy(p, in), nil
	case <-fs.done:
		return 0, errCanceled
	default:
	}

	if fs.ft.readErr != nil {
		return 0, fs.ft.readErr
	}

	select {
	case in := <-fs.ft.input:
		return copy(p, in), nil
	case <-fs.done:
		if fs.ft.onCancel != "" {
			return copy(p, fs.ft.onCancel), nil
		}

		return 0, errCanceled
	}
}

func (fs *fakeSession) Cancel() {
	fs.cancel(func() { close(fs.done) })
}

func (fs *fakeSession) Close() error {
	fs.ft.mu.Lock()
	defer fs.ft.mu.Unlock()

	fs.ft.closed++

	return nil
}

// useTerminal makes Listen use ft. Inside a synctest bubble it also replaces
// the channel of simulated key presses with one that belongs to the bubble.
func useTerminal(t *testing.T, ft *fakeTerminal) {
	t.Helper()

	openTerminal = ft.open
	mock := mockChannel
	mockChannel = make(chan keys.Key)

	t.Cleanup(func() {
		openTerminal = noTerminal
		mockChannel = mock
	})
}

// collect returns a callback that records every key and stops at stopCode.
func collect(got *[]keys.Key, stopCode keys.KeyCode) func(keys.Key) (bool, error) {
	return func(key keys.Key) (bool, error) {
		*got = append(*got, key)

		return key.Code == stopCode, nil
	}
}

func simulate(t *testing.T, input ...any) {
	t.Helper()

	errs := make(chan error, 1)

	go func() {
		errs <- SimulateKeyPress(input...)
	}()

	t.Cleanup(func() {
		if err := <-errs; err != nil {
			t.Errorf("SimulateKeyPress(%v) = %v; want nil", input, err)
		}
	})
}

func TestSimulateKeyPress(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		useTerminal(t, newFakeTerminal())
		simulate(t, 'a', "b c", '\r', keys.Key{Code: keys.Up, AltPressed: true}, keys.Tab, keys.Enter)

		var got []keys.Key

		if err := Listen(collect(&got, keys.Enter)); err != nil {
			t.Fatalf("Listen() = %v; want nil", err)
		}

		want := []keys.Key{rk("a"), rk("b"), space, rk("c"), {Code: keys.Enter}}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("Listen() keys = %v; want %v", got, want)
		}

		got = nil

		if err := Listen(collect(&got, keys.Enter)); err != nil {
			t.Fatalf("Listen() = %v; want nil", err)
		}

		want = []keys.Key{alt(keys.Key{Code: keys.Up}), {Code: keys.Tab}, {Code: keys.Enter}}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("Listen() keys = %v; want %v", got, want)
		}
	})
}

func TestSimulateKeyPressWithoutTerminal(t *testing.T) {
	simulate(t, "x", keys.Enter)

	var got []keys.Key

	if err := Listen(collect(&got, keys.Enter)); err != nil {
		t.Fatalf("Listen() = %v; want nil", err)
	}

	if want := []keys.Key{rk("x"), {Code: keys.Enter}}; !reflect.DeepEqual(got, want) {
		t.Errorf("Listen() keys = %v; want %v", got, want)
	}
}

func TestListenWithoutTerminal(t *testing.T) {
	// Outside of a test, nothing can arrive without a terminal.
	inTest = func() bool { return false }

	t.Cleanup(func() { inTest = testing.Testing })

	called := false

	err := Listen(func(keys.Key) (bool, error) {
		called = true

		return true, nil
	})
	if !errors.Is(err, ErrNoTerminal) || called {
		t.Errorf("Listen() = %v, callback called: %v; want %v and no call", err, called, ErrNoTerminal)
	}

	// The failed call must not leave the listener marked as running.
	if err := ListenContext(t.Context(), collect(new([]keys.Key), keys.Enter)); !errors.Is(err, ErrNoTerminal) {
		t.Errorf("ListenContext() = %v; want %v", err, ErrNoTerminal)
	}
}

func TestSimulateKeyPressUnsupportedType(t *testing.T) {
	if err := SimulateKeyPress(3.14); err == nil {
		t.Error("SimulateKeyPress(3.14) = nil; want an error")
	}

	if err := SimulateKeyPressContext(t.Context(), 3.14); err == nil {
		t.Error("SimulateKeyPressContext(3.14) = nil; want an error")
	}
}

func TestSimulateKeyPressContext(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		useTerminal(t, newFakeTerminal())

		// Nothing listens, so the key press is never received.
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()

		if err := SimulateKeyPressContext(ctx, 'a'); !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("SimulateKeyPressContext() without a listener = %v; want %v", err, context.DeadlineExceeded)
		}

		// A listener that stops early receives the first keys only.
		errs := make(chan error, 1)

		go func() {
			ctx, cancel := context.WithTimeout(t.Context(), time.Second)
			defer cancel()

			errs <- SimulateKeyPressContext(ctx, "ab", keys.Enter, 'c')
		}()

		var got []keys.Key

		if err := Listen(collect(&got, keys.Enter)); err != nil {
			t.Fatalf("Listen() = %v; want nil", err)
		}

		if want := []keys.Key{rk("a"), rk("b"), {Code: keys.Enter}}; !reflect.DeepEqual(got, want) {
			t.Errorf("Listen() keys = %v; want %v", got, want)
		}

		if err := <-errs; !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("SimulateKeyPressContext() after the listener stopped = %v; want %v", err, context.DeadlineExceeded)
		}

		// All keys are received: no error.
		go func() {
			errs <- SimulateKeyPressContext(t.Context(), keys.Key{Code: keys.Up}, keys.Enter)
		}()

		got = nil

		if err := Listen(collect(&got, keys.Enter)); err != nil {
			t.Fatalf("Listen() = %v; want nil", err)
		}

		if err := <-errs; err != nil || len(got) != 2 {
			t.Errorf("SimulateKeyPressContext() = %v with %d keys received; want nil and 2", err, len(got))
		}
	})
}

func TestListenCanBeCalledRepeatedly(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ft := newFakeTerminal()
		useTerminal(t, ft)

		for i := range 5 {
			ft.input <- "x\r"

			var got []keys.Key

			if err := Listen(collect(&got, keys.Enter)); err != nil {
				t.Fatalf("Listen() #%d = %v; want nil", i, err)
			}

			if want := []keys.Key{rk("x"), {Code: keys.Enter}}; !reflect.DeepEqual(got, want) {
				t.Fatalf("Listen() #%d keys = %v; want %v", i, got, want)
			}
		}

		if got := ft.closeCount(); got != 5 {
			t.Errorf("terminal restored %d times; want 5", got)
		}
	})
}

func TestListenRestoresTerminalOnCallbackError(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ft := newFakeTerminal("q")
		useTerminal(t, ft)

		wantErr := errors.New("callback failed")

		err := Listen(func(keys.Key) (bool, error) {
			return false, wantErr
		})
		if !errors.Is(err, wantErr) {
			t.Errorf("Listen() = %v; want %v", err, wantErr)
		}

		if got := ft.closeCount(); got != 1 {
			t.Errorf("terminal restored %d times; want 1", got)
		}
	})
}

func TestListenRestoresTerminalOnPanic(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ft := newFakeTerminal("q")
		useTerminal(t, ft)

		func() {
			defer func() {
				if recover() == nil {
					t.Error("Listen() did not pass on the callback panic")
				}
			}()

			_ = Listen(func(keys.Key) (bool, error) {
				panic("boom")
			})
		}()

		if got := ft.closeCount(); got != 1 {
			t.Errorf("terminal restored %d times; want 1", got)
		}

		// The panic must not leave the listener marked as running.
		ft.input <- "\r"

		if err := Listen(collect(new([]keys.Key), keys.Enter)); err != nil {
			t.Errorf("Listen() after a panic = %v; want nil", err)
		}
	})
}

func TestListenDeliversTerminalInput(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		// Sequences and runes split across reads arrive as whole keys.
		ft := newFakeTerminal("\x1b[A", "ab", "\x1b[1;", "5C", "\x1b", "[B", "\xc3", "\xa4", "\x1b]11;rgb:0/0/0\x07", "\x1b[200~y\x1b[201~", "\x03")
		useTerminal(t, ft)

		var got []keys.Key

		if err := Listen(collect(&got, keys.CtrlC)); err != nil {
			t.Fatalf("Listen() = %v; want nil", err)
		}

		want := []keys.Key{
			{Code: keys.Up}, rk("ab"), {Code: keys.CtrlRight}, {Code: keys.Down}, rk("ä"), paste("y"), {Code: keys.CtrlC},
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("Listen() keys = %v; want %v", got, want)
		}

		if got := ft.closeCount(); got != 1 {
			t.Errorf("terminal restored %d times; want 1", got)
		}
	})
}

func TestListenEscapeTimeout(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ft := newFakeTerminal()
		useTerminal(t, ft)

		keysCh := make(chan keys.Key, 10)
		errCh := make(chan error, 1)

		go func() {
			errCh <- Listen(func(key keys.Key) (bool, error) {
				keysCh <- key

				return key.Code == keys.CtrlC, nil
			})
		}()

		ft.input <- "\x1b"

		synctest.Wait()

		if len(keysCh) != 0 {
			t.Fatalf("Listen() delivered %v before the escape timeout", <-keysCh)
		}

		time.Sleep(escapeTimeout)
		synctest.Wait()

		if got, want := <-keysCh, (keys.Key{Code: keys.Escape}); !reflect.DeepEqual(got, want) {
			t.Errorf("Listen() key after the timeout = %v; want %v", got, want)
		}

		// The rest of a sequence that arrives within the timeout completes it.
		ft.input <- "\x1b["

		time.Sleep(escapeTimeout - time.Millisecond)

		ft.input <- "A"

		synctest.Wait()

		if got, want := <-keysCh, (keys.Key{Code: keys.Up}); !reflect.DeepEqual(got, want) {
			t.Errorf("Listen() key = %v; want %v", got, want)
		}

		ft.input <- "\x03"

		if err := <-errCh; err != nil {
			t.Errorf("Listen() = %v; want nil", err)
		}
	})
}

func TestListenContextCancel(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ft := newFakeTerminal("a")
		useTerminal(t, ft)

		ctx, cancel := context.WithCancel(t.Context())

		var got []keys.Key

		err := ListenContext(ctx, func(key keys.Key) (bool, error) {
			got = append(got, key)

			cancel()

			return false, nil
		})
		if !errors.Is(err, context.Canceled) {
			t.Errorf("ListenContext() = %v; want %v", err, context.Canceled)
		}

		if want := []keys.Key{rk("a")}; !reflect.DeepEqual(got, want) {
			t.Errorf("ListenContext() keys = %v; want %v", got, want)
		}

		if got := ft.closeCount(); got != 1 {
			t.Errorf("terminal restored %d times; want 1", got)
		}

		// synctest.Test fails if the reader goroutine is still blocked in Read.
	})
}

func TestListenContextTimeout(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ft := newFakeTerminal()
		useTerminal(t, ft)

		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()

		err := ListenContext(ctx, collect(new([]keys.Key), keys.Enter))
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("ListenContext() = %v; want %v", err, context.DeadlineExceeded)
		}

		if got := ft.closeCount(); got != 1 {
			t.Errorf("terminal restored %d times; want 1", got)
		}

		// The read that the timeout canceled is no error for the next listener.
		ft.input <- "\r"

		if err := Listen(collect(new([]keys.Key), keys.Enter)); err != nil {
			t.Errorf("Listen() after a canceled listener = %v; want nil", err)
		}
	})
}

func TestListenContextAlreadyDone(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	openTerminal = func() (terminal, error) {
		t.Error("ListenContext() opened the terminal for a done context")

		return nil, ErrNoTerminal
	}

	t.Cleanup(func() { openTerminal = noTerminal })

	if err := ListenContext(ctx, collect(new([]keys.Key), keys.Enter)); !errors.Is(err, context.Canceled) {
		t.Errorf("ListenContext() = %v; want %v", err, context.Canceled)
	}

	if err := ListenReaderContext(ctx, strings.NewReader("a"), collect(new([]keys.Key), keys.Enter)); !errors.Is(err, context.Canceled) {
		t.Errorf("ListenReaderContext() = %v; want %v", err, context.Canceled)
	}
}

func TestListenReturnsTerminalReadError(t *testing.T) {
	// A terminal that is gone fails every read at once. The listener must end
	// with the error of the first one instead of reading again and again.
	for _, readErr := range []error{io.ErrUnexpectedEOF, io.EOF, os.ErrClosed} {
		t.Run(readErr.Error(), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ft := newFakeTerminal()
				ft.readErr = readErr
				useTerminal(t, ft)

				calls := 0

				err := Listen(func(keys.Key) (bool, error) {
					calls++

					return false, nil
				})
				if !errors.Is(err, readErr) {
					t.Errorf("Listen() = %v; want %v", err, readErr)
				}

				if calls != 0 {
					t.Errorf("Listen() called the callback %d times for a failed read; want 0", calls)
				}

				if got := ft.readCount(); got != 1 {
					t.Errorf("Listen() read %d times; want 1", got)
				}

				if got := ft.closeCount(); got != 1 {
					t.Errorf("terminal restored %d times; want 1", got)
				}

				// The next listener fails the same way and does not spin either.
				if err := Listen(collect(new([]keys.Key), keys.Enter)); !errors.Is(err, readErr) {
					t.Errorf("second Listen() = %v; want %v", err, readErr)
				}

				if got := ft.readCount(); got != 2 {
					t.Errorf("two listeners read %d times; want 2", got)
				}
			})
		})
	}
}

func TestListenStopsWhileReadBlocks(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		// The read that the listener interrupts when it stops is no error.
		ft := newFakeTerminal()
		useTerminal(t, ft)
		simulate(t, keys.Enter)

		if err := Listen(collect(new([]keys.Key), keys.Enter)); err != nil {
			t.Errorf("Listen() = %v; want nil", err)
		}

		if got := ft.readCount(); got != 1 {
			t.Errorf("Listen() read %d times; want 1", got)
		}
	})
}

func TestListenWhileListening(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		useTerminal(t, newFakeTerminal("\r"))

		var nestedErr error

		err := Listen(func(keys.Key) (bool, error) {
			nestedErr = Listen(collect(new([]keys.Key), keys.Enter))

			return true, nil
		})
		if err != nil {
			t.Fatalf("Listen() = %v; want nil", err)
		}

		if !errors.Is(nestedErr, ErrAlreadyListening) {
			t.Errorf("nested Listen() = %v; want %v", nestedErr, ErrAlreadyListening)
		}
	})
}

func TestListenReader(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  []keys.Key
	}{
		{"runes", "ab\r", []keys.Key{rk("a"), rk("b"), {Code: keys.Enter}}},
		{"newline is enter", "a\n", []keys.Key{rk("a"), {Code: keys.Enter}}},
		{"crlf is one enter", "a\r\n\r\n", []keys.Key{rk("a"), {Code: keys.Enter}, {Code: keys.Enter}}},
		{"space", " \r", []keys.Key{space, {Code: keys.Enter}}},
		{"unicode", "äß😀\r", []keys.Key{rk("ä"), rk("ß"), rk("😀"), {Code: keys.Enter}}},
		{"arrows", "\x1b[A\x1b[B\x1b[1;6D\r", []keys.Key{{Code: keys.Up}, {Code: keys.Down}, {Code: keys.CtrlShiftLeft}, {Code: keys.Enter}}},
		{"alt", "\x1bx\x1b\x1b[C\r", []keys.Key{alt(rk("x")), alt(keys.Key{Code: keys.Right}), {Code: keys.Enter}}},
		{"backspace and tab", "\x7f\x08\t\r", []keys.Key{{Code: keys.Backspace}, {Code: keys.Backspace}, {Code: keys.Tab}, {Code: keys.Enter}}},
		{"function keys", "\x1bOP\x1b[24~\r", []keys.Key{{Code: keys.F1}, {Code: keys.F12}, {Code: keys.Enter}}},
		{"escape", "\x1b", []keys.Key{{Code: keys.Escape}}},
		{"ctrl+c", "\x03", []keys.Key{{Code: keys.CtrlC}}},
		{"invalid utf-8 is skipped", "a\xffb\r", []keys.Key{rk("a"), rk("b"), {Code: keys.Enter}}},
		{"terminal answers are dropped", "a\x1b[3;1R\x1b]11;rgb:0/0/0\x07b", []keys.Key{rk("a"), rk("b")}},
		{"paste", "\x1b[200~y\r\x1b[201~", []keys.Key{paste("y\r")}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			readers := map[string]func() io.Reader{
				"whole":    func() io.Reader { return strings.NewReader(tt.input) },
				"one byte": func() io.Reader { return iotest.OneByteReader(strings.NewReader(tt.input)) },
				"data and EOF together": func() io.Reader {
					return iotest.DataErrReader(strings.NewReader(tt.input))
				},
			}

			for readerName, newReader := range readers {
				var got []keys.Key

				err := ListenReader(newReader(), func(key keys.Key) (bool, error) {
					got = append(got, key)

					return false, nil
				})
				if !errors.Is(err, io.EOF) {
					t.Errorf("ListenReader(%q, %s) = %v; want io.EOF", tt.input, readerName, err)
				}

				if !reflect.DeepEqual(got, tt.want) {
					t.Errorf("ListenReader(%q, %s) keys = %v; want %v", tt.input, readerName, got, tt.want)
				}
			}
		})
	}
}

func TestListenReaderStops(t *testing.T) {
	var got []keys.Key

	err := ListenReader(strings.NewReader("y\rignored"), collect(&got, keys.Enter))
	if err != nil {
		t.Fatalf("ListenReader() = %v; want nil", err)
	}

	if want := []keys.Key{rk("y"), {Code: keys.Enter}}; !reflect.DeepEqual(got, want) {
		t.Errorf("ListenReader() keys = %v; want %v", got, want)
	}
}

func TestListenReaderReadsOnlyWhenAsked(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r, w := io.Pipe()
		defer r.Close()

		go func() {
			_, _ = w.Write([]byte("a"))
			_, _ = w.Write([]byte("b"))
		}()

		for _, want := range []string{"a", "b"} {
			var got []keys.Key

			if err := ListenReader(r, collect(&got, keys.RuneKey)); err != nil {
				t.Fatalf("ListenReader() = %v; want nil", err)
			}

			if !reflect.DeepEqual(got, []keys.Key{rk(want)}) {
				t.Errorf("ListenReader() keys = %v; want %v", got, []keys.Key{rk(want)})
			}
		}
	})
}

func TestListenReaderContext(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r, w := io.Pipe()

		ctx, cancel := context.WithCancel(t.Context())
		errCh := make(chan error, 1)
		keysCh := make(chan keys.Key, 10)

		go func() {
			errCh <- ListenReaderContext(ctx, r, func(key keys.Key) (bool, error) {
				keysCh <- key

				return false, nil
			})
		}()

		_, _ = w.Write([]byte("a"))

		if got, want := <-keysCh, rk("a"); !reflect.DeepEqual(got, want) {
			t.Errorf("ListenReaderContext() key = %v; want %v", got, want)
		}

		cancel()

		if err := <-errCh; !errors.Is(err, context.Canceled) {
			t.Errorf("ListenReaderContext() = %v; want %v", err, context.Canceled)
		}

		// Closing the pipe ends the read that was pending when ctx was canceled.
		_ = w.Close()
	})
}

func TestListenReaderErrors(t *testing.T) {
	wantErr := errors.New("callback failed")

	err := ListenReader(strings.NewReader("a"), func(keys.Key) (bool, error) { return false, wantErr })
	if !errors.Is(err, wantErr) {
		t.Errorf("ListenReader() = %v; want %v", err, wantErr)
	}

	// A failed read and the end of the input end the listener at once, and the
	// callback is not called for them.
	readErr := errors.New("read failed")

	for name, tt := range map[string]struct {
		input io.Reader
		want  error
	}{
		"read error": {iotest.ErrReader(readErr), readErr},
		"empty":      {strings.NewReader(""), io.EOF},
	} {
		reads := &countingReader{r: tt.input}
		calls := 0

		err = ListenReader(reads, func(keys.Key) (bool, error) {
			calls++

			return false, nil
		})
		if !errors.Is(err, tt.want) || calls != 0 || reads.n != 1 {
			t.Errorf("ListenReader(%s) = %v after %d reads and %d callback calls; want %v, 1 and 0", name, err, reads.n, calls, tt.want)
		}
	}
}

// countingReader counts the Read calls of r.
type countingReader struct {
	r io.Reader
	n int
}

func (c *countingReader) Read(p []byte) (int, error) {
	c.n++

	return c.r.Read(p)
}
