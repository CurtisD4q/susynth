//go:build !linux

package main

import "errors"

// Elsewhere soak cannot find or stop the plug-in helpers, or count open
// files: -crash does nothing and the files go unreported.
func plugHelpers() []int   { return nil }
func killHelper(int) error { return errors.New("not on this system") }
func openFiles() int       { return -1 }
func stolen() int64        { return -1 }
