# Where susynth still speaks Glicol

**747 places in 85 files**, on `main` at `9500679` (24 December 2026): 614 are a word, 101 a fact, 32 the program's own.

A list only. Nothing in the program was changed to make it.

## What is counted

Every place outside `internal/glicol*`, `glicol/`, tests and comments in the code where the program holds, in text it can show a person, one of: "chain", "seq", "node", "Glicol", `//` or `.glicol`. A place is one line of one text. Each has one of three kinds:

- **a word**: another language would say it differently (its name, its word for a part, its word for where notes are written, its comment mark, the ending of its files);
- **a fact**: true of Glicol only (its engine, its samples, its synth, its nodes, glicol.org, a line of its code);
- **the program's own**: a file ending, an address or a name susynth itself owns (`.glicolpack`, `/glicol/…`, the Glicol module's name).

| | Places | A word | A fact | The program's own |
| --- | ---: | ---: | ---: | ---: |
| The commands | 207 | 182 | 22 | 3 |
| The editor | 201 | 165 | 31 | 5 |
| The rest of the program | 65 | 40 | 11 | 14 |
| Text the program prints or installs | 274 | 227 | 37 | 10 |

## How it was made, and what that misses

A small program read every Go file with Go's own parser and took each text in quotes that has one of the words; the text files the program prints (`agents.txt`, `mixing.txt`, `start.txt`, the plan's format and words) and the man page were searched line by line. A rule gave each place a kind, and the whole list was then read and the kinds corrected by hand.

What it cannot see:

- **Text put together while the program runs.** A line made of a language's own word and the program's is not here unless one of its pieces holds a word above. Since #85 the help page is made that way, so it is mostly absent, as it should be.
- **Whether a text reaches a person.** A text in quotes may be a key the program looks things up by. Short ones that are plainly keys were left in when a person types or reads them (a flag's name, a page's name).
- **Words for the same things that are not in the list**: "synth" for Glicol's own, `~` before a part that is not heard, `>>`, `sp`, `\\name` for a sample, "mul". They are Glicol's too and were not searched for.
- **Glicol sets the program holds as files** (templates, starter sets, presets, examples): they are sets, not speech, and are not listed.
- **README.md, AGENTS.md and the docs**: not the program speaking.

Found by the search and left out, since no person is told them: 15 a web address or device path; 9 test support; 4 a pattern the program matches text with; 1 SFZ's own comment mark; 1 a line of shell.

The line numbers are those of `9500679`; a later change moves them. Two pull requests open at that commit will take places out of this list when they merge: #90 (the Sounds page's groups, `internal/ui/pages.go` 269 to 282) and #91 (the man page).

## The commands

### `cmd/susynth/main.go` (62: 48 a word, 13 a fact, 1 the program's own)

| Line | The words | Kind | Which |
| ---: | --- | --- | --- |
| 44 | `susynth — live-code music in your terminal, in Glicol` | a word | the language's name |
| 47 | `susynth [flags] [set.glicol]       open the live editor` | a word | the ending of the language's files |
| 48 | `susynth render [flags] set.glicol  render a set to a WAV file, no sound device needed` | a word | the ending of the language's files |
| 49 | `susynth check [-listen] [-json] [-strict] set.glicol...` | a word | the ending of the language's files |
| 50 | `report what Glicol would refuse; with several sets` | a word | the language's name |
| 52 | `susynth midi [flags] set.glicol    write the notes a set's seqs play to a MIDI file` | a word | the ending of the language's files; its word for where notes are written |
| 53 | `susynth midi -json [set.glicol]    the controllers, and what MIDI does in the set, as JSON` | a word | the ending of the language's files |
| 54 | `susynth bench [-cold] set.glicol   time Glicol's side of a set, with no sound: starting,` | a word | the language's name; the ending of its files |
| 56 | `susynth bench -chains              how many chains Glicol plays at once on this computer` | a word | the language's name; its word for a part |
| 57 | `susynth events [flags] set.glicol  print what a set does as it plays, with no sound: each` | a word | the ending of the language's files |
| 58 | `note and where it lights, chains, sections, the log` | a word | its word for a part |
| 59 | `susynth soak [flags] set.glicol    play a set live for a while and report how safely:` | a word | the ending of the language's files |
| 68 | `numbers in the code (/glicol/amp 0.2); -port N for another port` | the program's own | the OSC address /glicol |
| 74 | `may end in .glicol or .score` | a word | the ending of the language's files |
| 75 | `susynth export -o OUT set.glicol   a set or a score file as OUT.mid, or as OUT.score: a song as` | a word | the ending of the language's files |
| 84 | `susynth web [-o FILE] set.glicol   the set as glicol.org plays it: its tempo and its voices` | a fact | glicol.org |
| 85 | `in Glicol's own words, and what is heard only here` | a fact | Glicol's engine, samples, own sound or version |
| 86 | `susynth convert set.glicol         write the set's sound file (set.sound: its mix and plug-in` | a word | the ending of the language's files |
| 88 | `song's wiring (its // midi lines, and MIDI learn's knobs)` | a word | its comment mark |
| 96 | `susynth balance [-w] set.glicol    set each chain's level for its job (kick, bass, pad...), from` | a word | the ending of the language's files; its word for a part |
| 97 | `its name; -w writes the // NAME level lines into the set` | a word | its comment mark |
| 98 | `susynth chords [flags] "Am F C G"  print chains that play chords, a bar each (-plays "sfz piano",` | a word | its word for a part |
| 100 | `susynth vary [-w] set.glicol       write each // NAME every N: line into its chain: a seq of N` | a word | the ending of the language's files; its word for a part; its word for where notes are written; its comment mark |
| 111 | `OUT.glicol (song.glicol if not said); -over keeps the one there` | a word | the ending of the language's files |
| 112 | `as song.1.glicol, and -json says what was made; -part NAME writes` | a word | the ending of the language's files |
| 114 | `susynth hear [-json] set.glicol    listen to a set for whoever cannot: how full each section is and` | a word | the ending of the language's files |
| 141 | `susynth warm                       compile Glicol's engine now, so the first launch starts` | a fact | Glicol's engine, samples, own sound or version |
| 144 | `window (code, tracks, roll, mixer, log, midi, chain, song,` | a word | its word for a part |
| 162 | `-chains      no set: play copies of one chain, more each time, and say how many play at` | a word | its word for a part |
| 164 | `-chain C     with -chains, the chain to copy, N in its name: 'cN: sin 220 >> mul 0.01'` | a fact | a line of Glicol code |
| 165 | `-cores N     with -chains, how many cores Glicol plays them on (1; 0: as a set is played here)` | a word | the language's name; its word for a part |
| 184 | `without it, to what the set's // master comment says, if it has one` | a word | its comment mark |
| 185 | `-stems       also write one WAV per chain (set-name.CHAIN.wav), lined up with the full mix` | a word | its word for a part |
| 190 | `-raw         Glicol's own sound, straight from its engine: no mixer, and no limiter, so` | a fact | Glicol's engine, samples, own sound or version |
| 195 | `The code runs in Glicol's own engine (Glicol 0.13.4, compiled to WebAssembly;` | a fact | Glicol's engine, samples, own sound or version |
| 196 | `a set with the line // glicol: 0.13.5 is played by that release's instead)` | a fact | Glicol's engine, samples, own sound or version |
| 199 | `A set's tempo is 120 unless it says otherwise in a comment: // bpm 140` | a word | its comment mark |
| 317 | `Glicol's own samples, played with no folder (%d): sp \NAME` | a fact | a line of Glicol code |
| 325 | `names that Glicol's samples lack, each playing the sample it means (a bank of the same name plays instead):` | a fact | Glicol's engine, samples, own sound or version |
| 433 | `starting Glicol (the first run compiles it, which takes a moment)…` | a word | the language's name |
| 461 | `*.glicol` | a word | the ending of the language's files |
| 469 | `susynth check: no .glicol files in` | a word | the ending of the language's files |
| 564 | `; until then Glicol's own sound plays` | a fact | Glicol's engine, samples, own sound or version |
| 570 | `Glicol takes it, but it is silent for %g seconds` | a word | the language's name |
| 606 | `%s: note: %s; until then Glicol's own sound plays` | a fact | Glicol's engine, samples, own sound or version |
| 610 | `%s: Glicol takes it, but it is silent for %g seconds` | a word | the language's name |
| 615 | `ok: %d chain(s) heard` | a word | its word for a part |
| 617 | `%s: ok, %d chain(s) heard` | a word | its word for a part |
| 641 | `also write one WAV per chain` | a word | its word for a part |
| 643 | `Glicol's own sound, with no mixer` | a fact | Glicol's engine, samples, own sound or version |
| 644 | `the loudness to master to, in LUFS, or off (default: as the set's // master says)` | a word | its comment mark |
| 794 | `susynth: nothing to export: no seq plays a synth, a drum or a drum sample` | a word | its word for where notes are written |
| 926 | `susynth: starting Glicol:` | a word | the language's name |
| 1087 | `susynth view: which page? tracks, roll, mixer, log, midi, chain, song or samples` | a word | its word for a part |
| 1116 | `susynth: plug-ins cannot run here, so Glicol's own sound plays:` | a fact | Glicol's engine, samples, own sound or version |
| 1182 | `It is an effect: a comment such as // lead through %s puts a chain's sound through it` | a word | its word for a part; its comment mark |
| 1184 | `A comment such as // lead plays %s plays a chain's notes on it` | a word | its word for a part; its comment mark |
| 1191 | `%d presets. Load one with // lead plays %s preset NAME (part of a name will do)` | a word | its comment mark |
| 1196 | `It lists no presets. // lead plays %s preset FILE loads a preset file, if it can read one;` | a word | its comment mark |
| 1219 | `susynth plugins "name" lists a plug-in's controls; // lead plays NAME plays one from a chain` | a word | its word for a part; its comment mark |
| 1243 | `// keys plays sfz piano                    then a chain called keys plays it, from code` | a word | its word for a part; its comment mark |
| 1299 | `installed %s: // keys plays sfz %s   (%s; %s)` | a word | its comment mark |

### `cmd/susynth/guide.go` (59: 56 a word, 3 a fact)

