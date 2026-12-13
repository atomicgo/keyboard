package keyboard

import (
	"context"
	"errors"
	"io"
	"reflect"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"atomicgo.dev/keyboard/keys"
)

// chunkReader returns one chunk per Read, then io.EOF.
type chunkReader struct {
	chunks []string
}

func (c *chunkReader) Read(p []byte) (int, error) {
	if len(c.chunks) == 0 {
		return 0, io.EOF
	}

	n := copy(p, c.chunks[0])
	c.chunks = c.chunks[1:]

	return n, nil
}

// listenTwice runs two listeners that stop at Enter, one after the other, and
// returns the keys of each.
func listenTwice(t *testing.T, listen func(func(keys.Key) (bool, error)) error) (first, second []keys.Key) {
	t.Helper()

	if err := listen(collect(&first, keys.Enter)); err != nil {
		t.Fatalf("first listener = %v; want nil", err)
	}

	if err := listen(collect(&second, keys.Enter)); err != nil {
		t.Fatalf("second listener = %v; want nil", err)
	}

	return first, second
}

func TestReaderKeepsInputBetweenListeners(t *testing.T) {
	enter := keys.Key{Code: keys.Enter}

	tests := []struct {
		name   string
		chunks []string
		first  []keys.Key
		second []keys.Key
	}{
		{"keys after the stopping key", []string{"y\rn\r"}, []keys.Key{rk("y"), enter}, []keys.Key{rk("n"), enter}},
		{"cut off sequence", []string{"y\r\x1b[", "A\r"}, []keys.Key{rk("y"), enter}, []keys.Key{{Code: keys.Up}, enter}},
		{"cut off rune", []string{"y\r\xc3", "\xa4\r"}, []keys.Key{rk("y"), enter}, []keys.Key{rk("ä"), enter}},
		{"line feed of a CRLF pair", []string{"y\r", "\nn\r\n"}, []keys.Key{rk("y"), enter}, []keys.Key{rk("n"), enter}},
		{"line feed in the same read", []string{"y\r\nn\r\n"}, []keys.Key{rk("y"), enter}, []keys.Key{rk("n"), enter}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := NewReader(&chunkReader{chunks: tt.chunks})

			first, second := listenTwice(t, func(onKeyPress func(keys.Key) (bool, error)) error {
				return r.Listen(t.Context(), onKeyPress)
			})

			if !reflect.DeepEqual(first, tt.first) {
				t.Errorf("first listener keys = %v; want %v", first, tt.first)
			}

			if !reflect.DeepEqual(second, tt.second) {
				t.Errorf("second listener keys = %v; want %v", second, tt.second)
			}

			if err := r.Listen(t.Context(), collect(new([]keys.Key), keys.Enter)); !errors.Is(err, io.EOF) {
				t.Errorf("listener on exhausted input = %v; want io.EOF", err)
			}
		})
	}
}

func TestReaderKeepsInputAfterCallbackError(t *testing.T) {
	r := NewReader(strings.NewReader("ab"))
	wantErr := errors.New("callback failed")

	err := r.Listen(t.Context(), func(keys.Key) (bool, error) { return false, wantErr })
	if !errors.Is(err, wantErr) {
		t.Fatalf("Listen() = %v; want %v", err, wantErr)
	}

	var got []keys.Key

	if err := r.Listen(t.Context(), collect(&got, keys.Enter)); !errors.Is(err, io.EOF) {
		t.Fatalf("Listen() = %v; want io.EOF", err)
	}

	if want := []keys.Key{rk("b")}; !reflect.DeepEqual(got, want) {
		t.Errorf("Listen() keys = %v; want %v", got, want)
	}
}

func TestReaderReturnsReadErrorAfterItsKeys(t *testing.T) {
	// The read that ends the input also carries the last keys. A listener that
	// stops on one of them returns nil, and the next listener gets the error.
	r := NewReader(strings.NewReader("ab"))

	for _, want := range []string{"a", "b"} {
		var got []keys.Key

		if err := r.Listen(t.Context(), collect(&got, keys.RuneKey)); err != nil {
			t.Fatalf("Listen() = %v; want nil", err)
		}

		if !reflect.DeepEqual(got, []keys.Key{rk(want)}) {
			t.Errorf("Listen() keys = %v; want %v", got, []keys.Key{rk(want)})
		}
	}

	if err := r.Listen(t.Context(), collect(new([]keys.Key), keys.RuneKey)); !errors.Is(err, io.EOF) {
		t.Errorf("Listen() = %v; want io.EOF", err)
	}
}

func TestReaderKeepsCanceledRead(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		pr, pw := io.Pipe()
		defer pw.Close()

		r := NewReader(pr)

		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()

		// The read of this listener still blocks when the context is done.
		err := r.Listen(ctx, collect(new([]keys.Key), keys.Enter))
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("Listen() = %v; want %v", err, context.DeadlineExceeded)
		}

		go func() {
			_, _ = pw.Write([]byte("a"))
			_, _ = pw.Write([]byte("b"))
		}()

		for _, want := range []string{"a", "b"} {
			var got []keys.Key

			if err := r.Listen(t.Context(), collect(&got, keys.RuneKey)); err != nil {
				t.Fatalf("Listen() = %v; want nil", err)
			}

			if !reflect.DeepEqual(got, []keys.Key{rk(want)}) {
				t.Errorf("Listen() keys = %v; want %v", got, []keys.Key{rk(want)})
			}
		}
	})
}

