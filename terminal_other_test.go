//go:build !(aix || darwin || dragonfly || freebsd || linux || netbsd || openbsd || solaris || windows)

package keyboard

import (
	"errors"
	"testing"

	"atomicgo.dev/keyboard/keys"
)

func TestListenWithoutTerminalSupport(t *testing.T) {
	// Platforms without raw terminal input, such as js/wasm, have no terminal
	// to listen on. Reading key presses from an io.Reader works everywhere.
	if _, err := openSystemTerminal(); !errors.Is(err, ErrNoTerminal) {
		t.Errorf("openSystemTerminal() = %v; want %v", err, ErrNoTerminal)
	}

	openTerminal = openSystemTerminal
	inTest = func() bool { return false }

	t.Cleanup(func() {
		openTerminal = noTerminal
		inTest = testing.Testing
	})

	if err := Listen(collect(new([]keys.Key), keys.Enter)); !errors.Is(err, ErrNoTerminal) {
		t.Errorf("Listen() = %v; want %v", err, ErrNoTerminal)
	}
}