| Line | The words | Kind | Which |
| ---: | --- | --- | --- |
| 51 | `susynth compose song.plan        the set it says, balanced: song.glicol` | a word | the ending of the language's files |
| 54 | `susynth hear song.glicol         what it sounds like, in facts: clashes, crowding, loops` | a word | the ending of the language's files |
| 59 | `1. Write the set: comments at the top say the song, chains below make the sound.` | a word | its word for a part |
| 60 | `2. susynth check song.glicol          every mistake, with its line` | a word | the ending of the language's files |
| 61 | `3. susynth balance -w song.glicol     each chain to the level of its job` | a word | the ending of the language's files; its word for a part |
| 62 | `4. susynth render -levels song.glicol how loud each track is in each section` | a word | the ending of the language's files |
| 63 | `5. susynth render -o song.wav song.glicol` | a word | the ending of the language's files |
| 68 | `// title Night Bus` | a word | its comment mark |
| 69 | `// bpm 116` | a word | its comment mark |
| 70 | `// master -14 lufs                      the loudness a render is brought to` | a word | its comment mark |
| 71 | `// section intro 4 bars: kick hat       who plays in each part of the song` | a word | its comment mark |
| 72 | `// section main 8 bars: all` | a word | its comment mark |
| 73 | `// intro level -6 dB                    a section's level, against the rest` | a word | its comment mark |
| 74 | `// bass plays Nekobi                    an instrument plug-in plays the chain's notes` | a word | its word for a part; its comment mark |
| 75 | `// set "Nekobi" "Cutoff" 30             one of its controls` | a word | its comment mark |
| 76 | `// lfo "Nekobi" "Cutoff" sine 4 beats depth 0.4   and it swings, a cycle in 4 beats, over 0.4 of its range` | a word | its comment mark |
| 77 | `// time 3/4                            bars of three beats; 4/4 if it does not say` | a word | its comment mark |
| 78 | `// chords Gm Eb Cm D                   the song's chords, a bar each; // chorus chords Bb F is a section's` | a word | its comment mark |
| 79 | `// bass follows roots                  its rhythm on the roots; pad follows chords, lead follows tones` | a word | its comment mark |
| 80 | `// keys arp up 16ths                   the chord a note at a time; // pad strum 20ms spreads it` | a word | its comment mark |
| 81 | `// fit \take to 16ths                  a recording's hits moved to the beat (at 60%, part of the way)` | a word | its comment mark |
| 82 | `// chop plays slices of \take         a note for each of its hits, from 60 up (8 slices of: equal ones)` | a word | its comment mark |
| 83 | `// bass slide 0.1                     notes glide from the one before; notes 2 5, bars 3 to 4, in chorus` | a word | its comment mark |
| 84 | `// drummer drill, busy 0.6, fill every 8   a part for each chain named kick, snare, hat...` | a word | its word for a part; its comment mark |
| 85 | `// pattern hook: 67 _ 70 _             notes with a name` | a word | its comment mark |
| 86 | `// lead in chorus: hook, up 12, double speed   what a chain plays in a section` | a word | its word for a part; its comment mark |
| 87 | `// hat in chorus: from bar 5, stop 2 beats early   when it comes in there, and stops` | a word | its comment mark |
| 88 | `// keys1 keys2 keys3 plays sfz piano    a sampled instrument; one line can name several chains` | a word | its word for a part; its comment mark |
| 89 | `// hook plays voice ah oh ee           the built-in singer: a vowel a note, in turn` | a word | its comment mark |
| 90 | `// sub plays tone sine                  a sine, a bell (tone bell decay 1200), noise...` | a word | its comment mark |
| 91 | `// bass through filter high_cut 400     a cut after everything else, on any chain` | a word | its word for a part; its comment mark |
| 92 | `// pad plays voice choir oo             four singers; soprano alto tenor bass, or by pitch` | a word | its comment mark |
| 93 | `(susynth web set.glicol writes voices for glicol.org)` | a fact | glicol.org |
| 94 | `// lead plays Surge XT preset Brass     a plug-in's own preset, by part of its name` | a word | its comment mark |
| 95 | `// keys plays vst3:Dexed preset E.PIANO  a VST3 synth's own sounds are presets too` | a word | its comment mark |
| 96 | `// lead through ZamDelay                an effect plug-in, or a built-in one (reverb, echo...)` | a word | its comment mark |
| 97 | `// bus hall through Dragonfly Hall Reverb` | a word | its comment mark |
| 98 | `// keys1 keys2 keys3 sends 0.3 to hall` | a word | its comment mark |
| 99 | `// bass ducks under kick 0.5` | a word | its comment mark |
| 100 | `// bass level 0.8                       a chain's fader, 0 to 1.5` | a word | its word for a part; its comment mark |
| 101 | `// move 16 filter bass 1200 over 4      a change at a beat, over some beats` | a word | its comment mark |
| 102 | `// lead vel 100 60 80                   each note's level; lead len 2 its length, in steps` | a word | its comment mark |
| 112 | `chains for chords, ready to paste` | a word | its word for a part |
| 115 | `balance reads a chain's job from its name and sets its level to where that job` | a word | its word for a part |
| 118 | `bass -18   sub -22     acid -21   drums or kit (a whole kit on one chain) -21` | a word | its word for a part |
| 123 | `A chain with any other name is left as it is.` | a word | its word for a part |
| 126 | `- A mul at the end of a chain does nothing to an instrument plug-in's level: use` | a word | its word for a part |
| 127 | `// NAME gain +6 dB (from -24 to +24), // NAME level, or the plug-in's own volume.` | a word | its comment mark |
| 128 | `- Nekobi starts at Volume 75: // set "Nekobi" "Volume" 100 is 3 dB more, and with` | a word | its comment mark |
| 130 | `- A fader stops at 1.5. If a part is still too quiet, // NAME gain lifts it by up` | a word | its comment mark |
| 132 | `- Each name is one copy of a plug-in: a second chain that names Kars plays` | a word | its word for a part |
| 133 | `Glicol's synth. Name another copy Kars#2 (its own sound and controls), or name` | a fact | Glicol's engine, samples, own sound or version |
| 134 | `several chains on one line (// c1 c2 c3 plays Kars), which gives each its own copy;` | a word | its word for a part; its comment mark |
| 135 | `// set "Kars" then sets them all. Copies are cheap: 8 of Kars render in about the` | a word | its comment mark |
| 137 | `plays as many chains as name it.` | a word | its word for a part |
| 139 | `bar: // bass every 4: 36 _ 48 _ (as many steps as its own bar), then` | a word | its comment mark |
| 140 | `susynth vary -w song.glicol writes it into the chain as plain Glicol.` | a fact | Glicol's engine, samples, own sound or version |
| 157 | `- A comment that begins with a chain's name and then plays or through is an` | a word | its word for a part |
| 165 | `susynth -no-recovery -sink none song.glicol     in tmux; no sound device needed` | a word | the ending of the language's files |

### `cmd/susynth/mcp.go` (16: 16 a word)

| Line | The words | Kind | Which |
| ---: | --- | --- | --- |
| 27 | `A song is NAME.plan, what it is meant to be, and NAME.glicol, the code; they grow together.` | a word | the ending of the language's files |
| 145 | `the set, in the songs folder: night.glicol` | a word | the ending of the language's files |
| 175 | `.glicol` | a word | the ending of the language's files |
| 175 | `.glicol` | a word | the ending of the language's files |
| 230 | `night.plan or night.glicol` | a word | the ending of the language's files |
| 232 | `.glicol` | a word | the ending of the language's files |
| 246 | `night.plan or night.glicol` | a word | the ending of the language's files |
| 251 | `night.plan or night.glicol` | a word | the ending of the language's files |
| 268 | `.glicol` | a word | the ending of the language's files |
| 269 | `.glicol` | a word | the ending of the language's files |
| 280 | `.glicol` | a word | the ending of the language's files |
| 291 | `.glicol` | a word | the ending of the language's files |
| 306 | `.glicol` | a word | the ending of the language's files |
| 324 | `.glicol` | a word | the ending of the language's files |
| 344 | `.glicol` | a word | the ending of the language's files |
| 366 | `.glicol` | a word | the ending of the language's files |

### `cmd/susynth/compose.go` (9: 9 a word)

| Line | The words | Kind | Which |
| ---: | --- | --- | --- |
| 45 | `the set to write (default: the plan's name, .glicol)` | a word | the ending of the language's files |
| 46 | `write it though one is there, which is kept beside it as NAME.1.glicol` | a word | the ending of the language's files |
| 51 | `usage: susynth compose [-part NAME] [-o OUT.glicol] [-over] [-json] song.plan` | a word | the ending of the language's files |
| 65 | `.glicol` | a word | the ending of the language's files |
| 67 | `.glicol` | a word | the ending of the language's files |
| 68 | `%s: a set's name ends in .glicol` | a word | the ending of the language's files |
| 169 | `// %s gain +%g dB` | a word | its comment mark |
| 174 | `// %s level %s` | a word | its comment mark |
| 207 | `part %s (chain %s) makes no sound with what the plan gives it: look at its sound and its range` | a word | its word for a part |

### `cmd/susynth/plugcheck.go` (9: 8 a word, 1 a fact)

| Line | The words | Kind | Which |
| ---: | --- | --- | --- |
| 51 | `a: seq 48 55 60 63 67 _ _ _ >> sawsynth 0.01 0.15 >> mul 0.3` | a fact | a line of Glicol code |
| 53 | `probe.glicol` | a word | the ending of the language's files |
| 54 | `// bpm 120` | a word | its comment mark |
| 92 | `// set %q %q %g` | a word | its comment mark |
| 93 | `// set %q %q %g` | a word | its comment mark |
| 106 | `// a` | a word | its comment mark |
| 115 | `it makes samples that are not sound; they are made silent, and so is its chain` | a word | its word for a part |
| 127 | `// a` | a word | its comment mark |
| 138 | `%+.0f dB against the plain phrase: turn its chain's level %s` | a word | its word for a part |

### `cmd/susynth/port.go` (7: 7 a word)

| Line | The words | Kind | Which |
| ---: | --- | --- | --- |
| 24 | `usage: susynth import [-o OUT] song.mid\|song.score     a set (OUT.glicol) or a score file (OUT.score) from it` | a word | the ending of the language's files |
| 25 | `susynth export -o OUT set.glicol\|song.score   a MIDI file (OUT.mid) or a score file (OUT.score) from it` | a word | the ending of the language's files |
| 30 | `.glicol` | a word | the ending of the language's files |
| 35 | `.glicol` | a word | the ending of the language's files |
| 54 | `.glicol` | a word | the ending of the language's files |
| 69 | `.glicol` | a word | the ending of the language's files |
| 115 | `.glicol` | a word | the ending of the language's files |

### `cmd/susynth/bench.go` (6: 6 a word)

| Line | The words | Kind | Which |
| ---: | --- | --- | --- |
| 32 | `chains` | a word | its word for a part |
| 32 | `how many chains play at once: copies of one chain, more each time` | a word | its word for a part |
| 33 | `chain` | a word | its word for a part |
| 33 | `with -chains, the chain to play copies of, N in its name` | a word | its word for a part |
| 34 | `with -chains, how many cores Glicol plays them on (0: as a set is played here)` | a word | the language's name; its word for a part |
| 166 | `glicol memory %.1f MB` | a word | the language's name |

### `cmd/susynth/benchchains.go` (5: 2 a word, 3 a fact)

| Line | The words | Kind | Which |
| ---: | --- | --- | --- |
| 31 | `cN: seq 60 _ 67 _ 72 _ 67 _ >> sawsynth 0.01 0.2 >> lpf 1200.0 1.0 >> mul 0.01` | a fact | a line of Glicol code |
| 32 | `cN: seq 60 _ 67 _ 72 _ 67 _ >> sawsynth 0.01 0.2 >> lpf 1200.0 1.0 >> plate 0.1 >> mul 0.01` | a fact | a line of Glicol code |
| 126 | `susynth: -chain is one chain with N in its name, for each copy's number: -chain 'cN: sin 220 >> mul 0.01'` | a fact | a line of Glicol code |
| 129 | `-chain` | a word | its word for a part |
| 135 | `chains at once, Glicol alone on %s: its slowest blocks within %.0f%% of their time` | a word | the language's name; its word for a part |

### `cmd/susynth/balance.go` (4: 4 a word)

