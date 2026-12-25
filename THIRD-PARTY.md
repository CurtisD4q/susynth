# Third-party code and files in susynth

A list of what is there. It is not legal advice, and says nothing of what is allowed.

Read at commit `51532e2` (24 December 2026), and again as Glicol left (25 December).
susynth's own code is under Apache-2.0 (`LICENSE`); `LICENSES.md` says which parts of this
repository are under another licence. This file lists what comes from other people: the Go
libraries in `vendor/`, and every file the program carries inside itself. A language, its
engine and its effects are in modules, which are not part of susynth; each has a list of its
own.

## What to look at

- **Every Go library here is under Apache-2.0, MIT or BSD-3-Clause.** None in `vendor/` is
  under GPL, LGPL, AGPL or MPL, and every one has a licence file.
- **One table of figures in susynth's own source is under the Eclipse Public License 2.0:** the
  sung vowels' formants, copied from Sonic Pi (below, after the files the program carries).
- **One vendored library has a `NOTICE` file: wazero.** susynth's own `NOTICE` carries its
  two lines. No other library in `vendor/` has one.
- **Two libraries hold code under a second licence or from a second author**, in files
  beside their own: oto and purego (the table's notes say which).
- **A release archive carries** `LICENSE`, `NOTICE`, `LICENSES.md`, this file, a folder
  `THIRD_PARTY/` with the `LICENSE` of each of the 13 libraries and wazero's `NOTICE`, and
  `LICENSE-TEXTS.txt`: Go's licence files, that of the two folders of ours under MIT, and that
  of the table of sung vowels' formants (`licenses/LICENSE-TEXTS.txt` here). It does not carry `LICENSE-oboe`, which the notes
  below name.

## The Go libraries in `vendor/`

All 13 modules that `vendor/modules.txt` names. All 13 are compiled into `susynth` on Linux;
`susynth-plughost` has four of them (min-sys, min-tools, purego, golang.org/x/sys). The
licence is the one the text of the module's own `LICENSE` file is, read here; "holder" is
the copyright line that file gives, where it gives one.

| Module | Version | Licence | Holder, as its file says | Other files and notes |
| --- | --- | --- | --- | --- |
| github.com/CurtisD4q/min-base | 3be6186620ce (20 Dec 2026) | Apache-2.0 | none filled in | |
| github.com/CurtisD4q/min-contracts | c2fc7902a318 (20 Dec 2026) | Apache-2.0 | none filled in | |
| github.com/CurtisD4q/min-kit | 3e9818c668bb (25 Dec 2026) | Apache-2.0 | none filled in | |
| github.com/CurtisD4q/min-media | a34cd2ee8bb2 (25 Dec 2026) | Apache-2.0 | none filled in | |
| github.com/CurtisD4q/min-sys | 5ee73b0ff36d (20 Dec 2026) | Apache-2.0 | none filled in | |
| github.com/CurtisD4q/min-tools | ebbfc69fd79c (20 Dec 2026) | Apache-2.0 | none filled in | |
| github.com/ebitengine/oto/v3 | v3.5.1 | Apache-2.0 | none filled in; its files say The Oto Authors | `internal/oboe/LICENSE-oboe`: Apache-2.0; 138 files there say The Android Open Source Project. Those files are for Android and are not compiled on Linux |
| github.com/ebitengine/purego | v0.11.3 | Apache-2.0 | none filled in; its files say The Ebitengine Authors | 23 files in `internal/fakecgo` and three `abi_*.h` name The Go Authors; the three headers, and others among them, say "a BSD-style license that can be found in the LICENSE file". The `LICENSE` file in this folder is Apache-2.0; Go's BSD text is not in it |
| github.com/hajimehoshi/go-mp3 | v0.3.4 | Apache-2.0 | none filled in; its files say Hajime Hoshi | `AUTHORS` |
| github.com/jfreymuth/oggvorbis | v1.0.6 | MIT | Johann Freymuth | |
| github.com/jfreymuth/pulse | v0.1.3 | MIT | Johann Freymuth | |
| github.com/tetratelabs/wazero | v1.12.0 | Apache-2.0 | wazero authors | `NOTICE`: "wazero / Copyright 2020-2023 wazero authors" |
| golang.org/x/sys | v0.51.0 | BSD-3-Clause | The Go Authors | `PATENTS`: Google's patent grant for Go |

"None filled in" means the Apache-2.0 text is there whole and its last lines still read
"Copyright [yyyy] [name of copyright owner]". The six min-* libraries have the same `LICENSE`
file, byte for byte.

Go itself, whose standard library and runtime are compiled into both programs, is under
BSD-3-Clause with the same `PATENTS` grant. It is not in `vendor/`; its two files are in
`licenses/LICENSE-TEXTS.txt`.

## Files the program carries inside itself (`go:embed`)

Seven lines embed files. None is a sound or a font: the program carries no sample, no
recording and no font.

| What | Where | Whose |
| --- | --- | --- |
| The man page and three guides | `cmd/susynth/susynth.1`, `agents.txt`, `mixing.txt`, `start.txt` | this repository's |
| What MIDI controllers send as they leave the factory | `internal/midi/controllers.txt` | written here; each controller's entry says where its numbers were read (makers' manuals, forums, other programs' tables) |
| The words and layout of a plan | `kit/plan/words.txt`, `kit/plan/format.txt` | this repository's |

Not embedded, but written into the source as figures: the table of sung vowels' formants in
`kit/voice/formants.go`. Its comment says they are the figures Sonic Pi's vowel effect
uses, which are those of the Csound manual's table but for six (the manual is under the GNU Free
Documentation License). That file is under the licence of the Sonic Pi design it is copied from:
the Eclipse Public License 2.0, or GPL 2.0 or later with the Classpath Exception
(`kit/voice/LICENSE-formants`). `LICENSES.md` says what was compared.

## Other files from elsewhere, not in the program

- `internal/live/testdata/compat/`: 76 sets used as tests. 51 name MIT or Qichao Lan. Of the
  25 that name neither, two say they are Glicol's and 23 were written here by an AI;
  `LICENSES.md` lists them.
- `internal/synth/testdata/`: three short tones (`tone.mp3`, `tone.ogg`, `tone16.aiff`,
  25 kB together) used by tests. Nothing beside them says where they are from.
- The lists in `internal/packs` and `internal/instruments` name sample packs and instruments
  that susynth can fetch when asked, each with the licence its entry gives (CC0, CC BY 4.0,
  public domain). None of those files is in this repository or in the program.

## `NOTICE`

`NOTICE` agrees with what was found: it names wazero, the one library with a `NOTICE` file.

## How it was checked, and what was not

- Each module's `LICENSE` was read and matched to a licence by its text. The six Apache-2.0
  texts that are not the min-* libraries' were not compared word for word with the
  licence's published text.
- Which modules are compiled in was read from `go list -deps` for Linux, macOS and Windows.
- Other holders inside a module were found by searching its files for copyright lines.
- Outside the repository, only Glicol's, Sonic Pi's and the Csound manual's licences were
  looked up: no Go library's licence was confirmed on its own site.
