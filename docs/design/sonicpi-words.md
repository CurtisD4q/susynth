# Where susynth and its effects module speak Sonic Pi

A list, and nothing else: no line of the program or of the module was changed to make it. It is the companion of [glicol-words.md](glicol-words.md), for the effects side. It was made from susynth at `81ad0ee` with the commands' pull requests (#101, #103, #104, #107) in, and susynth-sonicpi-module at `37fa10b`, and the names were compared with Sonic Pi's own list of its effects (sonic-pi-net/sonic-pi at `68a38d0`, `synthinfo.rb`).

Each place is one of three kinds.

- **typed**: a name a person must type in a set, an effect's or an option's (`// keys through reverb room 0.8`). It is right for as long as some module brings an effect of that name with that option. It is Sonic Pi's name, not susynth's.
- **wording**: words that would be wrong, or would mislead, if another module brought the same effect: they say whose the effect is, or call it built in, or describe it as this one module makes it.
- **another matter**: it says Sonic Pi, and is not about the effects.

## The counts

| | places |
|---|---|
| the effects' names: Sonic Pi's | 39 of 40 |
| the effects' options a set can give | 161 across the 40 |
| the module's own words to a person | 8 |
| susynth: typed | 45 |
| susynth: wording | 71 |
| susynth: another matter | 11 |

The catalogue has 28 entries in the list: 26 effects, counted under both typed (the name and the example) and wording (the description), and the bus and sends entries, whose examples name reverb, counted as typed. susynth's places are in 20 files.

## 1. The names a person types

The module brings 40 effects. 39 have the name Sonic Pi gives them. One, `filter` (a low cut and a high cut), is susynth's own and is not in Sonic Pi. A set names an effect after `through`, or after a bus's name, so every one of these is typed.

Their options are Sonic Pi's names too (`room`, `phase`, `decay`, `distort`, `cutoff_min`, `slope_above`, `vowel_sound`…), with these differences, found by comparing the two by program:

- `filter`'s `low_cut` and `high_cut` are susynth's own.
- Frequencies are given in Hz, where Sonic Pi takes MIDI notes. For most the name is kept (`cutoff`, `cutoff_min`, `cutoff_max`, `centre`, `freq`); the eq's bands are renamed for a set, `low_freq` for Sonic Pi's `low_note` and so on (`low_shelf_freq`, `low_freq`, `mid_freq`, `high_freq`, `high_shelf_freq`).
- Times (`phase`, `decay`, `max_phase`, `attack`, `release`) are in beats, made seconds by susynth before the module sees them. Sonic Pi also counts them in beats, so this is the same to a person.
- `autotuner` has `time_dispersion`, `flanger` and `tremolo` have `pulse_width`, and `gverb` has `max_room`, which my reading of Sonic Pi's file did not find on those effects. That reading is a pattern over Ruby and can miss; see the end.
- `voice` of `vowel` is described in susynth as another voice for each number. In Sonic Pi, and in the module since 28 December 2026, it goes on by so many vowels.
- `mix`, `amp` and `sidechain CHAIN` are susynth's engine's, not the module's: they work on any module's effect.
- Sonic Pi's `_slide` options, `pre_amp` and `pre_mix` are not there.

