# Which licence covers what

For anyone who uses susynth, shares it or builds on it, and is no lawyer. It gives facts and links, as
of 27 December 2026. **It is not legal advice.** Where this page and a licence differ, the licence is what counts.

## Three parts, three licences

susynth is a program that a person adds modules to. Each part has a repository, a download and a licence of its own.

| Part | What it is | Licence | Its lists |
| --- | --- | --- | --- |
| [susynth](https://github.com/CurtisD4q/susynth) | the program: it plays, mixes and records. It has no language, no effects and no samples in it | [Apache 2.0](https://github.com/CurtisD4q/susynth/blob/main/LICENSE) | [LICENSES.md](https://github.com/CurtisD4q/susynth/blob/main/LICENSES.md), [THIRD-PARTY.md](https://github.com/CurtisD4q/susynth/blob/main/THIRD-PARTY.md) |
| [the Glicol module](https://github.com/CurtisD4q/susynth-glicol-module) | Glicol: the language and its engine | [MIT](https://github.com/CurtisD4q/susynth-glicol-module/blob/main/LICENSE), as Glicol is | [THIRD-PARTY.md](https://github.com/CurtisD4q/susynth-glicol-module/blob/main/THIRD-PARTY.md), [LICENSE-TEXTS.txt](https://github.com/CurtisD4q/susynth-glicol-module/blob/main/LICENSE-TEXTS.txt) |
| [the Sonic Pi module](https://github.com/CurtisD4q/susynth-sonicpi-module) | 40 effects, nearly all ported from Sonic Pi's: reverb, echo, distortion and the rest | [GPL 3.0](https://github.com/CurtisD4q/susynth-sonicpi-module/blob/main/LICENSE) | [THIRD-PARTY.md](https://github.com/CurtisD4q/susynth-sonicpi-module/blob/main/THIRD-PARTY.md), [LICENSE-TEXTS.txt](https://github.com/CurtisD4q/susynth-sonicpi-module/blob/main/LICENSE-TEXTS.txt) |

susynth's downloads hold neither module. A person adds one, and can take it away again.

**What the three licences are,** in a line each. The licences themselves say more:

- **MIT** and **Apache 2.0** let anyone use, change and share the code, also in something that is sold, and ask that
  the licence and the notices go with it. Apache 2.0 also has a part on patents.
- **GPL 3.0** lets anyone use, change and share the code too. Whoever gives out a program made from it has to
  offer its source, and has to put the whole of that program under the GPL.

## Parts inside them with a licence of their own

A part's licence does not cover what came from others. These keep theirs:

| Where | What | Licence |
| --- | --- | --- |
| susynth | **the vowel table**, `kit/voice/formants.go`: figures that the built-in singer is made with, copied from Sonic Pi | Eclipse Public License 2.0 or, as its second choice, GPL 2.0 or later with the Classpath Exception ([text](https://github.com/CurtisD4q/susynth/blob/main/kit/voice/LICENSE-formants)) |
| susynth | **two folders of our own** that run Glicol's engine file: `internal/glicolrun/` and `internal/glicolvm/` | MIT |
| susynth | **13 Go libraries by others and by us**, in `vendor/`, and Go itself | Apache 2.0, MIT or BSD, each as its own file says |
| susynth's source, not its downloads | 53 sets used as tests | MIT |
| Glicol module | the same vowel table, in `reader.wasm` | as above |
| Glicol module | the libraries its engines are built with, in Rust, and those of its two other programs, in Go; and what Rust and Go put in themselves | mostly MIT and Apache 2.0. One, smartstring, is under MPL 2.0 |
| Glicol module | **samples**: none, from version 0.6.0 | Version 0.5.0 carried 53 others by the same names, each under CC0: its [SAMPLES.md](https://github.com/CurtisD4q/susynth-glicol-module/blob/v0.5.0/SAMPLES.md) has each one's maker and source. Versions 0.4.2 and older carried Glicol's own set, from the Dirt-Samples, for which nobody has stated a licence. The sounds in the module's folder `addons/` are not in its download; the page there has each one's maker and licence |
| Sonic Pi module | the designs that the effects were ported from | by each effect: most are under the Eclipse Public License 2.0, as the vowel table is; the module's `THIRD-PARTY.md` has a row for each |
| Sonic Pi module | the part of susynth that its program is built with (`kit/`), and Go itself; with the language, wazero too, which is the sandbox a set runs in | Apache 2.0, and BSD |

## Where each list is

- **In susynth:** `LICENSES.md` has every part of the repository that is not under Apache 2.0, and where it came from.
  `THIRD-PARTY.md` has every library, with its version and holder. The texts are in `licenses/LICENSE-TEXTS.txt`, and a
  download has them with the libraries' own in its folder `THIRD_PARTY`.
- **In each module:** `THIRD-PARTY.md` and `LICENSE-TEXTS.txt`, in the repository and in the download.

## Why the Sonic Pi module is a program of its own

Its effects are under GPL 3.0, which asks that a program made from such code be under the GPL as a whole (its section
5). Up to version 1.5.2 the effects were inside susynth. From 2.0.0 susynth has none of them: they run in a small
program, `susynth-sonicpi-fx`, which the module brings and susynth starts beside itself. So the two are given out apart,
each under its own licence.

- **What passes between the two, for an effect:** sound, numbers, names and a few lines of text. No code does. Both are built with
  the same small part of susynth, which is under Apache 2.0.
  [WHAT-CROSSES.md](https://github.com/CurtisD4q/susynth-sonicpi-module/blob/main/WHAT-CROSSES.md) in the module has
  all of it, and what the two have in common.
- **What this page does not say:** whether the law sees two programs that work together so as one work or as two.
  That is a question for a lawyer.
- **Sonic Pi the language runs there too, and is not given out yet.** It is made in the same repository, under
  GPL 3.0. On 27 December 2026 the owner decided that it is to run in the module's own program, beside susynth and not
  inside it, and it is built so. More passes for the language than for an effect: the whole text of a set goes to it,
  and notes, mistakes and words come back, as lines of text in a form that is susynth's. No code of the module's
  runs inside susynth for it.

## Earlier versions

Versions up to 1.5.2 were one program with all of this inside, released under MIT. What is our own in them stays under
MIT. What came from others in them is under its own licence, there as here. `LICENSES.md` has a table of what was
where.

## What is not settled

- The Sonic Pi language is in no download yet, and two things in it have no entry in the module's lists:
  [`language/missing.txt`](https://github.com/CurtisD4q/susynth-sonicpi-module/blob/main/language/missing.txt) names them.
- For the vowel table, what is not known of where its figures first came from is in `LICENSES.md`.
- What else is known to be missing from a repository's lists is in its file `licenses/missing.txt`. A check in each repository
  fails when something new is given out without an entry.
