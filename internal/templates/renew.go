package templates

import (
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/CurtisD4q/min-base/safefile"

	"github.com/CurtisD4q/susynth/kit/lang"
)

// released are the starter sets as releases have written them, by their files'
// names and the SHA-256 of what they held. One that has since been changed for
// good is here, so that a sets folder that still has it can be given today's. A
// person's own set never is: not a byte of these was theirs.
var released = map[string][]string{
	// susynth 1.2.0 to 1.5.2, and the Glicol module 0.4.1 to 0.5.0. Their drums
	// were samples of Glicol's own, which the module no longer brings
	"template-dnb.glicol":    {"6932fbf4484cfc5d5455f3d25e6cd0a711ec9b085dee888c0320e626647cf285"},
	"template-house.glicol":  {"df852c2584e94cdea547eb74d20e2e67e4e472e3bd75831513f41f5f6c6309a7"},
	"template-lofi.glicol":   {"509702d6f7c6007f9a698873ea001f911339c82d20ae5b9f8285441e1edad807"},
	"template-techno.glicol": {"990dc8d2cfb83458cc3ee71599415fd40966d105183f28d04fba160aa2476b51"},
}

// Renewal counts the times released was added to: a sets folder is renewed once
// for each.
const Renewal = 1

// Renew writes today's text over each of sets that is in the sets folder dir as a
// release wrote it, byte for byte, and says which those were. One that somebody has
// worked on, though its text is that still (worked: it has a mix, or a sound, kept
// beside it), is left wholly alone, and today's is put beside it under a free name:
// beside are those names. One that was changed or deleted is left as it is. has is
// whether sets are later than those released: with an older language they are not,
// and there is nothing to give yet.
func Renew(dir string, sets []lang.Entry, worked func(file string) bool) (renewed, beside []string, has bool, err error) {
	for _, set := range sets {
		was := released[set.Name]
		if len(was) == 0 || !goodName.MatchString(set.Name) || len(set.Example) > MaxSize || isOne(was, []byte(set.Example)) {
			continue
		}
		has = true
		p := filepath.Join(dir, set.Name)
		if st, err := os.Lstat(p); err != nil || !st.Mode().IsRegular() || st.Size() > MaxSize {
			continue
		}
		f, err := os.Open(p)
		if err != nil {
			continue
		}
		b, err := io.ReadAll(io.LimitReader(f, MaxSize+1))
		f.Close()
		if err != nil || !isOne(was, b) {
			continue
		}
		if !worked(p) {
			if err := safefile.WriteString(p, set.Example, 0o644); err != nil {
				return renewed, beside, has, err
			}
			renewed = append(renewed, set.Name)
			continue
		}
		name, there := free(dir, set, worked)
		if there { // it was given it before, and something after that went wrong
			continue
		}
		if err := safefile.WriteString(filepath.Join(dir, name), set.Example, 0o644); err != nil {
			return renewed, beside, has, err
		}
		beside = append(beside, name)
	}
	return renewed, beside, has, nil
}

// free is a name for set beside the one of its name: template-house-2.glicol, or the
// next number that no file has and nothing is kept under. there is that one of them
// holds its text already.
func free(dir string, set lang.Entry, worked func(file string) bool) (name string, there bool) {
	ext := filepath.Ext(set.Name)
	for n := 2; ; n++ {
		name = strings.TrimSuffix(set.Name, ext) + "-" + strconv.Itoa(n) + ext
		p := filepath.Join(dir, name)
		if _, err := os.Lstat(p); err == nil {
			if b, err := os.ReadFile(p); err == nil && string(b) == set.Example {
				return name, true
			}
			continue
		}
		if !worked(p) {
			return name, false
		}
	}
}

func isOne(sums []string, text []byte) bool {
	h := sha256.Sum256(text)
	for _, s := range sums {
		if s == hex.EncodeToString(h[:]) {
			return true
		}
	}
	return false
}