| Effect | Sonic Pi's name | Options the module takes |
|---|---|---|
| `autotuner` | yes | formant_ratio, grains_period, max_formant_ratio, min_freq, note, retune, strength, time_dispersion, transpose |
| `band_eq` | yes | db, freq, res |
| `bitcrusher` | yes | bits, cutoff, sample_rate |
| `bpf` | yes | centre, res |
| `compressor` | yes | clamp_time, relax_time, slope_above, slope_below, threshold |
| `distortion` | yes | distort |
| `echo` | yes | phase, decay, max_phase |
| `eq` | yes | high, high_note, high_q, high_shelf, high_shelf_note, high_shelf_slope, low, low_note, low_q, low_shelf, low_shelf_note, low_shelf_slope, mid, mid_note, mid_q |
| `filter` | no: susynth's own | high_cut, low_cut, res |
| `flanger` | yes | decay, delay, depth, feedback, invert_flange, invert_wave, max_delay, phase, phase_offset, pulse_width, stereo_invert_wave, wave |
| `gverb` | yes | amp, damp, dry, max_room, pre_damp, ref_level, release, room, spread, tail_level |
| `hpf` | yes | cutoff |
| `ixi_techno` | yes | cutoff_max, cutoff_min, phase, phase_offset, res |
| `krush` | yes | cutoff, gain, res |
| `level` | yes | none |
| `lpf` | yes | cutoff |
| `mono` | yes | pan |
| `nbpf` | yes | centre, res |
| `nhpf` | yes | cutoff |
| `nlpf` | yes | cutoff |
| `normaliser` | yes | level |
| `nrbpf` | yes | centre, res |
| `nrhpf` | yes | cutoff, res |
| `nrlpf` | yes | cutoff, res |
| `octaver` | yes | sub_amp, subsub_amp, super_amp |
| `pan` | yes | amp, pan |
| `panslicer` | yes | amp, invert_wave, pan_max, pan_min, phase, phase_offset, prob_pos, probability, pulse_width, seed, smooth, smooth_down, smooth_up, wave |
| `ping_pong` | yes | not listed by the program; the catalogue shows phase, feedback |
| `pitch_shift` | yes | pitch, pitch_dis, time_dis, window_size; and `quality`, which is the module's own and not Sonic Pi's |
| `rbpf` | yes | centre, res |
| `reverb` | yes | room, damp |
| `rhpf` | yes | cutoff, res |
| `ring_mod` | yes | freq, mod_amp |
| `rlpf` | yes | cutoff, res |
| `slicer` | yes | amp_max, amp_min, invert_wave, phase, phase_offset, prob_pos, probability, pulse_width, seed, smooth, smooth_down, smooth_up, wave |
| `tanh` | yes | krunch |
| `tremolo` | yes | depth, invert_wave, phase, phase_offset, pulse_width, wave |
| `vowel` | yes | voice, vowel_sound |
| `whammy` | yes | deltime, grainsize, max_delay_time, pre_amp, transpose |
| `wobble` | yes | cutoff_max, cutoff_min, filter, invert_wave, phase, phase_offset, prob_pos, probability, pulse_width, res, seed, smooth, smooth_down, smooth_up, wave |

echo, reverb and ping_pong are made another way in the module, and the program that listed the options could not read theirs; what is shown for them is from the module's source and susynth's catalogue, by eye.

## 2. The module's own words to a person

susynth-sonicpi-module at `37fa10b`. Apart from the 40 names, it says little.

| Where | The words | Kind | Which |
|---|---|---|---|
| build.sh:26 | "name": "sonicpi" | wording | the module's name, which a person types in susynth modules add, check and remove, and which susynth's messages repeat |
| build.sh:29 | "about": "The effects ported from Sonic Pi's: reverb, echo, distortion, the filters and the rest." | wording | shown by susynth modules; true of this module, and says where the effects come from |
| cmd/susynth-sonicpi-fx/main.go:17 | susynth-sonicpi-fx: the effects helper of susynth's Sonic Pi module. It is started by susynth; there is nothing to run … | wording | said only to someone who runs the helper by hand |
| cmd/susynth-sonicpi-fx/main.go:21 | susynth-sonicpi-fx: (an error) | wording | the helper's name before its errors; susynth shows a helper's last words when it stops |
| build.sh:16 | susynth-sonicpi-fx-linux-amd64 | wording | the helper file's name, seen in the module's folder and in susynth modules check |
| .github/workflows/release.yml:25 | sonicpi-VERSION.tar.gz | wording | the download's name, when there is a release |
| README.md:1-81 | the README: 13 lines say Sonic Pi or sonicpi | wording | what the module is, how to add it (susynth modules add sonicpi), its licence. All true of this module |
| README.md:33 | susynth modules check sonicpi      # lists its 40 effects | typed | sonicpi, typed |

The module's Go source says Sonic Pi in 9 comments, which no person who plays is shown. It has no message of its own about an effect or an option: an effect it cannot make is simply not made, and susynth says what there is to say.