func TestReaderListenWhileListening(t *testing.T) {
	r := NewReader(strings.NewReader("a"))

	var nestedErr error

	err := r.Listen(t.Context(), func(keys.Key) (bool, error) {
		nestedErr = r.Listen(t.Context(), collect(new([]keys.Key), keys.Enter))

		return true, nil
	})
	if err != nil {
		t.Fatalf("Listen() = %v; want nil", err)
	}

	if !errors.Is(nestedErr, ErrAlreadyListening) {
		t.Errorf("nested Listen() = %v; want %v", nestedErr, ErrAlreadyListening)
	}
}

func TestReaderStopsWhenContextIsDone(t *testing.T) {
	r := NewReader(strings.NewReader("abc"))
	ctx, cancel := context.WithCancel(t.Context())

	var got []keys.Key

	// The keys of one read are delivered one by one, and a done context stops
	// the listener between two of them.
	err := r.Listen(ctx, func(key keys.Key) (bool, error) {
		got = append(got, key)

		cancel()

		return false, nil
	})
	if !errors.Is(err, context.Canceled) {
		t.Errorf("Listen() = %v; want %v", err, context.Canceled)
	}

	if want := []keys.Key{rk("a")}; !reflect.DeepEqual(got, want) {
		t.Errorf("Listen() keys = %v; want %v", got, want)
	}

	got = nil

	if err := r.Listen(t.Context(), collect(&got, keys.Enter)); !errors.Is(err, io.EOF) {
		t.Fatalf("Listen() = %v; want io.EOF", err)
	}

	if want := []keys.Key{rk("b"), rk("c")}; !reflect.DeepEqual(got, want) {
		t.Errorf("Listen() keys = %v; want %v", got, want)
	}
}

func TestListenKeepsInputBetweenListeners(t *testing.T) {
	enter := keys.Key{Code: keys.Enter}

	tests := []struct {
		name   string
		chunks []string
		first  []keys.Key
		second []keys.Key
	}{
		{"keys after the stopping key", []string{"y\rn\r"}, []keys.Key{rk("y"), enter}, []keys.Key{rk("n"), enter}},
		{"cut off sequence", []string{"y\r\x1b[", "A\r"}, []keys.Key{rk("y"), enter}, []keys.Key{{Code: keys.Up}, enter}},
		{
			"paste that has not ended",
			[]string{"y\r\x1b[200~a", "b\x1b[201~c\r"},
			[]keys.Key{rk("y"), enter},
			[]keys.Key{paste("ab"), rk("c"), enter},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ft := newFakeTerminal(tt.chunks...)
				useTerminal(t, ft)

				first, second := listenTwice(t, Listen)

				if !reflect.DeepEqual(first, tt.first) {
					t.Errorf("first listener keys = %v; want %v", first, tt.first)
				}

				if !reflect.DeepEqual(second, tt.second) {
					t.Errorf("second listener keys = %v; want %v", second, tt.second)
				}

				if got := ft.closeCount(); got != 2 {
					t.Errorf("terminal restored %d times; want 2", got)
				}
			})
		})
	}
}

func TestListenKeepsInputReadWhileStopping(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		// A key can arrive at the moment a listener stops: the read that was
		// already in flight returns it instead of the cancellation.
		ft := newFakeTerminal()
		ft.onCancel = "n\r"
		useTerminal(t, ft)

		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()

		err := ListenContext(ctx, collect(new([]keys.Key), keys.Enter))
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("ListenContext() = %v; want %v", err, context.DeadlineExceeded)
		}

		ft.onCancel = ""

		var got []keys.Key

		if err := Listen(collect(&got, keys.Enter)); err != nil {
			t.Fatalf("Listen() = %v; want nil", err)
		}

		if want := []keys.Key{rk("n"), {Code: keys.Enter}}; !reflect.DeepEqual(got, want) {
			t.Errorf("Listen() keys = %v; want %v", got, want)
		}
	})
}

func TestReaderDeliversPasteThatNeverEnds(t *testing.T) {
	// The input ends inside a paste, and the read that reports the end
	// carries no more text.
	r := NewReader(&chunkReader{chunks: []string{"\x1b[200~ab"}})

	var got []keys.Key

	if err := r.Listen(t.Context(), collect(&got, keys.Enter)); !errors.Is(err, io.EOF) {
		t.Fatalf("Listen() = %v; want io.EOF", err)
	}

	if want := []keys.Key{paste("ab")}; !reflect.DeepEqual(got, want) {
		t.Errorf("Listen() keys = %v; want %v", got, want)
	}
}
