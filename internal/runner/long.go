package runner

import "time"

// Longer is how much longer than another a language may take over a set of so many bytes, to read it and
// to run it: a long set is not a language that hangs. It is some three times what the slowest there is
// takes on a computer that has much else to do, in tenths of a second: a short set has no longer.
func Longer(bytes int) time.Duration {
	return (time.Duration(bytes) * 40 * time.Microsecond).Truncate(100 * time.Millisecond)
}