## 3. susynth's own words

susynth at `81ad0ee`.

### internal/glicol/catalog.go: the Sounds page's effects

Each entry is both kinds. Its name and its example are **typed**. Its group, "Built-in effects", and its description are **wording**: they are written in susynth, for the effect as this module makes it, and are the same whichever module brings an effect of that name. Whether the page hides an entry that no added module brings, I did not establish.

| Line | Name | The description | The example's comment |
|---|---|---|---|
| 56 | `reverb` | a room around the sound: room size, damp, and mix | `// keys through reverb room 0.8 mix 0.5` |
| 57 | `echo` | repeats: phase (beats between them), decay, mix | `// lead through echo phase 0.375 decay 4 mix 0.4` |
| 58 | `ping_pong` | an echo that goes left and right: phase, feedback | `// pluck through ping_pong phase 0.25 feedback 0.6` |
| 59 | `distortion` | grit: distort, 0 to 1 | `// bass through distortion distort 0.8` |
| 60 | `bitcrusher` | fewer bits and a lower sample rate: bits, sample_rate | `// beat through bitcrusher bits 6 sample_rate 8000` |
| 61 | `flanger` | a sweeping comb: phase, depth, feedback | `// pad through flanger phase 4 depth 5` |
| 62 | `filter` | a low cut and a high cut for any sound, after its other effects too: low_cut and high_cut in Hz, res from 0 t… | `// bass through filter low_cut 40 high_cut 400 res 0.3` |
| 63 | `pan` | where a chain sits, whatever plays it: pan from -1 (left) to 1 (right) | `// keys through pan pan -0.4` |
| 64 | `wobble` | a filter that opens and closes in time: phase, cutoff_min and cutoff_max in Hz | `// bass through wobble phase 0.5 cutoff_min 200 cutoff_max 2000` |
| 65 | `slicer` | chops the sound on and off in time: phase, wave | `// pad through slicer phase 0.25` |
| 66 | `tremolo` | the level rising and falling: phase, depth | `// organ through tremolo phase 0.5 depth 0.8` |
| 67 | `compressor` | evens the level out: threshold, slope_above, clamp_time, relax_time; sidechain CHAIN listens to another chain | `// pad through compressor sidechain kick threshold 0.02 slope_above 0.1` |
| 68 | `ring_mod` | a metallic tone: freq in Hz | `// bell through ring_mod freq 600` |
| 69 | `krush` | a squashed, filtered drive: gain, cutoff in Hz | `// beat through krush gain 5 cutoff 2000` |
| 70 | `octaver` | adds octaves below the sound | `// lead through octaver` |
| 71 | `gverb` | a large hall: room size in metres, release (beats), damp | `// pad through gverb room 20 release 3 mix 0.4` |
| 72 | `bpf` | keeps a band around centre (Hz); res narrows it | `// noise through bpf centre 1200 res 0.8` |
| 73 | `band_eq` | turns a band up or down: freq in Hz, db, res | `// pad through band_eq freq 800 db 6` |
| 74 | `eq` | five bands: low_shelf, low, mid, high, high_shelf (-1 to 1), each at its _freq in Hz | `// mix through eq low 0.4 mid -0.3 mid_freq 1000` |
| 75 | `panslicer` | chops the sound from side to side in time: phase | `// keys through panslicer phase 0.25` |
| 76 | `tanh` | soft, warm clipping: krunch | `// bass through tanh krunch 8` |
| 77 | `vowel` | a voice's formants on any sound: vowel_sound 1 to 5 (a e i o u), voice 0 to 4 (soprano, alto, counter-tenor, … | `// pad through vowel vowel_sound 3` |
| 78 | `whammy` | a rough, quick pitch shifter: transpose in semitones | `// lead through whammy transpose 12` |
| 79 | `autotuner` | pulls the pitch to note (a MIDI note, as in a seq) | `// voice through autotuner note 60` |
| 80 | `normaliser` | brings the sound to level (0 to 1) | `// quiet through normaliser level 0.5` |
| 81 | `pitch_shift` | moves the pitch: pitch in semitones | `// voice through pitch_shift pitch 7` |
| 82 | `bus` | an effect chains share, on a track of its own: // bus NAME EFFECT [options], or // bus NAME through PLUG-IN | `// bus space reverb room 0.9` |
| 83 | `sends` | // CHAIN sends LEVEL to BUS: a share of the chain's sound, as its fader leaves it, goes to the bus | `// bus hall reverb room 1` |

