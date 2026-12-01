//go:build !(linux || freebsd || darwin || windows)

package audio

import "errors"

func systemInputName() string { return "system" }

func systemInputWorks() bool { return false }

func openSystemInput() (Source, error) {
	return nil, errors.New("live audio input is not written for this system yet")
}
