//go:build !linux && !darwin && !freebsd && !netbsd && !openbsd && !dragonfly

package main

import (
	"bufio"
	"io"
	"os"
)

// stdinIsTerminal reports whether standard input is a terminal.
func stdinIsTerminal() bool {
	return isTerminal(int(os.Stdin.Fd()))
}

// readPassword reads one line from in. Terminals on this OS cannot hide echo,
// so the prompt is told that the password will be visible. A non-terminal fd
// is read silently.
func readPassword(in *bufio.Reader, fd int, prompt io.Writer) (string, error) {
	if isTerminal(fd) {
		if _, err := io.WriteString(prompt, "Password input is visible.\n"); err != nil {
			return "", err
		}
	}
	return readLine(in)
}

func isTerminal(fd int) bool {
	for _, f := range []*os.File{os.Stdin, os.Stdout, os.Stderr} {
		if f == nil || int(f.Fd()) != fd {
			continue
		}
		fi, err := f.Stat()
		if err != nil {
			return false
		}
		return fi.Mode()&os.ModeCharDevice != 0
	}
	return false
}