| Line | The words | Kind | Which |
| ---: | --- | --- | --- |
| 91 | `no chain has a name that says its job (kick, bass, keys, pad, lead...), so there is nothing to set; susynth guide lists the names` | a word | its word for a part |
| 95 | `chain` | a word | its word for a part |
| 98 | `// %s level %s` | a word | its comment mark |
| 103 | `every chain is %.1f dB under its job's level: a fader goes no higher than 1.5, and this keeps them in balance (a // master line brings the song back up)` | a word | its word for a part; its comment mark |

### `cmd/susynth/convert.go` (4: 4 a word)

| Line | The words | Kind | Which |
| ---: | --- | --- | --- |
| 33 | `usage: susynth convert set.glicol   (writes set.sound from set.state, the set's // midi lines and MIDI learn)` | a word | the ending of the language's files; its comment mark |
| 57 | `%s: %d line(s) of wiring added (%d of the set's // midi lines, %d knob(s) of MIDI learn)` | a word | its comment mark |
| 59 | `the set's own // midi lines are left in %s, and win while they are there: take them out to leave the wiring to %s` | a word | its comment mark |
| 76 | `%s has no state file and no wiring (// midi lines, or knobs of MIDI learn for what it has): all its sound is in its code already` | a word | its comment mark |

### `cmd/susynth/part.go` (4: 4 a word)

| Line | The words | Kind | Which |
| ---: | --- | --- | --- |
| 81 | `.glicol` | a word | the ending of the language's files |
| 117 | `.glicol` | a word | the ending of the language's files |
| 117 | `.before.glicol` | a word | the ending of the language's files |
| 242 | `part %s (chain %s) makes no sound with what the plan gives it: look at its sound and its range` | a word | its word for a part |

### `cmd/susynth/vary.go` (4: 4 a word)

| Line | The words | Kind | Which |
| ---: | --- | --- | --- |
| 18 | `write the chains into the set` | a word | its word for a part |
| 35 | `the set has no every lines (// bass every 4: 36 _ 48 _ ... gives bass that bar on every 4th)` | a word | its comment mark |
| 51 | `every chain already plays as its every line says` | a word | its word for a part |
| 62 | `wrote %d chain(s) into %s` | a word | its word for a part |

### `cmd/susynth/find.go` (3: 3 a word)

| Line | The words | Kind | Which |
| ---: | --- | --- | --- |
| 108 | `// NAME plays tone` | a word | its comment mark |
| 110 | `// NAME plays` | a word | its comment mark |
| 115 | `// NAME plays sfz` | a word | its comment mark |

### `cmd/susynth/start.go` (3: 3 a word)

| Line | The words | Kind | Which |
| ---: | --- | --- | --- |
| 125 | `.glicol` | a word | the ending of the language's files |
| 173 | `%s.glicol:%d: %s` | a word | the ending of the language's files |
| 179 | `.glicol` | a word | the ending of the language's files |

### `cmd/susynth/send.go` (2: 2 the program's own)

| Line | The words | Kind | Which |
| ---: | --- | --- | --- |
| 42 | `susynth send /glicol/amp 0.2` | the program's own | the OSC address /glicol |
| 42 | `susynth send /chain/bass/gain 4` | the program's own | the OSC address /chain, which holds the word for a part |

### `cmd/susynth/shortplugins.go` (2: 2 a word)

| Line | The words | Kind | Which |
| ---: | --- | --- | --- |
| 69 | `// NAME plays` | a word | its comment mark |
| 71 | `// NAME through` | a word | its comment mark |

### `cmd/susynth/suggest.go` (2: 2 a word)

| Line | The words | Kind | Which |
| ---: | --- | --- | --- |
| 29 | `a Yamaha DX7 (FM): electric pianos, bells, basses; its 32 cartridge sounds are presets in its VST3 build: // keys plays vst3:Dexed preset LAURIE` | a word | its comment mark |
| 120 | `✓ is installed. Each name is a copy of its own: two chains can play Surge XT and Surge XT#2.` | a word | its word for a part |

### `cmd/susynth/web.go` (2: 2 a fact)

| Line | The words | Kind | Which |
| ---: | --- | --- | --- |
| 23 | `usage: susynth web [-o FILE] set.glicol   (the set as glicol.org plays it: its tempo and its voices in Glicol's own words)` | a fact | glicol.org |
| 55 | `wrote %s: paste it into glicol.org` | a fact | glicol.org |

### `cmd/susynth/chords.go` (1: 1 a word)

| Line | The words | Kind | Which |
| ---: | --- | --- | --- |
| 19 | `what the chains are called (keys: keys1, keys2...)` | a word | its word for a part |

### `cmd/susynth/hear.go` (1: 1 a word)

| Line | The words | Kind | Which |
| ---: | --- | --- | --- |
| 45 | `usage: susynth hear [-json] [-all] [-whole] [-section NAME] set.glicol` | a word | the ending of the language's files |

### `cmd/susynth/soak.go` (1: 1 a word)

| Line | The words | Kind | Which |
| ---: | --- | --- | --- |
| 218 | `Glicol          %d blocks, longest %s · longest taking new code in %s · failed %d times` | a word | the language's name |

### `cmd/susynth/warm.go` (1: 1 a word)

| Line | The words | Kind | Which |
| ---: | --- | --- | --- |
| 31 | `Glicol is ready (%.1f s); it is kept in %s.` | a word | the language's name |

## The editor

### `internal/ui/pages.go` (33: 15 a word, 15 a fact, 3 the program's own)

| Line | The words | Kind | Which |
| ---: | --- | --- | --- |
| 124 | `.glicol` | a word | the ending of the language's files |
| 214 | `is not one of Glicol's samples: \` | a fact | Glicol's engine, samples, own sound or version |
| 262 | `Glicol's sample, %.2fs` | a fact | Glicol's engine, samples, own sound or version |
| 264 | `Glicol's sample` | a fact | Glicol's engine, samples, own sound or version |
| 269 | `whole sounds ready to play: basses, leads, pads, keys and drums, each a few lines of Glicol to put in your set and change` | a word | the language's name |
| 270 | `sounds you saved: Alt+Z in the code saves the cursor's chain, with the chains it uses · x deletes one` | a word | its word for a part |
| 272 | `notes in time: a seq plays one bar of steps` | a fact | describes one of Glicol's groups of nodes (the Sounds page; #90) |
| 273 | `after a seq: a note for each step` | a fact | describes one of Glicol's groups of nodes (the Sounds page; #90) |
| 274 | `after a seq: a drum for each step` | a fact | describes one of Glicol's groups of nodes (the Sounds page; #90) |
| 275 | `after a sound: filters, reverb, delays, envelopes (reverb, expr and psynth play here, though Glicol 0.13.4 itself fails on them)` | a fact | Glicol's engine, samples, own sound or version |
| 276 | `levels, stereo, and chains that move other chains` | a word | its word for a part |
| 277 | `susynth's effects, for what Glicol has no node for, put on a chain by a comment: // CHAIN through EFFECT option value … (times in beats, frequencies in Hz)` | a fact | a node is a thing of Glicol; another language may have none |
| 278 | `effects chains share, and chains turned down as others play, by comments` | a word | its word for a part |
| 279 | `Glicol's own samples, the ones glicol.org loads, played with sp \name after a seq` | a fact | glicol.org |
| 280 | `names that code asks for and Glicol's set lacks, each playing the sample it means (\808hh plays \808ch); a bank of the same name in your samples folder plays…` | a fact | Glicol's engine, samples, own sound or version |
| 281 | `free sampled instruments for the built-in player: // keys plays sfz NAME · susynth instruments install NAME fetches one · and the built-in singer: // lead pl…` | a word | its comment mark |
| 282 | `CLAP and VST3 plug-ins on this computer: // lead plays NAME, or // lead through NAME for an effect · the Plug-ins page has their controls` | a word | its comment mark |
| 536 | `{//}` | a word | its comment mark |
| 607 | `the notes selected (or the one under the cursor) slide from the ones before them, or stop: it writes {//} bass slide 0.1 notes 2 3; away from a note, the who…` | a word | its comment mark |
| 613 | `on a note of a {notes}: how hard it is played (1-127) and how many steps it is held (0.5 is half a step), written above the {part} as {//} lead vel … and {//…` | a word | its comment mark |
| 613 | `on a note: how hard it is played (1-127) and how many steps it is held (0.5 is half a step), written above the {part} as {//} lead vel … and {//} lead len …;…` | a word | its comment mark |
| 614 | `the virtual MIDI device beside the code, with nothing plugged in: the letters a s d f g h j k l ; are a piano's white keys from C and w e t y u o p its black…` | a word | its comment mark |
| 618 | `the tools menu: a set from a MIDI file, a song split into stems, the set for glicol.org, the levels balanced, and the panels` | a fact | glicol.org |
| 619 | `the arrangement: the song's sections as a grid beside the code, a column a section and a row a {part}. Space puts a {part} in or out · + - change the bars, t…` | a word | its comment mark |
| 620 | `automation: a control's moves ({//} move …) as a curve and its points. ↑↓ a point · ←→ its value · [ ] its beat ({ } by a quarter) · o O a longer or shorter …` | a word | its comment mark |
| 621 | `pack the song into one file to send or keep (NAME.glicolpack): the set, its state and the sample files it plays from your samples folder; ^O with the pack's …` | the program's own | the pack file ending .glicolpack |
| 624 | `write the live moves (faders, filters, mutes, master, plug-in controls) into the set as {//} move comments; a sweep becomes a glide` | a word | its comment mark |
| 654 | `/glicol/amp 0.2` | the program's own | the OSC address /glicol |
| 655 | `/glicol/f/1/0 900` | the program's own | the OSC address /glicol |
| 655 | `sets number 0 of node 1 of ~f (counted from 0), e.g. lpf's cutoff` | a fact | a node is a thing of Glicol; another language may have none |
| 656 | `The number lasts until the code sets that node again. All of this is in Settings.` | a fact | a node is a thing of Glicol; another language may have none |
| 659 | `Your code runs in Glicol's own engine (Rust, compiled to WebAssembly) inside a sandbox` | a fact | Glicol's engine, samples, own sound or version |
| 682 | `presets and Glicol's nodes · Enter plays one · i inserts it · ←→ fold a group` | a fact | Glicol's engine, samples, own sound or version |

### `internal/ui/app.go` (16: 16 a word)

| Line | The words | Kind | Which |
| ---: | --- | --- | --- |
| 233 | `susynth needs an interactive terminal (for headless use try: susynth render -o out.wav set.glicol)` | a word | the ending of the language's files |
| 309 | `.glicol` | a word | the ending of the language's files |
| 312 | `.glicol` | a word | the ending of the language's files |
| 317 | `.glicol` | a word | the ending of the language's files |
| 741 | `its number stops it · Enter: the cursor's chain` | a word | its word for a part |
| 741 | `stop: track number, or Enter for the chain under the cursor` | a word | its word for a part |
| 748 | `put the cursor in a chain to change its level` | a word | its word for a part |
| 873 | `stopped every chain (^E or ^P to start again)` | a word | its word for a part |
| 894 | `· or a path to a .glicol file anywhere: ~/songs/groove.glicol` | a word | the ending of the language's files |
| 947 | `Glicol is still starting — your code runs the moment it's ready` | a word | the language's name |
| 1245 | `.glicol` | a word | the ending of the language's files |
| 1249 | `.glicol` | a word | the ending of the language's files |
| 1272 | `.glicol` | a word | the ending of the language's files |
| 1314 | `.glicol` | a word | the ending of the language's files |
| 1324 | `.glicol` | a word | the ending of the language's files |
| 1359 | `no song is playing: // section NAME 8 bars: CHAINS lines make one, then Alt+j and Alt+J move through it (Alt+g by name, Alt+h holds)` | a word | its word for a part; its comment mark |

