<p align="center">
  <img src="https://raw.githubusercontent.com/atomicgo/atomicgo/main/assets/header.png" alt="AtomicGo">
</p>

</br>
</br>

<h1 align="center">AtomicGo | keyboard</h1>

<p align="center">

<a href="https://github.com/atomicgo/keyboard/releases">
<img src="https://img.shields.io/github/v/release/atomicgo/keyboard?style=flat-square" alt="Latest Release">
</a>

<a href="https://codecov.io/gh/atomicgo/keyboard" target="_blank">
<img src="https://img.shields.io/github/actions/workflow/status/atomicgo/keyboard/go.yml?style=flat-square" alt="Tests">
</a>

<a href="https://codecov.io/gh/atomicgo/keyboard" target="_blank">
<img src="https://img.shields.io/codecov/c/gh/atomicgo/keyboard?color=magenta&logo=codecov&style=flat-square" alt="Coverage">
</a>

<a href="https://codecov.io/gh/atomicgo/keyboard">
<!-- unittestcount:start --><img src="https://img.shields.io/badge/Unit_Tests-1-magenta?style=flat-square" alt="Unit test count"><!-- unittestcount:end -->
</a>

<a href="https://github.com/atomicgo/keyboard/issues">
<img src="https://img.shields.io/github/issues/atomicgo/keyboard.svg?style=flat-square" alt="Issues">
</a>

<a href="https://opensource.org/licenses/MIT" target="_blank">
<img src="https://img.shields.io/badge/License-MIT-yellow.svg?style=flat-square" alt="License: MIT">
</a>

</p>

---

<p align="center">
<strong><a href="#install">Get The Module</a></strong>
|
<strong><a href="https://pkg.go.dev/atomicgo.dev/keyboard#section-documentation" target="_blank">Documentation</a></strong>
|
<strong><a href="https://github.com/atomicgo/atomicgo/blob/main/CONTRIBUTING.md" target="_blank">Contributing</a></strong>
|
<strong><a href="https://github.com/atomicgo/atomicgo/blob/main/CODE_OF_CONDUCT.md" target="_blank">Code of Conduct</a></strong>
</p>

---

<p align="center">
<table>
<tbody>
</tbody>
</table>
</p>
<h3  align="center"><pre>go get atomicgo.dev/keyboard</pre></h3>
<p align="center">
<table>
<tbody>
</tbody>
</table>
</p>

## Description

Package keyboard can be used to read key presses from the keyboard, while in a
terminal application. It's crossplatform and keypresses can be combined to check
for ctrl+c, alt+4, ctrl-shift, alt+ctrl+right, etc. It can also be used to
simulate (mock) keypresses for CI testing, or to read keypresses from any
`io.Reader`.

The terminal is switched to raw mode while `Listen` runs and is always restored
afterwards, even if the callback returns an error or panics. Ctrl+C is delivered
to the callback as `keys.CtrlC`. `ListenContext` stops listening when its
context is done.

Works nicely with https://atomicgo.dev/cursor

## Simple Usage

```go
keyboard.Listen(func(key keys.Key) (stop bool, err error) {
  if key.Code == keys.CtrlC {
    return true, nil // Stop listener by returning true on Ctrl+C
  }

  fmt.Println("\r" + key.String()) // Print every key press
  return false, nil // Return false to continue listening
})
```

## Advanced Usage

```go
// Stop keyboard listener on Escape key press, on CTRL+C or on "q".
// Print every rune key press.
// Print every other key press.
keyboard.Listen(func(key keys.Key) (stop bool, err error) {
  switch key.Code {
  case keys.CtrlC, keys.Escape:
    return true, nil // Return true to stop listener
  case keys.RuneKey: // Check if key is a rune key (a, b, c, 1, 2, 3, ...)
    if key.String() == "q" { // Check if key is "q"
      fmt.Println("\rQuitting application")
      return true, nil
    }
    fmt.Printf("\rYou pressed the rune key: %s\n", key)
  default:
    fmt.Printf("\rYou pressed: %s\n", key)
  }

  return false, nil // Return false to continue listening
})
```

## Simulate Key Presses (for mocking in tests)

