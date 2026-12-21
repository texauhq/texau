//go:build linux || darwin || freebsd || netbsd || openbsd || dragonfly

package main

import (
	"bufio"
	"errors"
	"io"
	"os"
	"os/signal"
	"sync"
	"syscall"

	"golang.org/x/sys/unix"
)

// stdinIsTerminal reports whether standard input is a terminal.
func stdinIsTerminal() bool {
	get, _ := termiosRequests()
	_, err := unix.IoctlGetTermios(int(os.Stdin.Fd()), get)
	return err == nil
}

// readPassword reads one line from in. A terminal fd is read with echo off.
// A pipe or other non-terminal fd is read as-is and nothing is written to prompt.
func readPassword(in *bufio.Reader, fd int, prompt io.Writer) (string, error) {
	get, set := termiosRequests()
	state, err := unix.IoctlGetTermios(fd, get)
	if err != nil {
		if errors.Is(err, unix.ENOTTY) {
			return readLine(in)
		}
		return "", err
	}
	return readPasswordNoEcho(in, fd, prompt, set, state)
}

func readPasswordNoEcho(in *bufio.Reader, fd int, prompt io.Writer, set uint, state *unix.Termios) (string, error) {
	saved := *state
	hidden := saved
	hidden.Lflag &^= unix.ECHO
	if err := unix.IoctlSetTermios(fd, set, &hidden); err != nil {
		return "", err
	}

	var once sync.Once
	restore := func() {
		once.Do(func() {
			_ = unix.IoctlSetTermios(fd, set, &saved)
		})
	}
	defer restore()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	defer signal.Stop(sigCh)

	done := make(chan struct{})
	defer close(done)
	go func() {
		select {
		case sig := <-sigCh:
			restore()
			signal.Stop(sigCh)
			signal.Reset(syscall.SIGINT, syscall.SIGTERM)
			if s, ok := sig.(syscall.Signal); ok {
				_ = syscall.Kill(os.Getpid(), s)
			}
		case <-done:
		}
	}()

	line, err := readLine(in)
	restore()
	if _, werr := io.WriteString(prompt, "\n"); werr != nil && err == nil {
		err = werr
	}
	return line, err
}
