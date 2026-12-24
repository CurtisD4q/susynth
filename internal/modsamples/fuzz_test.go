package modsamples

import (
	"archive/zip"
	"bytes"
	"testing"
)

// Whatever an archive holds, reading it and each sample it names neither
// falls over nor gives more than a sample may be.
func FuzzRead(f *testing.F) {
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	w, _ := z.Create("808bd.flac")
	w.Write([]byte("fLaC and no more"))
	w, _ = z.Create("../up.flac")
	w.Write([]byte("x"))
	z.Close()
	f.Add(b.Bytes())
	f.Add([]byte("PK\x03\x04"))
	f.Add([]byte{})
	f.Fuzz(func(t *testing.T, data []byte) {
		a, err := Read(data)
		if err != nil {
			return
		}
		for _, n := range a.Names() {
			if b, err := a.FLAC(n); err == nil && len(b) > maxSample {
				t.Errorf("%q is %d bytes", n, len(b))
			}
		}
	})
}