```go
go func() {
  keyboard.SimulateKeyPress("Hello")             // Simulate key press for every letter in string
  keyboard.SimulateKeyPress(keys.Enter)          // Simulate key press for Enter
  keyboard.SimulateKeyPress(keys.CtrlShiftRight) // Simulate key press for Ctrl+Shift+Right
  keyboard.SimulateKeyPress('x')                 // Simulate key press for a single rune
  keyboard.SimulateKeyPress('x', keys.Down, 'a') // Simulate key presses for multiple inputs

  keyboard.SimulateKeyPress(keys.Escape) // Simulate key press for Escape, which stops the listener
}()

keyboard.Listen(func(key keys.Key) (stop bool, err error) {
  if key.Code == keys.Escape || key.Code == keys.CtrlC {
    return true, nil // Stop listener on Escape
  }

  fmt.Println("\r" + key.String()) // Print every key press
  return false, nil                // Return false to continue listening
})
```

Only `Listen` and `ListenContext` receive simulated key presses. In a test
binary they wait for them when stdin is not a terminal. Any other program gets
`ErrNoTerminal` there. `SimulateKeyPress` blocks until a listener has received
every key press. `SimulateKeyPressContext` gives up when its context is done.

## Stop Listening After a Timeout

```go
ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
defer cancel()

err := keyboard.ListenContext(ctx, func(key keys.Key) (stop bool, err error) {
  if key.Paste {
    return false, nil // Ignore pasted text
  }

  return key.String() == "y", nil
})
if errors.Is(err, context.DeadlineExceeded) {
  fmt.Println("\rNo answer")
}
```

## Read Key Presses From an io.Reader

```go
// Every rune and escape sequence is delivered as its own key. "\r", "\n" and "\r\n" are each one keys.Enter.
err := keyboard.ListenReader(strings.NewReader("y\r"), func(key keys.Key) (stop bool, err error) {
  fmt.Println(key) // Prints "y", then "enter"
  return key.Code == keys.Enter, nil
})
```

`ListenReader` is for a single listener: it discards the input that it has read
but not delivered. A `Reader` keeps that input, so several listeners can read
the same input one after another:

```go
input := keyboard.NewReader(os.Stdin) // for example "y\rn\r" from a pipe

for _, question := range []string{"Continue?", "Overwrite?"} {
  fmt.Print(question, " ")

  err := input.Listen(ctx, func(key keys.Key) (stop bool, err error) {
    fmt.Print(key)
    return key.Code == keys.Enter, nil
  })
  if err != nil {
    return err // io.EOF when the input ends before the answer
  }
}
```

## Several Listeners, One After Another

`Listen` and `ListenContext` can be called any number of times. Input that a
call has read but not delivered goes to the next call: key presses that were
typed ahead for the next prompt, and the first bytes of a key that has not
arrived completely. Only one of them can run at a time, a second call returns
`ErrAlreadyListening`.

## Escape Sequences And Timing

