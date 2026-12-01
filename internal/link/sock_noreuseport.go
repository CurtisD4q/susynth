//go:build unix && !(darwin || freebsd || netbsd || openbsd || dragonfly)

package link

func sharePort(int) error { return nil }
