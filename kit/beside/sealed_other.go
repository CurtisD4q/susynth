//go:build !linux

package beside

import (
	"errors"
	"os"
)

func keepsSize(*os.File) bool  { return false }
func unchanging(*os.File) bool { return false }
func sealAll(*os.File) error   { return errNoSeals }

var errNoSeals = errors.New("this system has no memory that is sealed")

func sealed(string, int) (*os.File, error) { return nil, errNoSeals }
func unnamed(string) (*os.File, error)     { return nil, errNoSeals }
