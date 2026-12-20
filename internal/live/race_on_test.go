//go:build race

package live

// raceOn: the tests run under the race detector, many times slower; the
// heaviest renders a part of the library there (all of it runs without).
const raceOn = true
