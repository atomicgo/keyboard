package keyboard

import (
	"errors"
	"io"
	"reflect"
	"testing"
	"testing/synctest"
	"time"

	"atomicgo.dev/keyboard/keys"
)

// step is input that a terminal delivers after a pause.
type step struct {
	after time.Duration
	input string
}

// typeSteps listens on a fake terminal, types the steps and Ctrl+D, and
// returns every key before the Ctrl+D.
func typeSteps(t *testing.T, steps []step) []keys.Key {
	t.Helper()

	ft := newFakeTerminal()
	useTerminal(t, ft)

	var got []keys.Key

	done := make(chan error, 1)

	go func() {
		done <- Listen(collect(&got, keys.CtrlD))
	}()

	for _, s := range steps {
		time.Sleep(s.after)

		ft.input <- s.input

		synctest.Wait()
	}

	// Longer than every timeout, so nothing is still held back.
	time.Sleep(time.Minute)

	ft.input <- "\x04"

	if err := <-done; err != nil {
		t.Fatalf("Listen() = %v; want nil", err)
	}

	return got[:len(got)-1]
}

func TestListenTimeouts(t *testing.T) {
	const (
		short = 60 * time.Millisecond
		long  = 2 * time.Second
	)

	tests := []struct {
		name  string
		steps []step
		want  []keys.Key
	}{
		{"lone escape", []step{{0, "\x1b"}, {short, "[A"}}, []keys.Key{{Code: keys.Escape}, rk("[A")}},
		{"escape twice", []step{{0, "\x1b\x1b"}, {short, "x"}}, []keys.Key{alt(keys.Key{Code: keys.Escape}), rk("x")}},
		{"alt+[", []step{{0, "\x1b["}, {short, "x"}}, []keys.Key{alt(rk("[")), rk("x")}},
		{"alt+O", []step{{0, "\x1bO"}, {short, "x"}}, []keys.Key{alt(rk("O")), rk("x")}},
		{"alt+]", []step{{0, "\x1b]"}, {short, "x"}}, []keys.Key{alt(rk("]")), rk("x")}},
		{"sequence completed after a pause", []step{{0, "\x1b[1;"}, {short, "5C"}}, []keys.Key{{Code: keys.CtrlRight}}},
		{"sequence that never completes", []step{{0, "\x1b[1;"}, {long, "5C"}}, []keys.Key{rk("5C")}},
		{"terminal answer completed after a pause", []step{{0, "\x1b]11;rgb:00"}, {short, "00/0000/0000\x07x"}}, []keys.Key{rk("x")}},
		{"terminal answer that never completes", []step{{0, "\x1b]11;rgb:00"}, {long, "x"}}, []keys.Key{rk("x")}},
		{"rune completed after a pause", []step{{0, "\xc3"}, {long, "\xa4"}}, []keys.Key{rk("ä")}},
		{"alt+rune completed after a pause", []step{{0, "\x1b\xc3"}, {long, "\xa4"}}, []keys.Key{alt(rk("ä"))}},
		{
			"paste end marker completed after a pause",
			[]step{{0, "\x1b[200~abc\x1b[20"}, {long, "1~"}, {0, "typed"}},
			[]keys.Key{pasted(rk("abc")), rk("typed")},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				if got := typeSteps(t, tt.steps); !reflect.DeepEqual(got, tt.want) {
					t.Errorf("Listen() keys = %v; want %v", got, tt.want)
				}
			})
		})
	}
}

func TestListenEscapeTimeoutBounds(t *testing.T) {
	// The bounds are spelled out, so a change of the timeout shows up here: an
	// Escape key press must not feel delayed.
	for name, input := range map[string]string{"escape": "\x1b", "alt+[": "\x1b["} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ft := newFakeTerminal(input)
				useTerminal(t, ft)

				start := time.Now()

				var elapsed time.Duration

				err := Listen(func(keys.Key) (bool, error) {
					elapsed = time.Since(start)

					return true, nil
				})
				if err != nil {
					t.Fatalf("Listen() = %v; want nil", err)
				}

				if elapsed < 20*time.Millisecond || elapsed > 50*time.Millisecond {
					t.Errorf("Listen() delivered %q after %v; want between 20ms and 50ms", input, elapsed)
				}
			})
		})
	}
}

func TestListenKeepsEscapeForNextListener(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		// The first listener stops before the timeout of the Escape has passed.
		ft := newFakeTerminal("y\x1b")
		useTerminal(t, ft)

		var first, second []keys.Key

		if err := Listen(collect(&first, keys.RuneKey)); err != nil {
			t.Fatalf("Listen() = %v; want nil", err)
		}

		if err := Listen(collect(&second, keys.Escape)); err != nil {
			t.Fatalf("Listen() = %v; want nil", err)
		}

		if want := []keys.Key{{Code: keys.Escape}}; !reflect.DeepEqual(first, []keys.Key{rk("y")}) || !reflect.DeepEqual(second, want) {
			t.Errorf("Listen() keys = %v, then %v; want [y], then %v", first, second, want)
		}
	})
}

func TestReaderIgnoresTiming(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		pr, pw := io.Pipe()

		go func() {
			for _, part := range []string{"\x1b", "[A", "\x1b[1;", "5C", "\xe2\x82", "\xac", "\x1b"} {
				_, _ = pw.Write([]byte(part))

				time.Sleep(time.Hour)
			}

			_ = pw.Close()
		}()

		var got []keys.Key

		err := NewReader(pr).Listen(t.Context(), collect(&got, keys.Enter))
		if !errors.Is(err, io.EOF) {
			t.Fatalf("Listen() = %v; want io.EOF", err)
		}

		// Only the end of the input turns the last escape into the Escape key.
		want := []keys.Key{{Code: keys.Up}, {Code: keys.CtrlRight}, rk("€"), {Code: keys.Escape}}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("Listen() keys = %v; want %v", got, want)
		}
	})
}
