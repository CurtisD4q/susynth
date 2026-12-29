//go:build !linux

package beside

import (
	"errors"
	"os"
)

func keepsSize(*os.File) bool { return false }

func sealed(string, int) (*os.File, error) {
	return nil, errors.New("this system has no memory that is sealed at its size")
}