### `internal/ui/chainpanel.go` (15: 12 a word, 3 a fact)

| Line | The words | Kind | Which |
| ---: | --- | --- | --- |
| 61 | `↑↓ row  ←→ change  ⏎ choose or type  ␣ bypass  x take out  < > order  [ ] chain  u mute  s solo  Esc back` | a word | its word for a part |
| 83 | `the chain panel: this set has no chain that is heard yet` | a word | its word for a part |
| 86 | `the chain panel has the keys:` | a word | its word for a part |
| 86 | `· [ ] another chain · Esc gives them back` | a word | its word for a part |
| 131 | `no chain is heard yet` | a word | its word for a part |
| 148 | `Glicol's own` | a fact | Glicol's engine, samples, own sound or version |
| 175 | `CHAIN` | a word | its word for a part |
| 345 | `⏎ choose the chain it makes room for` | a word | its word for a part |
| 347 | `←→ how far down · ⏎ chain · x stop` | a word | its word for a part |
| 355 | `←→ roots, chords or tones of // chords` | a word | its comment mark |
| 366 | `line %d says that of other chains too: change it there, or give %s a line of its own` | a word | its word for a part |
| 427 | `Glicol's own sound` | a fact | Glicol's engine, samples, own sound or version |
| 479 | `Enter chooses the chain` | a word | its word for a part |
| 649 | `Glicol's own sound:` | a fact | Glicol's engine, samples, own sound or version |
| 700 | `the chain it makes room for · Esc cancels` | a word | its word for a part |

### `internal/ui/settings.go` (12: 8 a word, 3 a fact, 1 the program's own)

| Line | The words | Kind | Which |
| ---: | --- | --- | --- |
| 81 | `the tempo of a set that does not say one in a // bpm comment; Glicol's bars, the bar counter and MIDI clock follow it` | a word | the language's name; its comment mark |
| 82 | `keep time with Ableton Live, Bitwig, Sonic Pi and other Link programs on your network: Glicol plays at the session's tempo, and the first run starts on its b…` | a word | the language's name |
| 86 | `next bar: Glicol's way, so a new seq is in step with the others; at once: within a few milliseconds` | a word | the language's name; its word for where notes are written |
| 87 | `off = Glicol is not heard here: only the MIDI output and SuperDirt play its notes` | a word | the language's name |
| 88 | `send every note Glicol's seqs play to SuperDirt, as /dirt/play bundles over UDP` | a word | the language's name; its word for where notes are written |
| 90 | `take OSC messages from this computer: /glicol/amp 0.5 sets the first number of ~amp as it plays · Enter to set the port (8000 unless you change it)` | the program's own | the OSC address /glicol |
| 91 | `where the notes Glicol's seqs play, and MIDI clock, go: one channel per track, drums on 10 · ←→ cycle detected devices · Enter to type a device path, e.g. /d…` | a word | the language's name; its word for where notes are written |
| 93 | `knobs for MIDI learn, and for // midi comments in the set · ←→ all devices, one, or off · Enter to type a path` | a word | its comment mark |
| 95 | `CLAP and VST3 plug-ins, for a chain's notes (// lead plays NAME) or its sound (// lead through NAME) · Enter adds folders to look in, and looks again` | a word | its word for a part; its comment mark |
| 98 | `the sites a set may fetch samples from (a set for glicol.org can ask: addSampleFiles); you are asked the first time for each · Enter forgets them all` | a fact | glicol.org |
| 103 | `Glicol cores` | a fact | Glicol's engine, samples, own sound or version |
| 103 | `Glicol plays on one core; a set with more chains than one core plays easily is shared among this many, chains that use one another kept together · auto: as m…` | a fact | Glicol's engine, samples, own sound or version |

### `internal/ui/vdevice.go` (11: 11 a word)

| Line | The words | Kind | Which |
| ---: | --- | --- | --- |
| 210 | `the MIDI device has the keys: the letters are a piano · m says which chain they play ·` | a word | its word for a part |
| 259 | `nothing to record on: m says which chain the keys play` | a word | its word for a part |
| 303 | `the set no longer says which chain the keys play: the take is not written` | a word | its word for a part |
| 333 | `~chain` | a word | its word for a part |
| 351 | `m says which chain the keys play: its takes are gone between here` | a word | its word for a part |
| 401 | `the set does not say which chain the keys play, so it has no takes` | a word | its word for a part |
| 440 | `plays nothing yet: m says which chain the keys play (// midi notes play CHAIN)` | a word | its word for a part; its comment mark |
| 459 | `does not sound the keys (the log says why): a seq into a synth, a drum or sp does, and so does a chain that plays a plug-in or an sfz instrument` | a word | its word for a part; its word for where notes are written |
| 569 | `pad %d does nothing yet: Enter says what (next section · section NAME · hold · toggles CHAIN)` | a word | its word for a part |
| 691 | `the keys play no chain` | a word | its word for a part |
| 707 | `the keys play no chain` | a word | its word for a part |

### `internal/ui/controls.go` (10: 9 a word, 1 a fact)

| Line | The words | Kind | Which |
| ---: | --- | --- | --- |
| 14 | `glicol` | a fact | the key of the // glicol: line, which picks the engine version |
| 20 | `typed: a bus is made once, in the code; the chain panel sends to it` | a word | its word for a part |
| 21 | `the chain panel (Alt+C): Send` | a word | its word for a part |
| 22 | `the chain panel (Alt+C): Ducks under` | a word | its word for a part |
| 23 | `the chain panel (Alt+C): Sound and Effects; the Plug-ins page` | a word | its word for a part |
| 28 | `the chain panel (Alt+C): Level` | a word | its word for a part |
| 43 | `the chain panel (Alt+C): Follows` | a word | its word for a part |
| 44 | `the chain panel (Alt+C): Arp` | a word | its word for a part |
| 45 | `the chain panel (Alt+C): Strum` | a word | its word for a part |
| 46 | `the chain panel (Alt+C): Slide; Alt+G; g in a track's steps` | a word | its word for a part |

### `internal/ui/keymap.go` (9: 8 a word, 1 a fact)

| Line | The words | Kind | Which |
| ---: | --- | --- | --- |
| 18 | `the cursor's chain: its level down` | a word | its word for a part |
| 19 | `the cursor's chain: its level up` | a word | its word for a part |
| 20 | `the cursor's chain: close its filter` | a word | its word for a part |
| 21 | `the cursor's chain: open its filter` | a word | its word for a part |
| 22 | `the chain panel: the cursor's chain, its sound, effects and notes` | a word | its word for a part |
| 25 | `the tools menu: MIDI import, stems, glicol.org, balance, and the panels` | a fact | glicol.org |
| 43 | `run the cursor's chain alone` | a word | its word for a part |
| 44 | `solo the cursor's chain` | a word | its word for a part |
| 56 | `save the cursor's chain as a preset` | a word | its word for a part |

### `internal/ui/plugpage.go` (8: 7 a word, 1 a fact)

| Line | The words | Kind | Which |
| ---: | --- | --- | --- |
| 112 | `A set that names one still plays: Glicol's own sound stands in.` | a fact | Glicol's engine, samples, own sound or version |
| 122 | `Chains` | a word | its word for a part |
| 160 | `the set plays no plug-in yet — Enter on one below puts it on a chain` | a word | its word for a part |
| 192 | `Enter puts it on a chain · → its controls · p plays a note · / searches · r looks for plug-ins again` | a word | its word for a part |
| 209 | `%s %s, %s, in %s · Enter puts it on a chain · → its controls · p plays a note` | a word | its word for a part |
| 451 | `is an effect: it makes no sound of its own — Enter puts a chain through it` | a word | its word for a part |
| 559 | `w opens a plug-in the set plays (the list above): Enter puts this one on a chain first` | a word | its word for a part |
| 571 | `has no preset: a comment such as // lead plays` | a word | its comment mark |

### `internal/ui/tools.go` (7: 5 a word, 2 a fact)

| Line | The words | Kind | Which |
| ---: | --- | --- | --- |
| 28 | `tools: Alt+C chain · Alt+N song · Alt+E samples · Alt+A arrangement · Alt+W automation · Alt+X export · Alt+P pack` | a word | its word for a part |
| 33 | `Write this set for glicol.org` | a fact | glicol.org |
| 34 | `Balance the chains' levels` | a word | its word for a part |
| 37 | `The chain panel                     Alt+C` | a word | its word for a part |
| 84 | `.glicol` | a word | the ending of the language's files |
| 130 | `.web.glicol` | a word | the ending of the language's files |
| 135 | `written for glicol.org:` | a fact | glicol.org |

### `internal/ui/mixerpage.go` (6: 3 a word, 3 a fact)

| Line | The words | Kind | Which |
| ---: | --- | --- | --- |
| 46 | `the fader after the limiter, 0–100%: changes how loud, not how it sounds (// move 0 mixer volume 0.8)` | a word | its comment mark |
| 48 | `cuts the bass of the whole mix below this many Hz, as Glicol's hpf; off = no filter (mixer hpf, 0 is off)` | a fact | Glicol's engine, samples, own sound or version |
| 49 | `cuts the treble of the whole mix above this many Hz, as Glicol's lpf; off = no filter (mixer lpf, 0 is off)` | a fact | Glicol's engine, samples, own sound or version |
| 269 | `would not load: Glicol's own sound plays in its place (see the Plug-ins page)` | a fact | Glicol's engine, samples, own sound or version |
| 526 | `no chains are playing: ^P on the Play page starts the set` | a word | its word for a part |
| 621 | `no chains playing` | a word | its word for a part |

### `internal/ui/panelosc.go` (6: 5 a word, 1 the program's own)

| Line | The words | Kind | Which |
| ---: | --- | --- | --- |
| 44 | `chain` | a word | its word for a part |
| 143 | `there is no chain called` | a word | its word for a part |
| 152 | `a chain takes /chain/NAME/gain, plays, through, bypass, send, duck, arp, strum, follows, slide and step` | the program's own | the OSC address /chain, which holds the word for a part |
| 156 | `there is no chain called` | a word | its word for a part |
| 203 | `a duck is another chain, and an amount up to 1` | a word | its word for a part |
| 254 | `a chain takes gain, plays, through, bypass, send, duck, arp, strum, follows, slide and step` | a word | its word for a part |

### `internal/ui/alone.go` (5: 5 a word)

| Line | The words | Kind | Which |
| ---: | --- | --- | --- |
| 15 | `put the cursor in a chain to run it alone (Alt+Enter runs them all)` | a word | its word for a part |
| 29 | `cannot be run alone: with a ; between chains, or a ' that runs over lines, one chain's lines cannot be told from the next's — Alt+Enter runs them all` | a word | its word for a part |
| 38 | `runs alone — Alt+Enter runs every chain` | a word | its word for a part |
| 40 | `runs as it is now; the other chains play on as they were — Alt+Enter runs every chain` | a word | its word for a part |
| 50 | `put the cursor in a chain to solo it` | a word | its word for a part |

### `internal/ui/mouse.go` (5: 5 a word)

