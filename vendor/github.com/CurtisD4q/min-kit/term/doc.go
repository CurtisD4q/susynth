// Package term is Mint's terminal layer: raw mode, key and mouse input,
// what the terminal can do (its profile, cached in termcaps.json), and
// writing frames, sending only the rows that changed.
//
// It knows nothing about screens. When something happens that the screens
// care about (focus, the pointer, taking the screen over, waiting for a
// key) it calls the Hooks the kit installs with SetHooks.
//
// Programs normally use it through mint, which keeps Key, ReadKey,
// TermSize and the rest under their old names. Import term directly only
// for terminal work without Mint's screens.
//
// Names under "For tests" let a test stand in for a terminal.
package term