### AGENTS.md

| Line | The words | Kind | Which |
|---|---|---|---|
| 44 | reverb') are the Sonic Pi module's, in 'CurtisD4q/susynth-sonicpi-module', and run in that module's | wording | says whose the effects are |

### LICENSES.md

| Line | The words | Kind | Which |
|---|---|---|---|
| 22 | Sonic Pi's and whose filters follow SuperCollider's, were here under GPL-3.0. They are now | wording | where the effects went, and under which licence: true of this module |
| 23 | in the Sonic Pi module, in a repository of its own | wording | the same |
| 39 | singer is made with: the figures Sonic Pi's vowel effect uses (Sonic Pi is under the MIT | another matter | the singer's vowel figures, which are Sonic Pi's |

### README.md

| Line | The words | Kind | Which |
|---|---|---|---|
| 10 | [susynth-sonicpi](https://github.com/CurtisD4q/susynth-sonicpi), the same kind of instrument | another matter | susynth-sonicpi, the other program |
| 11 | for Sonic Pi's language, has: a **mixing desk** with a | another matter | susynth-sonicpi, the other program |
| 40 | through reverb'): those come with the **Glicol module** and the **Sonic Pi module**, and a set | wording | says whose the effects are |
| 110 | and OSC, as in susynth-sonicpi. | another matter | susynth-sonicpi, the other program |
| 170 | susynth installs beside susynth-sonicpi without touching it: its own name, helper, | another matter | susynth-sonicpi, the other program |
| 185 | \| Effects (reverb, echo, the filters…) \| To play a set that uses them ('// keys through reverb') \| The Sonic Pi module. Linux … | wording | says whose the effects are |
| 224 | \| an effect in a comment line, '// keys through reverb', or a bus on one \| the [Sonic Pi module](https://github.com/CurtisD4q/s… | wording | says whose the effects are; reverb is typed |
| 235 | **The Sonic Pi module** is a program, and for now you build it: it has no ready-built | wording | how to build the module |
| 243 | susynth modules add dist/sonicpi | wording | sonicpi, typed in susynth modules add |
| 253 | susynth modules                  # glicol and sonicpi, each with its files checked | wording | sonicpi |
| 254 | susynth modules check sonicpi    # its 40 effects, by name | wording | sonicpi, "its 40 effects" |
| 838 | reverb') are the Sonic Pi module's: see [effects from the Sonic Pi | wording | says whose the effects are |
| 1310 | ### Effects from the Sonic Pi module | wording | the heading names the module (it was "Built-in effects" until #100) |
| 1312 | Effects that Glicol has no node for come from the **Sonic Pi module** (*Modules*, below): | wording | says whose the effects are |
| 1334 | through lpf') is told which node to use. The effects' sound was ported from Sonic Pi's. | wording | "ported from Sonic Pi's" |
| 1343 | // bus space reverb room 0.9                 a bus on a module's effect | typed | reverb, room |
| 1435 | an echo or 'plate' inside a chain is cut there. The Sonic Pi module's effects ('// keys through | wording | says whose the effects are |
| 2383 | The effects are not built in either: they are the Sonic Pi | wording | says whose the effects are |
| 2865 | * **From susynth-sonicpi, not here:** Ruby's helpers ('define', 'in_thread'); chords and | another matter | susynth-sonicpi, the other program |
| 2890 | the effects, for the Sonic Pi module, which is under GPL-3.0 and is a program of its own; | wording | licence |

### cmd/susynth/guide.go

| Line | The words | Kind | Which |
|---|---|---|---|
| 91 | {//} bass through filter high_cut 400     a cut after everything else, on any {part} | typed | filter, high_cut: the effect and its option, in an example to copy |
| 96 | {//} lead through ZamDelay                an effect plug-in, or a built-in one (reverb, echo...) | wording | "a built-in one (reverb, echo...)": no effect is built in; reverb and echo are there only when a module brings them |

### cmd/susynth/mixing.txt

| Line | The words | Kind | Which |
|---|---|---|---|
| 18 | // keys through eq mid -0.2 mid_freq 1000 | typed | eq, mid, mid_freq |
| 25 | // keys through filter low_cut 120            for all but the kick and the bass | typed | filter, low_cut |
| 26 | // keys through eq mid -0.2 mid_freq 300      then a little out of the chords and pads | typed | eq, mid, mid_freq |
| 31 | // kick through compressor threshold 0.2 slope_above 0.25 clamp_time 0.02 relax_time 0.08 | typed | compressor, threshold, slope_above, clamp_time, relax_time |

### cmd/susynth/susynth.1

| Line | The words | Kind | Which |
|---|---|---|---|
| 222 | susynth itself holds no effects and no samples: the effects are the Sonic Pi module's and | wording | says whose the effects are |
| 582 | Effects Glicol has no node for come from the Sonic Pi module (times in beats, | wording | says whose the effects are |
| 585 | .B "// keys through reverb room 0.8 mix 0.5" | typed | reverb, room, mix |
| 587 | numbers (times in beats). The effects are the Sonic Pi module's: a set that asks for one when | wording | says whose the effects are |
| 590 | .B "// bus space reverb room 0.9" | typed | reverb, room |
| 604 | After a compressor (the Sonic Pi module's, a bus's, or a CLAP plug-in with a sidechain | wording | "a compressor (the Sonic Pi module's, …)" |
| 1075 | Sonic Pi and other Link programs on the network, and the first run waits for the | another matter | Sonic Pi as a program that keeps time by Link |

### docs/modules.md

| Line | The words | Kind | Which |
|---|---|---|---|
| 272 | The Sonic Pi module is the one effects module there is; its 'build.sh' builds the helper for | wording | "the one effects module there is" |
| 302 | 'sonicpi'). | wording | sonicpi as the example of a module's name |
| 366 | modules by name ('glicol', 'sonicpi'), only so that it can say which to add when a set | wording | says that susynth knows glicol and sonicpi by name, and why |

### docs/release-notes-next.md

| Line | The words | Kind | Which |
|---|---|---|---|
| 74 | \| one of the 40 effects named in a comment line, '// keys through reverb', or a bus on one \| the Sonic Pi module \| inside the … | wording | says whose the effects are |
| 82 | set.glicol: this susynth has no modules added, and effects and samples come from modules: add glicol (the language of .glicol set… | wording | the message of missing.go, quoted |
| 84 | set.glicol:3: reverb is not found: it is an effect the sonicpi module brings, and that module is not added (susynth modules add; … | wording | the message of missing.go, quoted |
| 94 | **Add the Sonic Pi module.** For now you build it, with Go 1.26 or newer and the internet: | wording | how to add the module |
| 100 | susynth modules add dist/sonicpi | wording | sonicpi, typed |
| 106 | susynth modules                  # glicol and sonicpi, each checked | wording | sonicpi |
| 107 | susynth modules check sonicpi    # its 40 effects, by name | wording | sonicpi |
| 113 | **What to know before you add the Sonic Pi module:** | wording | what to know about the module |
| 135 | are now in the Sonic Pi module, which is GPL-3.0 and a program of its own. | wording | where the effects went |
| 143 | - **Effects work on Linux only.** The Sonic Pi module has a helper program for Linux | wording | Linux only |
| 146 | - **The Sonic Pi module has no ready-built download.** Having effects needs Go, to build | wording | no download yet |

### internal/engine/fxopts.go

| Line | The words | Kind | Which |
|---|---|---|---|
| 24 | if name, _, _ := strings.Cut(name, "\x1f"); name == "pitch_shift" && e.offline.Load() { | typed | pitch_shift, by name, was given its high quality in a render: not shown, but the name was fixed in the program. Gone since 28 December 2026 |

### internal/glicol/fromplan.go

| Line | The words | Kind | Which |
|---|---|---|---|
| 304 | w.say("%s through distortion distort %s", name, num(d/100)) | typed | the program types it for the person, from a plan's drive: distortion, distort |
| 308 | l := name + " through filter" | typed | from a plan's cuts: filter, low_cut, high_cut, res |
| 321 | w.say("%s through echo phase %s decay %s mix %s", name, num(t), num(6*t), num(e/100)) | typed | from a plan's echo: echo, phase, decay, mix |
| 324 | w.say("%s through pan pan %s", name, num(v/100)) | typed | from a plan's pan: pan, pan |
| 360 | w.say("bus %s reverb room %s", n, num(size/100)) | typed | from a plan's reverb: reverb, room |

### internal/glicol/help.go

| Line | The words | Kind | Which |
|---|---|---|---|
| 30 | {Name: "// keys through reverb room 0.8", Desc: "the chain's sound goes through one of the effects a module brings (the Sounds pa… | typed | reverb, room, in the entry's name. Since #106 the description says "one of the effects a module brings"; its "times in beats, frequencies in Hz" is true of the option names this module uses |
| 31 | {Name: "// bus space reverb room 0.9", Desc: "a bus: an effect chains share, on a track of its own (// bus hall through NAME for … | typed | // bus space reverb room 0.9 in the entry's name |

### internal/glicol/mixing.go

| Line | The words | Kind | Which |
|---|---|---|---|
| 117 | out = append(out, Mistake{b.Line, "bus " + b.Name + ": " + b.FX + " is Glicol's own node, not an effect a bus can be: put >> " + … | wording | "is Glicol's own node, not an effect a bus can be": said of lpf, hpf, level, mono and their kin by a fixed table of Sonic Pi names, whatever a module brings |
| 131 | out = append(out, Mistake{sd.Line, sd.Part + " sends to " + sd.Bus + ", but no bus is called that: // bus " + sd.Bus + " reverb m… | typed | "// bus NAME reverb makes one": advises reverb by name, which is there only if a module brings it |

### internal/glicol/words.go

| Line | The words | Kind | Which |
|---|---|---|---|
| 151 | return "That is Sonic Pi; a Glicol chain is a name, a colon and nodes joined by >>" | another matter | said to someone who has written Sonic Pi code in a Glicol set |

### internal/live/missing.go

| Line | The words | Kind | Which |
|---|---|---|---|
| 51 | out = append(out, lang.Mistake{Line: line, Text: name + " is not found: it is an effect the " + k.Name + | wording | "it is an effect the sonicpi module brings, and that module's effects are not here": the module is looked up in a fixed table (internal/modules/known.go), so another module that brings the effect is never the one named |
| 54 | out = append(out, lang.Mistake{Line: line, Text: name + " is not found: it is an effect the " + k.Name + | wording | the same, for a module that is not added |
| 100 | out = append([]lang.Mistake{{Text: "this susynth has no modules added, and effects and samples come from modules: add " + | wording | names the known modules to add, sonicpi among them |

### internal/live/samples.go

| Line | The words | Kind | Which |
|---|---|---|---|
| 82 | msg += " · \\" + name + " is one of Sonic Pi's samples, which susynth does not carry: put the file in your samples folder to play… | another matter | Sonic Pi's samples, not its effects |

### internal/modules/known.go

| Line | The words | Kind | Which |
|---|---|---|---|
| 30 | Name: "sonicpi", Kind: KindEffects, | wording | "sonicpi", the module's name as a person types it in susynth modules add |
| 31 | Effects: []string{"autotuner", "band_eq", "bitcrusher", "bpf", "compressor", "distortion", "echo", "eq", "filter", "flanger", "gv… | wording | the 40 names, fixed in the program as sonicpi's: this table is what makes missing.go name that module |
| 32 | Source:  "https://github.com/CurtisD4q/susynth-sonicpi-module", | wording | where to get it |

### internal/ui/pages.go

| Line | The words | Kind | Which |
|---|---|---|---|
| 278 | {"Built-in effects", "the effects the modules you have added bring, put on a {part} by a comment: {//} {PART} through EFFECT opti… | wording | the heading "Built-in effects" on the Sounds page; the text under it already says "the effects the modules you have added bring" |
| 685 | {head: true, text: "PLAYING WITH OTHERS  (Link: Ableton Live, Bitwig, Sonic Pi, phone apps)"}, | another matter | Link |

### internal/ui/settings.go

| Line | The words | Kind | Which |
|---|---|---|---|
| 82 | setLink:        {"Link", "keep time with Ableton Live, Bitwig, Sonic Pi and other Link programs on your network: {Lang} plays at … | another matter | Link |

### kit/README.md

| Line | The words | Kind | Which |
|---|---|---|---|
| 50 | \| 'lang.FXNamer' \| the built-in effects a set may name \| | wording | "the built-in effects a set may name" |

### The tests' helpers

internal/fxtest/fxtest.go (lines 58, 62, 63, 67, 93, 96, 144, 154) and internal/modtest/modtest.go (lines 36, 37) name the Sonic Pi module and its repository. They are said to whoever runs susynth's tests, not to a person who plays: the tests fetch and build that module to have effects to test with. Another matter, but it is a place where susynth is tied to this one module.

## What knows the names without saying them

Not asked for, and not in the counts, but it is where a second effects module would meet trouble first. These are in the program's behaviour, not its words:

- internal/modules/known.go: the 40 names as sonicpi's. A set that names one with no module added is refused with a message that names sonicpi.
- internal/glicol/mixing.go: `glicolHas` (lpf, rlpf, nlpf, nrlpf, hpf, rhpf, nhpf, nrhpf, level, mono are refused in a comment, and a Glicol node is offered) and `notEffects` (record, sound_out, sound_out_stereo, scope_out, nbpf, rbpf, nrbpf, ixi_techno cannot be named).
- internal/engine/fxopts.go: options called phase, decay, max_phase, attack or release are taken as beats and made seconds, for any effect of any module. (Until 28 December 2026 pitch_shift, by name, was given `quality 1` in a render too. That is gone: a render has what is heard live.)
- The module itself: which options are frequencies in Hz (`FXHzOptions`), and that reverb's mix is 0.4 unless a set says.
- internal/glicol/fromplan.go and kit/plan: a plan's own words (drive, low cut, echo, pan, reverb, room) are susynth's, but they are written into a set as Sonic Pi's effects and options, as listed above.

## How it was made, and what that misses

- A program read every text in quotes in susynth's Go source (not tests, not vendor, not Glicol's own source) and kept those that say Sonic Pi, or name one of the 40 effects. That gave 16 and 520. The 520 were cut down by rule to those about effects (after `through`, after a bus, beside the word effect, or a name only an effect has), and then read. Most of what was dropped is Glicol's own lpf, hpf, pan and reverb nodes in Glicol code, the master mixer's hpf, lpf and mono, and the plug-in pages' words for kinds of plug-in. A place dropped by the rule and not read could be missing.
- The text files (the man page, mixing.txt, agents.txt, start.txt, the plan's format and words, README.md, docs, AGENTS.md, LICENSES.md) were searched for Sonic Pi, for `through` or a bus followed by one of the names, and for "built-in effect". A line that names an effect in running prose with none of those is not found.
- Option names were not searched for on their own. Words such as room, mix, phase, level and pan are everywhere and mean other things. So an option named in prose, away from an example line, is not in the list.
- "built-in effects" in the program's comments (about 30 places in internal/engine, internal/glicol and kit/songmodel) is not listed: a person who plays is not shown them. kit/README.md:52 is, because a module's author reads it.
- Words put together while the program runs are seen only in their pieces.
- The options comparison read Sonic Pi's Ruby by pattern, and the module's options by asking each effect for its defaults. Three effects (echo, reverb, ping_pong) are built another way and did not answer.
- I did not check any line by playing a set. Whether a second module that brought `reverb` would in fact be shown catalog.go's description was read from the code, not tried: there is no second effects module to try it with, apart from my scratch one, which brought other names.