| Line | The words | Kind | Which |
| ---: | --- | --- | --- |
| 412 | `This chain alone  Alt+e` | a word | its word for a part |
| 413 | `Solo this chain  Alt+S` | a word | its word for a part |
| 440 | `Slice it for a chain  s` | a word | its word for a part |
| 450 | `Next chain  ]` | a word | its word for a part |
| 450 | `Chain before  [` | a word | its word for a part |

### `internal/ui/asks.go` (4: 4 a word)

| Line | The words | Kind | Which |
| ---: | --- | --- | --- |
| 93 | `level CHAIN · filter CHAIN · sets ~chain FROM TO · nothing` | a word | its word for a part |
| 102 | `next section · section NAME · hold · toggles CHAIN · nothing` | a word | its word for a part |
| 121 | `the keys play the chain (nothing: none):` | a word | its word for a part |
| 129 | `its key chooses the chain · Esc cancels` | a word | its word for a part |

### `internal/ui/groove.go` (4: 4 a word)

| Line | The words | Kind | Which |
| ---: | --- | --- | --- |
| 26 | `swing 50-75 (58/16 for sixteenths), then humanise in ms, then % quieter · a chain's name first for one chain:` | a word | its word for a part |
| 43 | `swing, then humanise: 58 8 (and 58/16 for sixteenths, hat 62 0 for one chain, 50 0 for none)` | a word | its word for a part |
| 116 | `put the cursor on a note of a seq to say how hard it is played and how long it is held` | a word | its word for where notes are written |
| 119 | `: say each one's levels in a comment, //` | a word | its comment mark |

### `internal/ui/openfile.go` (4: 4 a word)

| Line | The words | Kind | Which |
| ---: | --- | --- | --- |
| 40 | `.glicol` | a word | the ending of the language's files |
| 62 | `%s is a folder: name a .glicol file in it (Tab lists them)` | a word | the ending of the language's files |
| 105 | `.glicol` | a word | the ending of the language's files |
| 139 | `.glicol` | a word | the ending of the language's files |

### `internal/ui/plugadd.go` (4: 4 a word)

| Line | The words | Kind | Which |
| ---: | --- | --- | --- |
| 19 | `a new chain of its own` | a word | its word for a part |
| 43 | `Which chain` | a word | its word for a part |
| 43 | `: a comment above the chain says so, and ^E on Play runs it` | a word | its word for a part |
| 54 | `could not find the chain` | a word | its word for a part |

### `internal/ui/samplepanel.go` (4: 4 a word)

| Line | The words | Kind | Which |
| ---: | --- | --- | --- |
| 202 | `the chain` | a word | its word for a part |
| 296 | `record: a name, beats, and from CHAIN for a chain's own sound (take 4 · riff 8 from lead):` | a word | its word for a part |
| 408 | `Which chain plays the slices of \` | a word | its word for a part |
| 411 | `there is no chain called` | a word | its word for a part |

### `internal/ui/export.go` (3: 2 a word, 1 a fact)

| Line | The words | Kind | Which |
| ---: | --- | --- | --- |
| 90 | `cannot export: Glicol refuses the code (see the line marked)` | a word | the language's name |
| 108 | `plug-ins cannot run for an export here, so Glicol's own sound plays for them:` | a fact | Glicol's engine, samples, own sound or version |
| 146 | `· // master -14 lufs in the set masters it to a loudness` | a word | its comment mark |

### `internal/ui/view_server.go` (3: 3 a word)

| Line | The words | Kind | Which |
| ---: | --- | --- | --- |
| 269 | `chain` | a word | its word for a part |
| 337 | `what a pad or fader does, and the chain the keys play, are set in the main window (Alt+m, MIDI)` | a word | its word for a part |
| 343 | `chain` | a word | its word for a part |

### `internal/ui/details.go` (2: 2 a word)

| Line | The words | Kind | Which |
| ---: | --- | --- | --- |
| 62 | `the set under the cursor shows here: its chains and code` | a word | its word for a part |
| 70 | `chains:` | a word | its word for a part |

### `internal/ui/kit.go` (2: 2 a word)

| Line | The words | Kind | Which |
| ---: | --- | --- | --- |
| 134 | `the chains that are playing, a row each` | a word | its word for a part |
| 506 | `↑↓ choose  ←→ level  u mute  s solo  , . filter  k silence  ⏎ chain  m pages` | a word | its word for a part |

### `internal/ui/knobs.go` (2: 2 a word)

| Line | The words | Kind | Which |
| ---: | --- | --- | --- |
| 135 | `put the cursor in a chain to filter it` | a word | its word for a part |
| 280 | `//` | a word | its comment mark |

### `internal/ui/notes.go` (2: 2 a word)

| Line | The words | Kind | Which |
| ---: | --- | --- | --- |
| 58 | `: its notes are in the seq, one after another (away from a seq, Alt+y writes chains of its own)` | a word | its word for a part; its word for where notes are written |
| 71 | `%s is at the end of the set, as the chain %s — Alt+Enter plays it, Alt+e that chain alone` | a word | its word for a part |

### `internal/ui/setlist.go` (2: 2 a word)

| Line | The words | Kind | Which |
| ---: | --- | --- | --- |
| 149 | `cannot export: Glicol refuses the code (see the line marked)` | a word | the language's name |
| 169 | `nothing to export: no seq plays a synth, a drum or a drum sample` | a word | its word for where notes are written |

### `internal/ui/sidepane.go` (2: 2 a word)

| Line | The words | Kind | Which |
| ---: | --- | --- | --- |
| 36 | `Chain` | a word | its word for a part |
| 353 | `// lead plays NAME plays one;` | a word | its comment mark |

### `internal/ui/tracks.go` (2: 2 a word)

| Line | The words | Kind | Which |
| ---: | --- | --- | --- |
| 49 | `write a chain, such as` | a word | its word for a part |
| 51 | `your code runs when Glicol is ready` | a word | the language's name |

### `internal/ui/vdlook.go` (2: 2 a word)

| Line | The words | Kind | Which |
| ---: | --- | --- | --- |
| 774 | `m says which chain the keys play` | a word | its word for a part |
| 805 | `m     which chain the keys play` | a word | its word for a part |

### `internal/ui/view_proto.go` (2: 2 a word)

| Line | The words | Kind | Which |
| ---: | --- | --- | --- |
| 34 | `chain` | a word | its word for a part |
| 34 | `Chain` | a word | its word for a part |

### `internal/ui/mixerdesk.go` (1: 1 a word)

| Line | The words | Kind | Which |
| ---: | --- | --- | --- |
| 141 | `no chains are playing: ^P on the Play page starts the set` | a word | its word for a part |

### `internal/ui/pack.go` (1: 1 a word)

| Line | The words | Kind | Which |
| ---: | --- | --- | --- |
| 111 | `.glicol` | a word | the ending of the language's files |

### `internal/ui/pages_kit.go` (1: 1 a word)

| Line | The words | Kind | Which |
| ---: | --- | --- | --- |
| 165 | `none yet — Alt+Z in the code saves the cursor's chain as one` | a word | its word for a part |

### `internal/ui/plugab.go` (1: 1 a word)

| Line | The words | Kind | Which |
| ---: | --- | --- | --- |
| 48 | `is on no through line: b bypasses an effect a chain goes through` | a word | its word for a part |

### `internal/ui/plugctl.go` (1: 1 a fact)

| Line | The words | Kind | Which |
| ---: | --- | --- | --- |
| 200 | `couldn't load: Glicol's own sound plays instead` | a fact | Glicol's engine, samples, own sound or version |

### `internal/ui/plugpanel.go` (1: 1 a word)

| Line | The words | Kind | Which |
| ---: | --- | --- | --- |
| 634 | `//` | a word | its comment mark |

### `internal/ui/plugview.go` (1: 1 a word)

| Line | The words | Kind | Which |
| ---: | --- | --- | --- |
| 50 | `no chain plays it now` | a word | its word for a part |

### `internal/ui/recover.go` (1: 1 a word)

| Line | The words | Kind | Which |
| ---: | --- | --- | --- |
| 62 | `.glicol` | a word | the ending of the language's files |

### `internal/ui/roll.go` (1: 1 a word)

| Line | The words | Kind | Which |
| ---: | --- | --- | --- |
| 185 | `seqs play them` | a word | its word for where notes are written |

### `internal/ui/snapshots.go` (1: 1 a word)

| Line | The words | Kind | Which |
| ---: | --- | --- | --- |
| 67 | `· g goes back to it · ^S saves it with the song · // move 16 snapshot` | a word | its comment mark |

### `internal/ui/state.go` (1: 1 a word)

| Line | The words | Kind | Which |
| ---: | --- | --- | --- |
| 40 | `chain` | a word | its word for a part |

### `internal/ui/steps.go` (1: 1 a word)

| Line | The words | Kind | Which |
| ---: | --- | --- | --- |
| 53 | `e: its chain in the code · Esc: the tracks` | a word | its word for a part |

### `internal/ui/trackcmd.go` (1: 1 a word)

| Line | The words | Kind | Which |
| ---: | --- | --- | --- |
| 107 | `type a track number, or put the cursor in a chain` | a word | its word for a part |

### `internal/ui/trackpane.go` (1: 1 a word)

| Line | The words | Kind | Which |
| ---: | --- | --- | --- |
| 196 | `the chain panel has the keys:` | a word | its word for a part |

## The rest of the program

### `internal/live/live.go` (26: 15 a word, 6 a fact, 5 the program's own)

| Line | The words | Kind | Which |
| ---: | --- | --- | --- |
| 311 | `this set has more chains than one core plays easily: Glicol plays it on %d cores` | a word | the language's name; its word for a part |
| 334 | `Glicol %s did not start: %w` | a fact | names a Glicol version |
| 339 | `Glicol %s did not start: %w` | a fact | names a Glicol version |
| 386 | `starting Glicol` | a word | the language's name |
| 397 | `Glicol` | a fact | says which Glicol version plays the set |
| 415 | `Glicol did not start: %w` | a word | the language's name |
| 452 | `Glicol is ready` | a word | the language's name |
| 454 | `starting Glicol` | a word | the language's name |
| 567 | `Glicol gave %d samples that were not numbers (a note far out of range does it); they were played as silence` | a word | the language's name |
| 577 | `OSC /glicol:` | the program's own | the OSC address /glicol |
| 584 | `Glicol itself failed and stopped (` | a word | the language's name |
| 591 | `Glicol did not start again: %w` | a word | the language's name |
| 693 | `/glicol` | the program's own | the OSC address /glicol |
| 693 | `/glicol/` | the program's own | the OSC address /glicol |
| 700 | `/glicol` | the program's own | the OSC address /glicol |
| 715 | `%s: the node and the number's place are counted 0, 1, 2…` | a fact | a node is a thing of Glicol; another language may have none |
| 718 | `%s: Glicol takes a chain and a value (/glicol/amp 0.5), or a chain, node, place and value` | the program's own | the OSC address /glicol, with Glicol's chain, node and place |
| 736 | `Glicol is not running` | a word | the language's name |
| 822 | `Glicol did not start:` | a word | the language's name |
| 1109 | `no chain called %s is playing` | a word | its word for a part |
| 1317 | `Glicol itself failed: %s` | a word | the language's name |
| 1322 | `Glicol gave %d samples that were not numbers; they were played as silence` | a word | the language's name |
| 1370 | `the code has no chain called` | a word | its word for a part |
| 1372 | `is not heard by itself: name a chain without ~` | a word | its word for a part |
| 1402 | `; Glicol's own sound plays` | a fact | Glicol's engine, samples, own sound or version |
| 1414 | `: plug-ins cannot run here (Settings › Plug-ins says why), so Glicol's own sound plays` | a fact | Glicol's engine, samples, own sound or version |

