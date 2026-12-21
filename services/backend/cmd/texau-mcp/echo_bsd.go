//go:build darwin || freebsd || netbsd || openbsd || dragonfly

package main

import "golang.org/x/sys/unix"

func termiosRequests() (get, set uint) {
	return unix.TIOCGETA, unix.TIOCSETA
}
