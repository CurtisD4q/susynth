package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/susynth/susynth-glicol/internal/paths"
	"github.com/susynth/susynth-glicol/internal/soundfile"
)

// libraryCmd is `susynth-glicol library [unused [-w] [FOLDER...]]`: the
// library's files, or those no sound file names. The sound files looked
// at are those of the sets folder and of the folders given; -w sets the
// unused aside in the library's .unused folder. Nothing is deleted.
func libraryCmd(args []string) int {
	if len(args) == 0 || args[0] != "unused" {
		all, err := soundfile.LibraryFiles()
		if err != nil {
			fmt.Fprintln(os.Stderr, "susynth-glicol:", err)
			return 1
		}
		fmt.Printf("%s: %d file(s)\n", soundfile.Library(), len(all))
		for _, n := range all {
			fmt.Println("  " + n)
		}
		return 0
	}
	fs := flag.NewFlagSet("library unused", flag.ExitOnError)
	write := fs.Bool("w", false, "set the unused files aside in the library's .unused folder (nothing is deleted)")
	fs.Parse(args[1:])
	folders := []string{paths.SetsDir()}
	for _, f := range fs.Args() {
		folders = append(folders, paths.Expand(f))
	}
	sounds := soundfile.SoundFiles(folders...)
	unused, err := soundfile.Unused(sounds)
	if err != nil {
		fmt.Fprintln(os.Stderr, "susynth-glicol:", err)
		return 1
	}
	fmt.Printf("%d sound file(s) looked at, in %d folder(s): %d library file(s) none of them names\n", len(sounds), len(folders), len(unused))
	for _, n := range unused {
		fmt.Println("  " + n)
	}
	if len(unused) == 0 {
		return 0
	}
	if !*write {
		fmt.Println("A song kept outside the sets folder may still name one: give its folder too.\n-w sets them aside in the library's .unused folder; nothing is deleted.")
		return 0
	}
	dest, err := soundfile.SetAside(unused, time.Now().Format("2006-01-02"))
	if err != nil {
		fmt.Fprintln(os.Stderr, "susynth-glicol:", err)
		return 1
	}
	fmt.Printf("set aside in %s (move one back into %s to use it again)\n", dest, filepath.Base(soundfile.Library()))
	return 0
}
