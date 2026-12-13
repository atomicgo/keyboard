package keyboard

import (
	"context"
	"errors"
	"fmt"
	"io"
	"sync/atomic"
	"time"

	"atomicgo.dev/keyboard/keys"
)

// Reader reads key presses from an io.Reader for any number of listeners, one
// after another. It keeps everything a listener leaves behind for the next one:
// key presses that were read after the key that stopped the listener, the first
// bytes of an escape sequence or of a rune whose rest has not arrived yet, a
// paste that has not ended, and whether a "\r" still waits for its "\n".
//
// Use a Reader to answer several prompts from one input, such as a script in a
// test or a pipe. ListenReader is enough for a single listener.
//
// A Reader reads from its input only while a listener waits for a key press,
// and it holds no goroutine between two reads. Each read runs on a goroutine of
// its own. If a listener returns while its read still blocks, because its
// context is done, the read stays in flight, and its result goes to the next
// listener. A Reader cannot interrupt a read: the goroutine returns when the
// read does, which is when input arrives or when the owner of the input closes
// it. A Reader needs no cleanup of its own.
//
// Only one listener can run at a time. Nothing else should read from the input
// of a Reader that is still in use, because the Reader may hold input that it
// has read ahead.
type Reader struct {
	src io.Reader
	// terminal is set for the Reader behind Listen and ListenContext, which
	// reads the terminal and also delivers simulated key presses.
	terminal bool
	busy     atomic.Bool
	parser   parser
	// pending is input that was read but is not decoded yet.
	pending []byte
	// queue holds the decoded key presses that no listener has received yet.
	queue []keys.Key
	// read receives the result of the read in flight. It is nil if there is none.
	read chan chunk
	// err is the error of the last read. A listener returns it after the
	// queued key presses.
	err error
}

// chunk is the result of a single read.
type chunk struct {
	data []byte
	err  error
}

// NewReader returns a Reader that reads key presses from r.
//
// Input is decoded like terminal input, with three differences. Every rune is
// delivered as a separate key. "\r", "\n" and "\r\n" are each delivered as one
// keys.Enter. And the decoding does not depend on time, so the same bytes give
// the same key presses however slowly they arrive: an escape sequence or a rune
// that is cut off waits for its rest until the input ends. That makes a lone
// "\x1b" the Escape key only at the end of the input, and Alt plus the next key
// before more input. Write "\x1b[27u" for an Escape key press that more input
// follows.
func NewReader(r io.Reader) *Reader {
	return &Reader{src: r, parser: parser{lineInput: true}}
}

// Listen calls onKeyPress for every key press read from the input until
// onKeyPress stops it or returns an error, ctx is done, or the input is
// exhausted. It does not touch the terminal and ignores simulated key presses.
//
// Listen returns nil when the callback stops it, the callback's error if it
// returns one, ctx.Err() when ctx is done, io.EOF if the input is exhausted
// first, and an error if reading the input fails. Input that Listen has read
// but not delivered stays in the Reader for the next call. Listen returns
// ErrAlreadyListening if it is called while another call is still running, for
// example from inside the callback.
func (r *Reader) Listen(ctx context.Context, onKeyPress func(key keys.Key) (stop bool, err error)) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	if !r.busy.CompareAndSwap(false, true) {
		return ErrAlreadyListening
	}
	defer r.busy.Store(false)

	return r.listen(ctx, onKeyPress)
}

// listen delivers key presses to onKeyPress. The caller holds r.busy.
func (r *Reader) listen(ctx context.Context, onKeyPress func(key keys.Key) (stop bool, err error)) error {
	var (
		simulated <-chan keys.Key
		timeout   <-chan time.Time
	)

	if r.terminal {
		simulated = mockChannel
	}

	timer := time.NewTimer(escapeTimeout)
	timer.Stop()

	defer timer.Stop()

	// Input that an earlier listener left behind may wait for its timeout.
	arm := true

	for {
		for len(r.queue) > 0 {
			if err := ctx.Err(); err != nil {
				return err
			}

			key := r.queue[0]
			r.queue = r.queue[1:]

			stop, err := onKeyPress(key)
			if err != nil {
				return err
			}

			if stop {
				return nil
			}
		}

		r.queue = nil

		if err := r.err; err != nil {
			r.err = nil

			return err
		}

		r.startRead()

		// The timeout starts after the callback has seen the keys before the
		// cut off sequence, so a slow callback does not use it up.
		if arm {
			arm = false
			timeout = nil

			timer.Stop()

			if delay := r.flushDelay(); delay > 0 {
				timer.Reset(delay)

				timeout = timer.C
			}
		}

		select {
		case <-ctx.Done():
			return ctx.Err()

		case key := <-simulated:
			r.queue = append(r.queue, key)

		case c := <-r.read:
			r.receive(c)

			arm = true

		case <-timeout:
			timeout = nil

			// Input that arrived together with the timeout completes the sequence.
			select {
			case c := <-r.read:
				r.receive(c)

				arm = true

			default:
				r.decode(flushTimeout)
			}
		}
	}
}

// flushDelay returns how long the pending input waits for its rest before it is
// flushed, or zero if it is not flushed before the input ends. Only terminal
// input is flushed by time, because a pause there means that a key press is
// complete. Other input is decoded the same way however slowly it arrives.
func (r *Reader) flushDelay() time.Duration {
	if !r.terminal {
		return 0
	}

	switch r.parser.wait {
	case waitEscape:
		return escapeTimeout
	case waitSequence:
		return sequenceTimeout
	default:
		return 0
	}
}

// startRead reads from the input on a new goroutine, unless a read is in
// flight already or there is no input.
func (r *Reader) startRead() {
	if r.read != nil || r.src == nil {
		return
	}

	// The buffer of one holds the result until a listener takes it, so the
	// goroutine returns with the read.
	result := make(chan chunk, 1)
	r.read = result

	go func(src io.Reader) {
		buf := make([]byte, readBufferSize)
		n, err := src.Read(buf)

		result <- chunk{data: buf[:n], err: err}
	}(r.src)
}

// receive takes the result of the read in flight.
func (r *Reader) receive(c chunk) {
	r.read = nil
	r.pending = append(r.pending, c.data...)

	if c.err != nil {
		r.decode(flushEOF)
	} else {
		r.decode(flushNone)
	}

	switch {
	case c.err == nil:
	case r.terminal:
		r.err = fmt.Errorf("keyboard: failed to read from terminal: %w", c.err)
	case errors.Is(c.err, io.EOF):
		r.err = io.EOF
	default:
		r.err = fmt.Errorf("keyboard: failed to read input: %w", c.err)
	}
}

// decode moves the key presses in the pending input to the queue. Input that
// is cut off in the middle of a token stays pending unless mode flushes it.
func (r *Reader) decode(mode flush) {
	pressed, n := r.parser.parse(r.pending, mode)
	r.pending = append(r.pending[:0], r.pending[n:]...)
	r.queue = append(r.queue, pressed...)
}

// finishRead waits for the read in flight after its source was canceled, and
// keeps the input that the read still returned. A read that does not return
// in time is given up, together with its result.
func (r *Reader) finishRead() {
	if r.read == nil {
		return
	}

	select {
	case c := <-r.read:
		r.pending = append(r.pending, c.data...)
		r.decode(flushNone)
	case <-time.After(readerShutdownTimeout):
	}

	r.read = nil
}
