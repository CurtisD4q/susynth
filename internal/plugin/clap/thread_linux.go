//go:build linux

package clap

import "syscall"

// ThreadID is the OS thread the caller is on, as plug-ins' thread checks
// see it.
func ThreadID() int64 { return int64(syscall.Gettid()) }
