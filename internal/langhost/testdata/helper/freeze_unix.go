//go:build unix

package main

import (
	"os"
	"syscall"
)

func freeze() {
	syscall.Kill(os.Getpid(), syscall.SIGSTOP)
	select {} // the signal takes a moment
}
