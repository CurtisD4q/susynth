//go:build race

package synth

// raceOn: the tests run under the race detector, many times slower; the
// heaviest measure a subset there (the full set runs without it).
const raceOn = true
