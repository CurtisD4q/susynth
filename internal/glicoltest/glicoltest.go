// Package glicoltest gives the tests the Glicol they are run with: the
// Glicol module's, at the commit pinned in internal/modtest, and nothing
// of any Glicol in this repository. A test that plays a set, or asks what
// one says, is then a test of susynth as it is with the module added.
//
// Which language the program has is settled as it starts, before a test
// can say. So a package's TestMain begins with Use, which starts the test
// program again with the module chosen. fxtest.Main and fxtest.Run do it.
//
// SUSYNTH_GLICOL, where it is set, is left as it is: "built-in" runs the
// tests with the Glicol compiled in, and "module:FOLDER" with another
// module than the one pinned.
package glicoltest

import (
	"fmt"
	"os"
	"syscall"

	"github.com/CurtisD4q/susynth/internal/chosen"
	"github.com/CurtisD4q/susynth/internal/modtest"
	"github.com/CurtisD4q/susynth/kit/lang"
	"github.com/CurtisD4q/susynth/kit/songmodel"
)

// Use has the tests run with the pinned Glicol module: it starts this
// program again with it chosen, and comes back only when it is, or when
// the environment has chosen already. It is the first thing a TestMain
// does. Where the module cannot be had the tests fail, and say why.
func Use() {
	if os.Getenv(chosen.Env) != "" {
		return
	}
	src, err := modtest.Glicol.Source()
	if err == nil {
		err = os.Setenv(chosen.Env, "module:"+src)
	}
	var self string
	if err == nil {
		self, err = os.Executable()
	}
	if err == nil {
		err = syscall.Exec(self, os.Args, os.Environ())
	}
	fmt.Fprintln(os.Stderr, "glicoltest: these tests need the Glicol module, which could not be had:", err)
	os.Exit(1)
}

// Lang is Glicol, with every ability it answers (lang.As).
func Lang() lang.Reader { return chosen.Reader() }

// Set is the set code makes in Glicol, as the song model knows it.
func Set(code string) *songmodel.Set { return songmodel.For(Lang(), code) }

// Mistakes are what Glicol says is wrong in code.
func Mistakes(code string) []lang.Mistake {
	if c, ok := lang.As[lang.Checker](Lang()); ok {
		return c.Mistakes(code)
	}
	return Lang().Read(code).Mistakes
}
