//go:build !unix

package beside

import "os"

const canShare = false

func mapFile(*os.File, int) ([]byte, error) { return nil, ErrNoShare }
func mapRead(*os.File, int) ([]byte, error) { return nil, ErrNoShare }
func unmap([]byte) error                    { return nil }
