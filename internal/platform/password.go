package platform

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"strings"
)

// ReadPassword confirms the password without echoing either input. It never
// falls back to reading an unprotected pipe.
func ReadPassword() (string, error) {
	restore, err := maskPasswordInput(os.Stdin)
	if err != nil {
		return "", err
	}
	defer restore()
	// Restore terminal state on Ctrl+C as well as ordinary return.
	interrupt := make(chan os.Signal, 1)
	done := make(chan struct{})
	signal.Notify(interrupt, os.Interrupt)
	defer signal.Stop(interrupt)
	defer close(done)
	go func() {
		select {
		case <-interrupt:
			restore()
			os.Exit(130)
		case <-done:
		}
	}()
	reader := bufio.NewReaderSize(os.Stdin, 1024)
	read := func(prompt string) (string, error) {
		fmt.Fprint(os.Stderr, prompt)
		line, err := reader.ReadSlice('\n')
		fmt.Fprintln(os.Stderr)
		if err != nil {
			return "", errors.New("password input incomplete or too long")
		}
		return strings.TrimSuffix(strings.TrimSuffix(string(line), "\n"), "\r"), nil
	}
	first, err := read("Passwort: ")
	if err != nil {
		return "", err
	}
	second, err := read("Passwort wiederholen: ")
	if err != nil || first != second {
		return "", errors.New("password confirmation does not match")
	}
	return first, nil
}
