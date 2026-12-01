package main

import (
	"bufio"
	"os"
	"strings"
	"testing"
)

func TestServe(t *testing.T) {
	inR, inW, _ := os.Pipe()
	outR, outW, _ := os.Pipe()
	done := make(chan int)
	go func() { done <- serve(inR, outW); outW.Close() }()
	inW.WriteString("ping\n\nload\tx.clap\n")
	inW.Close()
	if code := <-done; code != 0 {
		t.Fatal(code)
	}
	var lines []string
	sc := bufio.NewScanner(outR)
	for sc.Scan() {
		lines = append(lines, sc.Text())
	}
	want := []string{"hello susynth-plughost 1", "pong", "err\tload\tnot known to this plug-in host"}
	if strings.Join(lines, "|") != strings.Join(want, "|") {
		t.Fatalf("%q", lines)
	}
}