### `internal/songpack/songpack.go` (10: 9 a word, 1 the program's own)

| Line | The words | Kind | Which |
| ---: | --- | --- | --- |
| 29 | `.glicolpack` | the program's own | the pack file ending .glicolpack |
| 126 | `.glicol` | a word | the ending of the language's files |
| 264 | `.glicol` | a word | the ending of the language's files |
| 302 | `.glicol` | a word | the ending of the language's files |
| 303 | `%s is not a pack: its set %s.glicol is not in it` | a word | the ending of the language's files |
| 315 | `.glicol` | a word | the ending of the language's files |
| 340 | `.glicol` | a word | the ending of the language's files |
| 347 | `.glicol` | a word | the ending of the language's files |
| 393 | `.glicol` | a word | the ending of the language's files |
| 404 | `.glicol` | a word | the ending of the language's files |

### `internal/soundfile/soundfile.go` (5: 5 a word)

| Line | The words | Kind | Which |
| ---: | --- | --- | --- |
| 180 | `//` | a word | its comment mark |
| 215 | `a take line is: take CHAIN NUMBER · N notes over N bars · WHAT PLAYED IT · YYYY-MM-DD HH:MM, and · in use for the one the chain plays` | a word | its word for a part |
| 257 | `a mix line is: mix master CONTROL VALUE…, or mix CHAIN level VALUE [mute] [filter N]` | a word | its word for a part |
| 277 | `%s is not a chain's name` | a word | its word for a part |
| 302 | `a chain's mix has level, mute and filter, not %s` | a word | its word for a part |

### `internal/modules/modules.go` (3: 3 the program's own)

| Line | The words | Kind | Which |
| ---: | --- | --- | --- |
| 138 | `its name is not small letters, digits and -, forty at most (glicol)` | the program's own | an example of a good name or ending in a message |
| 150 | `a language says the ending of its files (.glicol)` | the program's own | an example of a good name or ending in a message |
| 158 | `%q is not a file ending (.glicol)` | the program's own | an example of a good name or ending in a message |

### `internal/paths/paths.go` (3: 3 the program's own)

| Line | The words | Kind | Which |
| ---: | --- | --- | --- |
| 17 | `-glicol` | the program's own | a folder or setting name of the program |
| 25 | `SUSYNTH_GLICOL_` | the program's own | a folder or setting name of the program |
| 106 | `glicol` | the program's own | a folder or setting name of the program |

### `internal/plughost/session.go` (3: 2 a word, 1 a fact)

| Line | The words | Kind | Which |
| ---: | --- | --- | --- |
| 439 | `it is an instrument: a chain plays it (// lead plays NAME); through is for effects` | a word | its word for a part; its comment mark |
| 442 | `it is an effect: a chain goes through it (// lead through NAME); plays is for instruments` | a word | its word for a part; its comment mark |
| 1092 | `plug-in %s keeps crashing and has been stopped; Glicol's own sound plays in its place` | a fact | Glicol's engine, samples, own sound or version |

### `internal/live/capture.go` (2: 2 a word)

| Line | The words | Kind | Which |
| ---: | --- | --- | --- |
| 148 | `// %d live move` | a word | its comment mark |
| 154 | `// move %s %s` | a word | its comment mark |

### `internal/live/events.go` (2: 2 a word)

| Line | The words | Kind | Which |
| ---: | --- | --- | --- |
| 87 | `chains %s` | a word | its word for a part |
| 96 | `Glicol itself failed: %s` | a word | the language's name |

### `internal/modules/known.go` (2: 2 the program's own)

| Line | The words | Kind | Which |
| ---: | --- | --- | --- |
| 25 | `glicol` | the program's own | the Glicol module's name and ending, as the program knows it |
| 25 | `.glicol` | the program's own | the Glicol module's name and ending, as the program knows it |

### `internal/soundfile/midi.go` (2: 2 a word)

| Line | The words | Kind | Which |
| ---: | --- | --- | --- |
| 62 | `which chain the keys play` | a word | its word for a part |
| 204 | `//` | a word | its comment mark |

### `internal/export/export.go` (1: 1 a fact)

| Line | The words | Kind | Which |
| ---: | --- | --- | --- |
| 285 | `Glicol's own synth played in its place` | a fact | Glicol's engine, samples, own sound or version |

### `internal/live/feed.go` (1: 1 a word)

| Line | The words | Kind | Which |
| ---: | --- | --- | --- |
| 684 | `no chain called` | a word | its word for a part |

### `internal/live/fetch.go` (1: 1 a fact)

| Line | The words | Kind | Which |
| ---: | --- | --- | --- |
| 194 | `line %d: \%s is one of Glicol's own samples, so the one at %s is not fetched` | a fact | Glicol's engine, samples, own sound or version |

### `internal/live/samples.go` (1: 1 a fact)

| Line | The words | Kind | Which |
| ---: | --- | --- | --- |
| 80 | `there is no sample called \%s: the Sounds page lists Glicol's samples (\808bd, \808sd, \guitar…), and a bank in your samples folder is \bank, or \bank_2 for …` | a fact | Glicol's engine, samples, own sound or version |

### `internal/runner/pool.go` (1: 1 a word)

| Line | The words | Kind | Which |
| ---: | --- | --- | --- |
| 214 | `no chain called` | a word | its word for a part |

### `internal/songstate/songstate.go` (1: 1 a word)

| Line | The words | Kind | Which |
| ---: | --- | --- | --- |
| 118 | `.glicol` | a word | the ending of the language's files |

### `kit/songmodel/control.go` (1: 1 a fact)

| Line | The words | Kind | Which |
| ---: | --- | --- | --- |
| 223 | `, then from and to (node and number first, if not 0)` | a fact | a node is a thing of Glicol; another language may have none |

## Text the program prints or installs

### `cmd/susynth/susynth.1` (253: 209 a word, 35 a fact, 9 the program's own)

