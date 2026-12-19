//go:build !(linux && (amd64 || arm64))

package audio

// quietALSA is alsa_quiet_linux.go's: here oto does not load libasound,
// or there is no way to give it a handler without C.
func quietALSA() {}

func alsaSaid() string { return "" }
