package plughost

import (
	"strings"
	"testing"
)

func TestServe(t *testing.T) {
	var out strings.Builder
	if err := Serve(strings.NewReader("ping\n\nload\tx.clap\n"), &out); err != nil {
		t.Fatal(err)
	}
	want := "hello susynth-plughost 1\npong\nerr\tload\tnot known to this plug-in host\n"
	if out.String() != want {
		t.Fatalf("%q", out.String())
	}
}