| Line | The words | Kind | Which |
| ---: | --- | --- | --- |
| 4 | `.TH SUSYNTH-GLICOL 1 "December 2026" "susynth" "User Commands"` | the program's own | the program's old name, SUSYNTH-GLICOL, in the page's heading: out of date |
| 6 | `susynth \- live\-code music in your terminal, in Glicol` | a word | the language's name |
| 10 | `.RI [ set.glicol ]` | a word | the ending of the language's files |
| 18 | `plays music written in Glicol, a language of audio chains: a name, a colon,` | a word | the language's name; its word for a part |
| 19 | `then nodes joined by` | a fact | a node is a thing of Glicol; another language may have none |
| 23 | `Write chains in its editor, press` | a word | its word for a part |
| 27 | `.B seq` | a word | its word for where notes are written |
| 30 | `The code runs in Glicol's own engine (Glicol 0.13.4, the one glicol.org runs, written in Rust and compiled` | a fact | glicol.org |
| 33 | `Each chain whose name does not start with` | a word | its word for a part |
| 38 | `Every change is tried first on a second, silent Glicol. Code Glicol cannot read,` | a word | the language's name |
| 39 | `and code that would make Glicol itself fail, is refused with a message in plain` | a word | the language's name |
| 43 | `.B seq` | a word | its word for where notes are written |
| 44 | `step turns amber as its note starts (the chain's name, where the step cannot be` | a word | its word for a part |
| 58 | `.BI render " set.glicol"` | a word | the ending of the language's files |
| 62 | `straight from Glicol's engine. A line for each plug-in then says what it did` | a fact | Glicol's engine, samples, own sound or version |
| 66 | `.BI check " [-listen] [-fetch] [-json] set.glicol..."` | a word | the ending of the language's files |
| 67 | `Say what Glicol would refuse, and exit 1 if anything. Given several sets, or a` | a word | the language's name |
| 69 | `.B .glicol` | a word | the ending of the language's files |
| 72 | `each set Glicol takes is also played for a few seconds, and one that is silent` | a word | the language's name |
| 78 | `plays, the chains heard, and each problem with its line and kind (error, warning` | a word | its word for a part |
| 81 | `.BI midi " set.glicol"` | a word | the ending of the language's files |
| 83 | `.B seq` | a word | its word for where notes are written |
| 84 | `nodes play to a Standard MIDI File: one track for each chain heard. Drums` | a fact | a node is a thing of Glicol; another language may have none |
| 88 | `.BR "midi \-json" " [\fIset.glicol\fR]"` | a word | the ending of the language's files |
| 95 | `.BI bench " set.glicol"` | a word | the ending of the language's files |
| 96 | `Time Glicol's side of a set, with no sound: starting its engine` | a word | the language's name |
| 101 | `.BI events " set.glicol"` | a word | the ending of the language's files |
| 103 | `happens on: the chains heard as they change, every note (its chain, MIDI note,` | a word | its word for a part |
| 107 | `.BI soak " set.glicol"` | a word | the ending of the language's files |
| 109 | `each block took against the time it had, dropouts, how long Glicol took, and` | a word | the language's name |
| 118 | `.BI "compose [\-o OUT.glicol] [\-over] [\-json] " song.plan` | a word | the ending of the language's files |
| 123 | `says so, and then it is kept beside the new one as song.1.glicol. With` | a word | the ending of the language's files |
| 135 | `.BI "hear [\-json] [\-all] [\-whole] [\-section NAME] " set.glicol` | a word | the ending of the language's files |
| 154 | `song.before.glicol, and ducks and moves written by hand stay.` | a word | the ending of the language's files |
| 162 | `sample there is, Glicol's own and the samples folder's, is measured: how it begins, how long it` | a fact | Glicol's engine, samples, own sound or version |
| 189 | `.B balance \fR[\fB\-w\fR] \fIset.glicol\fR` | a word | the ending of the language's files |
| 190 | `Render the set, read each chain's job from its name (kick, bass, keys, pad...) and say the // NAME level line that brings it to that job's level; \-w writes …` | a word | its word for a part; its comment mark |
| 193 | `Print chains that play chords, a bar each: a chain for each note, since a seq plays one at a time.` | a word | its word for a part; its word for where notes are written |
| 195 | `.B vary \fR[\fB\-w\fR] \fIset.glicol\fR` | a word | the ending of the language's files |
| 196 | `Write each line such as // bass every 4: 36 _ 48 _ into its chain: a seq of that many bars at speed 1/N, the chain's own bar first and the line's bar last. W…` | a word | its word for a part; its word for where notes are written; its comment mark |
| 199 | `Make a set of a MIDI file or a score file: what repeats becomes patterns and sections, the chords are named, and each part has a sound. \fIout\fR ends in .gl…` | a word | the ending of the language's files |
| 201 | `.BR export " \fB\-o\fR \fIout\fR \fIset.glicol\fR"` | a word | the ending of the language's files |
| 223 | `.BR web " [\fB\-o\fR \fIfile\fR] \fIset.glicol\fR"` | a word | the ending of the language's files |
| 224 | `Print the set as glicol.org can play it: each chain that plays the built\-in voice written in Glicol's own nodes (a saw for each vowel through three low\-pas…` | a fact | glicol.org |
| 226 | `.B convert \fIset.glicol\fR` | a word | the ending of the language's files |
| 227 | `Write the set's sound file (set.sound) from its state file: the mix as lines, each plug-in's saved sound as a state in the library. The song's wiring is copi…` | a word | its comment mark |
| 242 | `List Glicol's own samples by name, the sample banks found in the samples folder, and the aliases: names that` | a fact | Glicol's engine, samples, own sound or version |
| 243 | `code asks for and Glicol's samples lack, each playing the sample it means.` | a fact | Glicol's engine, samples, own sound or version |
| 247 | `downloads one. Glicol plays a bank with` | a word | the language's name |
| 265 | `.RB ( "/glicol/amp 0.2" ).` | the program's own | the OSC address /glicol |
| 301 | `with this page, then compile Glicol's engine for this computer.` | a fact | Glicol's engine, samples, own sound or version |
| 309 | `Compile Glicol's engine for this computer now, so the first launch starts at once.` | a fact | Glicol's engine, samples, own sound or version |
| 398 | `.B // master \-14 lufs` | a word | its comment mark |
| 408 | `Also write one WAV for each chain heard` | a word | its word for a part |
| 409 | `.RI ( set.CHAIN.wav ),` | a word | its word for a part |
| 413 | `Glicol's own sound, straight from its engine: no mixer and no limiter, so louder` | a fact | Glicol's engine, samples, own sound or version |
| 449 | `.B \-chains` | a word | its word for a part |
| 450 | `With no set: play copies of one chain together, more each time, and say how` | a word | its word for a part |
| 451 | `many Glicol plays at once on this computer (its slowest blocks within half` | a word | the language's name |
| 454 | `.BI \-chain " C"` | a word | its word for a part |
| 456 | `.BR \-chains ,` | a word | its word for a part |
| 457 | `the chain to copy, with N in its name: 'cN: sin 220 >> mul 0.01'.` | a fact | a line of Glicol code |
| 461 | `.BR \-chains ,` | a word | its word for a part |
| 462 | `how many cores Glicol plays the copies on (default 1; 0 is as a set is played` | a word | the language's name |
| 463 | `on this computer: a set with more chains than one core plays easily is shared` | a word | its word for a part |
| 497 | `A set is Glicol code. The short of it:` | a word | the language's name |
| 499 | `.B "kick: seq 60 60 60 60 >> bd 0.3"` | a fact | a line of Glicol code |
| 500 | `A chain that is heard, and so a track: a name, a colon, then nodes joined by` | a fact | a node is a thing of Glicol; another language may have none |
| 502 | `A chain can go on over lines that start with` | a word | its word for a part |
| 506 | `A chain whose name starts with` | a word | its word for a part |
| 508 | `is not heard by itself: other chains use it, as in` | a word | its word for a part |
| 511 | `.B "seq 60 _ 67 _"` | a word | its word for where notes are written |
| 529 | `Live input, from the system's default input, through Glicol: turn on` | a word | the language's name |
| 533 | `.B "// bpm 140"` | a word | its comment mark |
| 534 | `The tempo, in a comment on a line of its own: Glicol has no word for it. A set` | a word | the language's name |
| 537 | `.B "// glicol: fixed"` | a fact | Glicol's engine, samples, own sound or version |
| 542 | `filter as Glicol fixed them in December 2026. Without it they filter as every` | a word | the language's name |
| 552 | `.B "// glicol: 0.13.5"` | a fact | Glicol's engine, samples, own sound or version |
| 553 | `Has Glicol 0.13.5's own engine play the set, so it sounds as it does on that` | a fact | Glicol's engine, samples, own sound or version |
| 555 | `it a set is played by Glicol 0.13.4, the release glicol.org runs. 0.13.5 is` | a fact | glicol.org |
| 561 | `.B "beat: seq 60 _ 60 60 >> sp \e808bd"` | a fact | a line of Glicol code |
| 564 | `plays one of Glicol's own samples (the ones glicol.org loads), which come` | a fact | glicol.org |
| 566 | `the same name. A few names that code asks for and Glicol's set lacks play the` | a fact | Glicol's engine, samples, own sound or version |
| 569 | `The Sounds page lists every node and sample, with an example that plays as it is.` | a fact | a node is a thing of Glicol; another language may have none |
| 570 | `Enter plays two bars of the example, made by Glicol on the side; i puts it in the set.` | a word | the language's name |
| 572 | `takes a number or a chain, as in` | a word | its word for a part |
| 577 | `Effects Glicol has no node for are built in (times in beats, frequencies in` | a fact | a node is a thing of Glicol; another language may have none |
| 578 | `Hz), and comments put chains through them and make buses:` | a word | its word for a part |
| 580 | `.B "// keys through reverb room 0.8 mix 0.5"` | a word | its comment mark |
| 581 | `The chain's sound goes through an effect, with its options as words and` | a word | its word for a part |
| 585 | `.B "// bus space reverb room 0.9"` | a word | its comment mark |
| 586 | `A bus: an effect chains share, on a track of its own.` | a word | its word for a part |
| 587 | `.B "// bus hall through NAME"` | a word | its comment mark |
| 590 | `.B "// keys sends 0.4 to space"` | a word | its comment mark |
| 591 | `40% of the chain's sound, after its own effects and as its fader leaves it,` | a word | its word for a part |
| 594 | `.B "// pad ducks under kick 0.7 release 0.3"` | a word | its comment mark |
| 595 | `The chain is turned down, by 70% at most, each time the other plays, and comes` | a word | its word for a part |
| 600 | `input): the effect listens to the chain named in place of its own input.` | a word | its word for a part |
| 602 | `.B "// section verse 8 bars: drums bass keys"` | a word | its comment mark |
| 603 | `A song: its sections play in turn, each with the chains it names` | a word | its word for a part |
| 606 | `.B "// song repeat"` | a word | its comment mark |
| 621 | `.B "// chorus tempo 132"` | a word | its comment mark |
| 623 | `after it is back at the set's. Glicol is started afresh on that bar line, so a` | a word | the language's name |
| 626 | `begins its sweep again and an echo inside a chain is cut there.` | a word | its word for a part |
| 628 | `.B "// chorus level +2 dB"` | a word | its comment mark |
| 629 | `Every chain in the section that much louder or quieter while it plays (\-40 to +12 dB).` | a word | its word for a part |
| 631 | `.B "// chorus key +3"` | a word | its comment mark |
| 633 | `.B seq` | a word | its word for where notes are written |
| 639 | `.B "// swing 58"` | a word | its comment mark |
| 642 | `.B "// swing 58 16"` | a word | its comment mark |
| 644 | `.B "// hat swing 66"` | a word | its comment mark |
| 645 | `is one chain's own. The code keeps its straight steps.` | a word | its word for a part |
| 647 | `.B "// humanise 8 level 20"` | a word | its comment mark |
| 651 | `.B "// lead vel 100 \- 60"` | a word | its comment mark |
| 652 | `How hard each note of the chain's` | a word | its word for a part |
| 653 | `.B seq` | a word | its word for where notes are written |
| 658 | `.B "// lead len 0.5 \- 2"` | a word | its comment mark |
| 659 | `How long each note is held, in steps of the seq.` | a word | its word for where notes are written |
| 661 | `.B "// move 16 level pad 0.5 over 4"` | a word | its comment mark |
| 668 | `.B "// move 32 snapshot chorus"` | a word | its comment mark |
| 671 | `.B "// master \-14 lufs peak \-1"` | a word | its comment mark |
| 674 | `.B "// title Night Drive"` | a word | its comment mark |
| 676 | `.B "// artist"` | a word | its comment mark |
| 678 | `.BR "// album" :` | a word | its comment mark |
| 681 | `.B "// record \etake 4 beats"` | a word | its comment mark |
| 687 | `.B "// record \eriff 8 beats from lead"` | a word | its comment mark |
| 688 | `A bounce: the chain's own sound, as Glicol makes it, recorded into a sample,` | a word | the language's name; its word for a part |
| 691 | `.B "// fit \eguitar 4 beats"` | a word | its comment mark |
| 697 | `.B "// midi cc 74 sets ~cut 200 4000"` | a word | its comment mark |
| 698 | `A knob, or a fader of the MIDI device, moves a number in the code over that range (the node` | a fact | a node is a thing of Glicol; another language may have none |
| 700 | `.B "// midi note 36 next section"` | a word | its comment mark |
| 702 | `.B "// midi note 37 toggles drums"` | a word | its comment mark |
| 703 | `mutes and unmutes a chain;` | a word | its word for a part |
| 704 | `.B "// midi cc 20 level drums"` | a word | its comment mark |
| 706 | `.B "// midi cc 21 filter bass"` | a word | its comment mark |
| 707 | `are a chain's fader and filter.` | a word | its word for a part |
| 709 | `.B "// midi notes play lead"` | a word | its comment mark |
| 710 | `The notes that come in, from the MIDI device or a controller, are the chain's:` | a word | its word for a part |
| 711 | `on Glicol's own synth, four at once, through the chain's effects (the voices are` | a fact | Glicol's engine, samples, own sound or version |
| 712 | `added to the code Glicol takes, not to the set), or on the plug-in or SFZ` | a word | the language's name |
| 713 | `instrument the chain plays.` | a word | its word for a part |
| 715 | `.B "// link bpm 128"` | a word | its comment mark |
| 717 | `.B "// bpm link"` | a word | its comment mark |
| 723 | `Each of these writes into the set, as Glicol and comments, so the code is still` | a word | the language's name |
| 724 | `the song and still plays on glicol.org (where the comments are only comments).` | a fact | glicol.org |
| 733 | `.BR seq 's` | a word | its word for where notes are written |
| 734 | `notes, its notes one after another; elsewhere, chains of their own.` | a word | its word for a part |
| 738 | `transpose the cursor's chain, or the selected chains, a semitone.` | a word | its word for a part |
| 741 | `The swing and humanise of the set or of one chain.` | a word | its word for a part |
| 749 | `saves the cursor's chain, with the chains it uses, as a preset of your own.` | a word | its word for a part |
| 752 | `The chain panel: the cursor's chain beside the code, with the keys. Its sound, level, effects in` | a word | its word for a part |
| 763 | `s slices it for a chain and r records a new one.` | a word | its word for a part |
| 766 | `The tools menu: a set from a MIDI file, a song split into stems, the set written for glicol.org,` | a fact | glicol.org |
| 771 | `section, a row a chain. Space puts a chain in or out of a section; + and \-` | a word | its word for a part |
| 775 | `.B // section` | a word | its comment mark |
| 780 | `.B // move` | a word | its comment mark |
| 790 | `Run the cursor's chain alone, and solo it.` | a word | its word for a part |
| 794 | `.B // master` | a word | its comment mark |
| 798 | `.I .glicolpack` | the program's own | the pack file ending .glicolpack |
| 813 | `side and the MIDI settings beside them (the chain the keys play, the output,` | a word | its word for a part |
| 819 | `.B // midi` | a word | its comment mark |
| 835 | `Which chain the keys play: it writes` | a word | its word for a part |
| 836 | `.BR "// midi notes play CHAIN" .` | a word | its word for a part; its comment mark |
| 840 | `as the chain's` | a word | its word for a part |
| 841 | `.BR seq ,` | a word | its word for where notes are written |
| 844 | `line. Every take is kept in a comment above the chain` | a word | its word for a part |
| 845 | `.RB ( "// lead take 1: ..." ),` | a word | its comment mark |
| 846 | `with the notes the chain had before as take 0;` | a word | its word for a part |
| 854 | `.B // midi` | a word | its comment mark |
| 869 | `.B "// lead plays Surge XT"` | a word | its comment mark |
| 870 | `The chain` | a word | its word for a part |
| 872 | `notes play the instrument in place of Glicol's synth. The synth after the` | a fact | Glicol's engine, samples, own sound or version |
| 873 | `.B seq` | a word | its word for where notes are written |
| 877 | `is only Glicol's own sound's, which plays until the plug-in has loaded, or if it` | a fact | Glicol's engine, samples, own sound or version |
| 878 | `will not. The plug-in's level is the chain's fader (0 to 1.5) and its own` | a word | its word for a part |
| 881 | `.B "// lead through Valhalla Room"` | a word | its comment mark |
| 882 | `The chain's sound goes through the effect. More lines add more effects, in order.` | a word | its word for a part |
| 884 | `.B "// lead plays Surge XT preset Warm Pad"` | a word | its comment mark |
| 887 | `Each name is one copy of a plug-in: the first line that names one, on a chain` | a word | its word for a part |
| 891 | `controls; a line that names several chains gives each its own copy, and a set` | a word | its word for a part |
| 892 | `line that names the plug-in sets them all. To give several chains one effect,` | a word | its word for a part |
| 895 | `.B "// lfo ""Surge XT"" ""Cutoff"" sine 4 beats depth 0.3"` | a word | its comment mark |
| 908 | `.B // set` | a word | its comment mark |
| 910 | `move with the first. Written without the // it works from the set's sound file.` | a word | its comment mark |
| 914 | `.B "// keys plays sfz piano"` | a word | its comment mark |
| 915 | `The chain's notes play an SFZ instrument on the built-in player, in place of` | a word | its word for a part |
| 916 | `Glicol's synth: one installed with` | a fact | Glicol's engine, samples, own sound or version |
| 922 | `.B "// time 3/4"` | a word | its comment mark |
| 923 | `The time signature of the whole set: a seq, a section and the chords go by bars of that many` | a word | its word for where notes are written |
| 926 | `.B "// chords Gm Eb Cm D"` | a word | its comment mark |
| 928 | `first they are that section's. A chain follows them:` | a word | its word for a part |
| 929 | `.B "// bass follows roots"` | a word | its comment mark |
| 931 | `.BR "// keys arp up 16ths 2 octaves" ,` | a word | its comment mark |
| 932 | `.BR "// pad strum 20ms" .` | a word | its comment mark |
| 933 | `The chain gives the rhythm, the height and the sound.` | a word | its word for a part |
| 935 | `.B "// lead in chorus: hook, up 12, double speed, from bar 5, stop 2 beats early"` | a word | its comment mark |
| 936 | `What a chain plays in a section, or in all: a pattern` | a word | its word for a part |
| 937 | `.RB ( "// pattern hook 2 bars: 67 _ 70 _" ),` | a word | its comment mark |
| 940 | `.B "// fit \etake 4 beats to 16ths"` | a word | its comment mark |
| 944 | `.B "// chop plays slices of \etake"` | a word | its comment mark |
| 945 | `The chain's notes play the sample's slices, one for each of its hits, from note 60 up; 8 slices` | a word | its word for a part |
| 948 | `.B "// bass slide 0.1"` | a word | its comment mark |
| 953 | `.B "// drummer drill, busy 0.6, fill every 8"` | a word | its comment mark |
| 954 | `A part for every chain named as a drum (kick, snare, clap, hat, openhat, perc, or drums for a` | a word | its word for a part |
| 959 | `.B "// hook sings ah ee \- oh"` | a word | its comment mark |
| 960 | `A vowel for each note of a chain that plays the built\-in voice; \- holds the one before.` | a word | its word for a part |
| 962 | `.B "// hook plays voice ah oh ee"` | a word | its comment mark |
| 963 | `The built-in singer sings the chain's notes: the vowels named, one a note in turn` | a word | its word for a part |
| 988 | `.B // set` | a word | its comment mark |
| 990 | `.BR // ,` | a word | its comment mark |
| 1005 | `.B // NAME gain +6 dB` | a word | its comment mark |
| 1006 | `makes a chain louder or quieter, from \-24 to +24 dB, on top of its fader: how an` | a word | its word for a part |
| 1007 | `instrument the chain plays is lifted, since a mul there is not heard.` | a word | its word for a part |
| 1026 | `The notes Glicol's` | a word | the language's name |
| 1027 | `.B seq` | a word | its word for where notes are written |
| 1028 | `nodes play can go out as they are heard: to a MIDI output (one channel for each` | a fact | a node is a thing of Glicol; another language may have none |
| 1036 | `.B "/glicol/amp 0.2"` | the program's own | the OSC address /glicol |
| 1037 | `sets the first number of the chain` | a word | its word for a part |
| 1039 | `.B "/glicol/f/1/0 900"` | the program's own | the OSC address /glicol |
| 1040 | `sets number 0 of node 1 of` | a fact | a node is a thing of Glicol; another language may have none |
| 1043 | `.B "/glicol ~f 1 0 900"` | the program's own | the OSC address /glicol |
| 1044 | `is the same. The number lasts until the code sets that node again.` | a fact | a node is a thing of Glicol; another language may have none |
| 1064 | `.B "/chain/bass/gain 4, /song/bpm 122, /sample/guitar/fit 8 beats"` | the program's own | the OSC address /chain, which holds the word for a part |
| 1065 | `What the chain, song and sample panels do: /chain/NAME/ then gain, plays, through, bypass, send,` | the program's own | the OSC address /chain, which holds the word for a part |
| 1088 | `.B .glicol` | a word | the ending of the language's files |
| 1093 | `With a track chosen (Alt+c), Enter goes into its steps: its seq a cell a word, to edit. Left and` | a word | its word for where notes are written |
| 1096 | `change rewrites the seq in the code. e puts the cursor on the chain, and p opens its panel.` | a word | its word for a part; its word for where notes are written |
| 1103 | `Plug-ins, the arrangement, automation, the MIDI device, or (0) nothing; c the chain` | a word | its word for a part |
| 1110 | `The chain panel, the song panel, the sample panel, and the tools menu (see MAKING A TRACK).` | a word | its word for a part |
| 1113 | `The cursor's chain: its level down or up, its filter closed or opened (Alt+< and Alt+> further).` | a word | its word for a part |
| 1129 | `Run the cursor's chain alone; solo it.` | a word | its word for a part |
| 1135 | `Open Tracks, the piano roll, the Mixer, the log, the MIDI device, or the chain, song or` | a word | its word for a part |
| 1142 | `.BR "// move 2 level bass 0.5 over 1" ,` | a word | its comment mark |
| 1153 | `Mix in the next set beside the one playing, its chains muted until brought in; fade` | a word | its word for a part |
| 1209 | `.I .glicol` | a word | the ending of the language's files |
| 1216 | `.IR song.glicol :` | a word | the ending of the language's files |
| 1228 | `.I .glicol` | a word | the ending of the language's files |
| 1235 | `.I ~/.cache/susynth/glicol/` | a word | the language's name |
| 1236 | `Glicol's engine compiled for this computer (macOS:` | a fact | Glicol's engine, samples, own sound or version |
| 1237 | `.IR ~/Library/Caches/susynth/glicol/ ).` | a word | the language's name |
| 1280 | `susynth examples/first.glicol` | a word | the ending of the language's files |
| 1284 | `Render a minute, with a WAV for each chain:` | a word | its word for a part |
| 1288 | `susynth render \-stems \-seconds 60 set.glicol` | a word | the ending of the language's files |
| 1297 | `susynth check set.glicol` | a word | the ending of the language's files |
| 1298 | `susynth soak \-seconds 600 \-edit 4s set.glicol` | a word | the ending of the language's files |
| 1303 | `.B // master` | a word | its comment mark |
| 1308 | `susynth render \-seconds 90 \-o song.flac song.glicol` | a word | the ending of the language's files |
| 1309 | `susynth render \-master \-16 \-o song.mp3 song.glicol` | a word | the ending of the language's files |
| 1327 | `susynth send /chain/bass/gain 4` | the program's own | the OSC address /chain, which holds the word for a part |
| 1336 | `susynth import \-o song.glicol song.mid` | a word | the ending of the language's files |
| 1337 | `susynth export \-o song.mid song.glicol` | a word | the ending of the language's files |
| 1341 | `The README, for a guide from a first chain to a finished song; the Help page in` | a word | its word for a part |
| 1342 | `the program, for every key; the Glicol language: https://glicol.org` | a fact | glicol.org |

