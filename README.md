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
to the callback as `keys.CtrlC`. `ListenContext` and `ListenReaderContext` stop
listening when their context is done.

Escape sequences are decoded even when they arrive split across several reads.
Terminal answers on the input, such as cursor position reports and OSC color
replies, are dropped. Text pasted while bracketed paste mode is on arrives with
`keys.Key.Paste` set.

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
// Stop keyboard listener on Escape key press or CTRL+C.
// Exit application on "q" key press.
// Print every rune key press.
// Print every other key press.
keyboard.Listen(func(key keys.Key) (stop bool, err error) {
  switch key.Code {
  case keys.CtrlC, keys.Escape:
    return true, nil // Return true to stop listener
  case keys.RuneKey: // Check if key is a rune key (a, b, c, 1, 2, 3, ...)
    if key.String() == "q" { // Check if key is "q"
      fmt.Println("\rQuitting application")
      os.Exit(0) // Exit application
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

  keyboard.SimulateKeyPress(keys.Escape) // Simulate key press for Escape, which quits the program
}()

keyboard.Listen(func(key keys.Key) (stop bool, err error) {
  if key.Code == keys.Escape || key.Code == keys.CtrlC {
    os.Exit(0) // Exit program on Escape
  }

  fmt.Println("\r" + key.String()) // Print every key press
  return false, nil                // Return false to continue listening
})
```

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

## Usage

```go
var ErrAlreadyListening = errors.New("keyboard: a listener is already running")
```
ErrAlreadyListening is returned by Listen when another Listen call is still
running.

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
mode while it runs and is restored before it returns. Raw mode also turns off
output processing on Unix: write `"\r\n"` instead of `"\n"` to start a new line
while it runs.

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
not touch the terminal and ignores simulated key presses.

#### func  SimulateKeyPress

```go
func SimulateKeyPress(input ...any) error
```
SimulateKeyPress simulates key presses for a running Listen call. It accepts
runes, strings (one key press per rune), `keys.KeyCode` and `keys.Key` values.

---

> [AtomicGo.dev](https://atomicgo.dev) &nbsp;&middot;&nbsp;
> with ❤️ by [@MarvinJWendt](https://github.com/MarvinJWendt) |
> [MarvinJWendt.com](https://marvinjwendt.com)
