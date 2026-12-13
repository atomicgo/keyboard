package keyboard

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"atomicgo.dev/keyboard/keys"
)

func ExampleListen_simple() {
	Listen(func(key keys.Key) (stop bool, err error) {
		if key.Code == keys.CtrlC {
			return true, nil // Stop listener by returning true on Ctrl+C
		}

		fmt.Println("\r" + key.String()) // Print every key press

		return false, nil // Return false to continue listening
	})
}

func ExampleListen_advanced() {
	// Stop keyboard listener on Escape key press or CTRL+C.
	// Exit application on "q" key press.
	// Print every rune key press.
	// Print every other key press.
	Listen(func(key keys.Key) (stop bool, err error) {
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
}

func ExampleListenContext() {
	// Wait ten seconds at most for a typed "y" or "n".
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	var answer string

	err := ListenContext(ctx, func(key keys.Key) (stop bool, err error) {
		if key.Paste {
			return false, nil // Ignore pasted text
		}

		switch key.String() {
		case "y", "n":
			answer = key.String()

			return true, nil
		}

		return false, nil
	})
	if errors.Is(err, context.DeadlineExceeded) {
		fmt.Println("\rNo answer")
	}

	fmt.Println("\rAnswer:", answer)
}

func ExampleSimulateKeyPress() {
	go func() {
		SimulateKeyPress("Hello")             // Simulate key press for every letter in string
		SimulateKeyPress(keys.Enter)          // Simulate key press for Enter
		SimulateKeyPress(keys.CtrlShiftRight) // Simulate key press for Ctrl+Shift+Right
		SimulateKeyPress('x')                 // Simulate key press for a single rune
		SimulateKeyPress('x', keys.Down, 'a') // Simulate key presses for multiple inputs

		SimulateKeyPress(keys.Escape) // Simulate key press for Escape, which quits the program
	}()

	Listen(func(key keys.Key) (stop bool, err error) {
		if key.Code == keys.Escape || key.Code == keys.CtrlC {
			os.Exit(0) // Exit program on Escape
		}

		fmt.Println("\r" + key.String()) // Print every key press

		return false, nil // Return false to continue listening
	})
}

func ExampleListenReader() {
	input := strings.NewReader("hi\x1b[A\r")

	_ = ListenReader(input, func(key keys.Key) (stop bool, err error) {
		fmt.Println(key)

		return key.Code == keys.Enter, nil
	})

	// Output:
	// h
	// i
	// up
	// enter
}

func ExampleReader() {
	// One input answers two questions. The second answer was read together
	// with the first one, and the Reader keeps it for the second listener.
	input := NewReader(strings.NewReader("y\rn\r"))

	for _, question := range []string{"Continue?", "Overwrite?"} {
		var answer string

		_ = input.Listen(context.Background(), func(key keys.Key) (stop bool, err error) {
			if key.Code == keys.Enter {
				return true, nil
			}

			answer += key.String()

			return false, nil
		})

		fmt.Println(question, answer)
	}

	// Output:
	// Continue? y
	// Overwrite? n
}
