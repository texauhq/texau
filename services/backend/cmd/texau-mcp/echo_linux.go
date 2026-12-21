//go:build linux

package main

import "golang.org/x/sys/unix"

func termiosRequests() (get, set uint) {
	return unix.TCGETS, unix.TCSETS
}
