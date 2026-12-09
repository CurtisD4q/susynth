//go:build race

package live

// raceOn: the tests run under the race detector, where Ruby in
// WebAssembly is many times slower.
const raceOn = true
