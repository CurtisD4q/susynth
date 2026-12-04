package util

import (
	"os"
	"strings"
)

// The names people see moved from mint to min: MINT_KEYS is now MIN_KEYS,
// ~/.config/mint-interfaces is now ~/.config/min-interfaces, and so on.
// The helpers below read the new name first and fall back to the old one,
// so a setting or a folder made before the rename keeps working.

// LookupEnv is os.LookupEnv for a MIN_ variable that also reads the
// variable's old MINT_ name when the new one is not set. Any other name is
// looked up as it is.
func LookupEnv(key string) (string, bool) {
	if v, ok := os.LookupEnv(key); ok {
		return v, true
	}
	if rest, ok := strings.CutPrefix(key, "MIN_"); ok {
		return os.LookupEnv("MINT_" + rest)
	}
	return "", false
}

// Getenv is os.Getenv for a MIN_ variable that also reads the variable's
// old MINT_ name when the new one is not set (see LookupEnv).
func Getenv(key string) string {
	v, _ := LookupEnv(key)
	return v
}

// PreferNew picks between a folder or file's new path and the path it had
// before the rename: the old one while only it exists, else the new one.
// Nothing is moved, so a person can go back to an older program and find
// their things where they left them.
func PreferNew(newPath, oldPath string) string {
	if _, err := os.Lstat(newPath); err == nil {
		return newPath
	}
	if _, err := os.Lstat(oldPath); err == nil {
		return oldPath
	}
	return newPath
}
