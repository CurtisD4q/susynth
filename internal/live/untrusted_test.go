package live

import (
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"github.com/CurtisD4q/susynth/internal/runner"
)

// FuzzWantedSample: a set, or a module, says the name and the address of a
// sample to fetch. One that is not refused has a name that makes a file in
// the samples folder itself, and an address on the web whose host is the
// one the person is asked about.
func FuzzWantedSample(f *testing.F) {
	for _, s := range [][2]string{
		{"kick", "https://example.com/kick.wav"}, {"../x", "https://example.com/x.wav"}, {"kick", "file:///etc/passwd"}, {"kick", "//example.com/x"},
		{"kick", "https://good.com@evil.com/x.wav"}, {"kick", "https://good.com\\@evil.com/x"}, {"kick", "HTTPS://EXAMPLE.com:443/x"}, {"kick", "http://[::1]/x"},
		{"kick\n", "https://example.com"}, {"kick", "https://example.com/\n"}, {"kick", "https:/x"}, {"", ""}, {"kick.wav", "http://a"}, {"kick", "ftp://a/b"},
	} {
		f.Add(s[0], s[1])
	}
	f.Fuzz(func(t *testing.T, name, address string) {
		host, err := hostOf(runner.Want{Name: name, URL: address})
		if err != nil {
			return
		}
		dir := filepath.Join(string(filepath.Separator), "samples")
		for _, ext := range []string{".wav", ".flac", ""} {
			file, from := samplePath(dir, name, ext)
			if filepath.Dir(file) != dir || filepath.Dir(from) != dir || strings.HasPrefix(filepath.Base(file), ".") {
				t.Fatalf("%q would be kept at %s, with its address at %s", name, file, from)
			}
		}
		u, err := url.Parse(address)
		if err != nil || host == "" || !strings.EqualFold(u.Host, host) || (u.Scheme != "http" && u.Scheme != "https") {
			t.Fatalf("%q is asked about as %q", address, host)
		}
	})
}
