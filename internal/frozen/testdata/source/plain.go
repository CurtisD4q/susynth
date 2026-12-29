//go:build !strange && !wasip1

package main

import "io"

func filters(in io.Reader, out io.Writer) (io.Reader, io.Writer) { return in, out }