### `cmd/susynth/agents.txt` (11: 8 a word, 2 a fact, 1 the program's own)

| Line | The words | Kind | Which |
| ---: | --- | --- | --- |
| 1 | `FOR AN AGENT MAKING MUSIC WITH SUSYNTH-GLICOL` | the program's own | the program's old name, susynth-glicol: out of date |
| 11 | `song.glicol   what it is: code, playable at every moment, and the user's to keep` | a word | the ending of the language's files |
| 43 | `rest alone. Or write its lines in song.glicol yourself: anything a set can say, you` | a word | the ending of the language's files |
| 45 | `nodes). Then susynth hear song.glicol.` | a fact | a node is a thing of Glicol; another language may have none |
| 59 | `susynth check song.glicol                    nothing is wrong` | a word | the ending of the language's files |
| 60 | `susynth hear -all song.glicol                nothing is there that you did not mean` | a word | the ending of the language's files |
| 61 | `susynth render -o song.wav song.glicol       one file: .wav, .flac or .mp3` | a word | the ending of the language's files |
| 76 | `// bass ducks under kick 0.4 release 0.1. Its level is strong already. A sine is only` | a word | its comment mark |
| 81 | `- Glicol: a seq is one bar however many steps it has; a synth's attack and decay are` | a word | the language's name; its word for where notes are written |
| 82 | `how long its note is; a mul does nothing to an instrument (// NAME gain).` | a word | its comment mark |
| 83 | `Keep the line // glicol: fixed.` | a fact | Glicol's engine, samples, own sound or version |

### `cmd/susynth/mixing.txt` (10: 10 a word)

| Line | The words | Kind | Which |
| ---: | --- | --- | --- |
| 3 | `nothing is in the way. Put each line in the set above the chain it names, with your own` | a word | its word for a part |
| 4 | `chain's name in it.` | a word | its word for a part |
| 7 | `// keys level 0.5                              half as loud` | a word | its comment mark |
| 11 | `// master -14 lufs                            finished; -20 leaves room for a voice` | a word | its comment mark |
| 18 | `// keys through eq mid -0.2 mid_freq 1000` | a word | its comment mark |
| 21 | `// bass ducks under kick 0.4 release 0.1      the bass dips 4 dB for each kick` | a word | its comment mark |
| 25 | `// keys through filter low_cut 120            for all but the kick and the bass` | a word | its comment mark |
| 26 | `// keys through eq mid -0.2 mid_freq 300      then a little out of the chords and pads` | a word | its comment mark |
| 31 | `// kick through compressor threshold 0.2 slope_above 0.25 clamp_time 0.02 relax_time 0.08` | a word | its comment mark |
| 51 | `More than one effect on a chain is one line for each, in order.` | a word | its word for a part |
