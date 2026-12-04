//go:build !unix

package shm

import "os"

const supported = false

func mapFile(*os.File, int) ([]byte, error) { return nil, ErrUnsupported }

func unmap([]byte) error { return nil }