Escape sequences are decoded even when they arrive split across several reads.
An escape is also the first byte of the sequences that other keys send, so the
Escape key is delivered 50 milliseconds after it arrives, unless more input
follows it in that time. The same holds for Alt+[ and Alt+O. A sequence that is
cut off after more than that is never typed out as text. It is dropped if its
rest does not arrive within a second.

A `Reader` does not use time at all, so the same bytes always give the same key
presses. There a lone `"\x1b"` is the Escape key only at the end of the input.
Write `"\x1b[27u"` for an Escape key press that more input follows.

## Pasted Text

Text pasted while bracketed paste mode is on arrives as one key with
`keys.Key.Paste` set, the code `keys.RuneKey` and the whole text in `Runes`.
Line breaks and other control characters in the text are part of `Runes` and are
never delivered as `keys.Enter` or another control key. A program turns
bracketed paste mode on by writing `"\x1b[?2004h"` and off by writing
`"\x1b[?2004l"`. Without it, pasted text arrives like typed text.

## Terminal Answers

Answers that the terminal writes to the input, such as cursor position reports,
device attributes and OSC color replies, are dropped. A listener cannot receive
them. A program that asks the terminal a question has to read the answer itself,
before it listens.

One answer looks like a key press: the cursor position report `"\x1b[1;2R"` for
row 1, column 2 is also what xterm sends for Shift+F3, and it is delivered as
`keys.F15`. `"\x1b[1;3R"` is delivered as Alt+F3. Ask for the cursor position
with `"\x1b[?6n"` instead of `"\x1b[6n"`. Its answer starts with `"\x1b[?"` and
matches no key.

## Signals And Exiting

The terminal mode is restored when the listener returns. It is not restored
when the program ends while the listener still runs. The shell is then left
without echo and line editing.

Do not call `os.Exit` in the callback: stop the listener, and exit after
`Listen` has returned. Ctrl+C arrives as a key press and ends nothing. Other
signals do: SIGTERM and SIGHUP end the program at once. Catch them and cancel
the context of `ListenContext`:

```go
ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGHUP)
defer stop()

err := keyboard.ListenContext(ctx, onKeyPress)
```

## Usage

```go
var ErrAlreadyListening = errors.New("keyboard: a listener is already running")
```
ErrAlreadyListening is returned by Listen, ListenContext and Reader.Listen when
another call on the same input is still running.

```go
var ErrNoTerminal = errors.New("keyboard: stdin is not a terminal")
```
ErrNoTerminal is returned by Listen and ListenContext when stdin is not an
interactive terminal, for example because it is a pipe or a file.

#### func  Listen

```go
func Listen(onKeyPress func(key keys.Key) (stop bool, err error)) error
```
Listen calls a callback function when a key is pressed. It is ListenContext
with a context that is never done.

#### func  ListenContext

```go
func ListenContext(ctx context.Context, onKeyPress func(key keys.Key) (stop bool, err error)) error
```
ListenContext calls onKeyPress for every key pressed in the terminal until
onKeyPress stops it or returns an error, or ctx is done. The terminal is in raw
mode while it runs and is restored before it returns. Only input is raw: output
is processed as before, so `"\n"` still starts a new line.

#### func  ListenReader

```go
func ListenReader(r io.Reader, onKeyPress func(key keys.Key) (stop bool, err error)) error
```
ListenReader calls a callback function for every key press read from r. It is
ListenReaderContext with a context that is never done.

#### func  ListenReaderContext

```go
func ListenReaderContext(ctx context.Context, r io.Reader, onKeyPress func(key keys.Key) (stop bool, err error)) error
```
ListenReaderContext calls onKeyPress for every key press read from r until
onKeyPress stops it or returns an error, ctx is done, or r is exhausted. It does
not touch the terminal and ignores simulated key presses. Input that it has read
but not delivered when it returns is discarded.

#### func  SimulateKeyPress

```go
func SimulateKeyPress(input ...any) error
```
SimulateKeyPress simulates key presses for a running Listen call. It accepts
runes, strings (one key press per rune), `keys.KeyCode` and `keys.Key` values.

#### func  SimulateKeyPressContext

```go
func SimulateKeyPressContext(ctx context.Context, input ...any) error
```
SimulateKeyPressContext simulates key presses like SimulateKeyPress, and stops
when ctx is done. It returns ctx.Err() if no listener has received every key
press by then.

#### type Reader

```go
type Reader struct {
	// contains filtered or unexported fields
}
```
Reader reads key presses from an `io.Reader` for any number of listeners, one
after another. It keeps the input that a listener leaves behind for the next
one. It reads only while a listener waits for a key press. A read that still
blocks when its listener returns stays in flight on its goroutine, and its
result goes to the next listener.

#### func  NewReader

```go
func NewReader(r io.Reader) *Reader
```
NewReader returns a Reader that reads key presses from r.

#### func (*Reader) Listen

```go
func (r *Reader) Listen(ctx context.Context, onKeyPress func(key keys.Key) (stop bool, err error)) error
```
Listen calls onKeyPress for every key press read from the input until
onKeyPress stops it or returns an error, ctx is done, or the input is exhausted.
It returns `io.EOF` if the input is exhausted first.

---

> [AtomicGo.dev](https://atomicgo.dev) &nbsp;&middot;&nbsp;
> with ❤️ by [@MarvinJWendt](https://github.com/MarvinJWendt) |
> [MarvinJWendt.com](https://marvinjwendt.com)
