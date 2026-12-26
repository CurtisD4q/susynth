# What a file from a stranger can do

People send each other songs. A song is code, and it comes with sounds, a mix and the
settings of plug-ins. This page takes each thing susynth reads that somebody else may
have made, and says what it can do, what stops it, and where that is.

It is about susynth on 25 December 2026, on Linux. Where a row gives a line, it is that
line of commit `ef29f5e`; a row changed since names the function.

**This page is not the whole of the report.** It says which guards are there, not that
each is enough. Some of what was found is not here, and no row is marked for it: the
owner has it, and it belongs here when it is mended.

## What is asked of each

1. Can it write, read or delete outside its own folder?
2. Can it reach the network without the person being asked?
3. Can it run a program?
4. Can it stop susynth, fill the disk or the memory, or hold up the sound?

## The table

| What is read | What it can do | What stops it | Where |
|---|---|---|---|
| A set's Glicol | Make sound. It is run by an engine with no files and no network | The engine is WebAssembly, and is given no folder, no argument and no socket. It may take 512 MB | `internal/glicolvm/vm.go`, `maxPages` and `New` |
| A set's size | Take time to read | 1 MB at most, wherever a set or a plan is opened | `internal/paths/paths.go`, `ReadSet` |
| A set's JavaScript | Work out code, and ask for samples from the web. It has no files, no network and no programs | It runs in the Glicol module's own sandbox: 512 MB, and 10 seconds for an answer, whatever it is doing. The module itself stops it after 2 seconds where it can | `internal/modhost/host.go`, `start`, `ask` |
| A set's `//` comments | Name parts, sections, plug-ins, samples, instruments. Numbers may be absurd | A number out of its range is refused with its line, or held to the range | `kit/songmodel/song.go:151`, `:251`, `takes.go:84`, `moves.go:214` |
| `// NAME plays PLUG-IN` | Start a plug-in **that is installed** | It is found by name in the list of those installed. A path in a set starts nothing | `internal/plughost/session.go:279` |
| A plug-in's saved sound, in a set, a state, a pack or the library | Be given to the plug-in, which is a native program with the person's rights | The plug-in runs in another process, so a crash is not susynth's. What it does with the bytes is up to it | `internal/plughost/client.go` |
| The words of any of these | Be shown in a terminal | Control characters are left out, in the editor and in what the commands print | `cmd/susynth/plain.go`, `clean.Line` |
| A state file | Set the mix, the view and the undo history | 32 MB at most; 1 MB of undo. Numbers are held to what the mixer takes | `internal/songstate/songstate.go:34`, `:38`, `:138` |
| A sound file | Set the mix and name saved sounds in the library | 4 MB at most. A name must stay in the library's folder | `internal/soundfile/soundfile.go:82`, `:311` |
| A pack: its files | Be unpacked in the sets, samples and library folders | Every name must be a plain one of a kind a pack holds. No links. 32 MB for one, 512 MB for all, 2,000 files | `internal/songpack/songpack.go:38`-`41`, `:192`, `:261` |
| A pack: files that are there already | Nothing: they stay as they are. New samples may have names that other sets play | A set of the same name gets another; samples and sounds that differ are said and not written over. Names that play another sound now are said too | `internal/songpack/songpack.go`, `Unpack`; `internal/ui/pack.go`, `nowOthers` |
| A plan (`.plan`) | Say what a song is meant to be | 256 KB at most. What it says of itself is quoted, so it cannot steer the terminal | `kit/plan/plan.go:154` |
| A score file | Become a set | 4,096 bars and 500,000 notes at most | `kit/score/song.go`, `MostBars`, `MostNotes` |
| A MIDI file | Become a set | 4,096 bars, 500,000 notes and 1,024 parts at most; one that is cut short is refused | `internal/midi/read.go`, `ReadSMF` |
| A sample | Be decoded, and played | 32 MB for a file, 50,000 files, and 256 MB of sound kept at once. A file is decoded a piece at a time, and one that is longer than can be kept (12 minutes, or 6 in stereo) is refused as soon as that much of it is read, whatever its header says. One that takes long to read is read beside the playing. The sounds of one set must fit in an engine's 512 MB together. Only files are read | `internal/synth/samples.go`, `maxSampleTotal`; `internal/synth/sounds.go`, `layer`; `internal/live/samples.go`, `maxTogether`, `soundsFor` |
| An SFZ instrument | Name other files, which are read as sounds or as SFZ text | Only files are read: no device and no pipe. An `#include` may go 8 deep and 20,000 files; the text may come to 16 MB, with 10,000 `#define` names, 100,000 regions (400,000 in one set) and 4 million opcodes given to them. A file that is no sound is an error that does not say what was in it | `internal/synth/sfz.go`, `sfzReader`, `maxSFZText` and those beside it |
| A sample fetched from the web | Be kept in the samples folder, under the name the set gave it | The person is asked about each site, with how many samples, and again when a site sends on to another. The name is letters, digits and `_`. 32 MB, 30 seconds, and it must be a sound. 500 samples or 1 GB before susynth is started again. Only a sample that is still what was fetched is ever replaced | `internal/live/fetch.go`, `internal/live/fetched.go` |
| A library of samples or an instrument that susynth offers | Be unpacked in the samples folder | It comes only from the list built into susynth. Names that leave the folder are passed over or refused; 8 GB at most | `internal/packs/packs.go:60`, `:142`, `internal/instruments/instruments.go:125`, `:235` |
| OSC, when it is on | Play notes, set numbers in the code, start and stop a recording | Off until it is turned on, and then only from this computer (`127.0.0.1`). A bundle may go 8 deep | `internal/ui/outputs.go:48`, `internal/osc/in.go:46` |
| Link, when it is on | Set the tempo, and start and stop, from **any computer on the network**. That is what Link is | Off until it is turned on. A tempo out of range is refused; 1,024 peers and 64 sessions are remembered | `internal/link/codec.go:214`, `internal/link/node.go:22`, `:23` |
| `susynth mcp` | Write songs for an agent | It keeps to one folder | `cmd/susynth/mcp.go:75` |
| A module's `module.json` | Say which files are the module's | 64 KB, 64 MB for a file, and a checksum for each. Taking a module away never follows a link | `internal/modules/modules.go:40`, `:41`, `:245`, `:446` |
| A module's reader and expander | Read a set's text and answer | A sandbox with a clock and no more: no files, no arguments, no network. 512 MB, 10 seconds for an answer, 32 MB for one. One that stops is started again for the next text, up to six times in ten minutes | `internal/modhost/host.go`, `start`, `ask`, `revive` |
| A module's engine | Make the sound. One that never answers is silence | The same sandbox. The person hears silence, and what is wrong is said | `internal/modhost/conduct.go:23`-`26`, `internal/modengine/modengine.go:99` |
| A module's samples | Be played by name | 4,096 of them, 32 MB for one, and plain names only | `internal/modsamples/modsamples.go:28`, `:49` |
| A module's helper | **Anything the person can do.** It is a program | The person: `modules add` says so before it is added. It must be the file that was added, by its checksum | `internal/fxhost/modules.go`, [modules.md](../modules.md) |

## The four questions

**Outside its own folder.** A set can make susynth *read* a sound or an SFZ file anywhere
the person can read, because `// NAME plays sfz PATH` takes a path. What is in a file that
is no sound is not shown or sent. A pack writes in three folders and in no other.

**The network.** Nothing is fetched until the person has said yes to the site. The yes is
for the site and not for the set, and it is kept: a later set from somebody else may use it.

**Programs.** A set starts no program but the plug-ins it names, out of those installed. Two
things run with the person's own rights and are trusted by being installed: a plug-in, and a
module's helper.

**Stopping susynth.** The limits there are, are in the table.

## What was tried and did nothing

Each of these was made and given to a built susynth, on its own computer and with folders
of its own.

* Packs with names that go up (`../`), begin at the root, use `\`, are links, or come twice.
  Nothing was written outside, and nothing that was there changed.
* State files with views, filters, tempos, undo and plug-ins far out of range, opened in the
  editor. It went on answering.
* Song comments with numbers of all sizes: a section of a billion bars, a tempo of 0, a swing
  of a million. Each was refused with its line, or held to its range.
* `loop {}` in a `meta` script, a delay of 1e9 seconds, chains that refer to each other.
* A plug-in named by a path to a file in `/tmp`: said to be not installed, and not started.
* Plans of 300 KB, of 30,000 lines, and of every byte there is.
* Modules that say escape codes about themselves: refused when added.
* 23,200 Link packets with made-up peers and beats at the ends of a 64-bit number, on the
  machine's own network: 8% of a core, 100 MB, and the tempo did not move.
* 23,200 OSC messages, with NaN, wrong types, unknown addresses and escape codes, with a
  recording started and stopped: it went on answering keys.

## The tests

New here, each in a file of its own:

| Test | What it holds to |
|---|---|
| `internal/songpack` `FuzzUnpack` | Whatever a pack's files are called, they land in the three folders, and what was there stays |
| `internal/live` `FuzzWantedSample` | A sample that may be fetched has a name that is a file in the samples folder itself, and the site asked about is the site it comes from |
| `internal/link` `TestMadeUpPeers…` | Made-up peers and sessions are bounded, and the tempo stays in range |
| `internal/songstate` `FuzzRead` | Any state that reads gives a mix whose sound is made of numbers |
| `internal/soundfile` `FuzzParse` | Every library name a sound file gives is inside the library, and merging it loses no line of the set |
| `internal/synth` `FuzzSFZText` | Any SFZ text gives an instrument or an error |
| `kit/songmodel` `FuzzComments` | Any comments give a song or faults with lines |

There were fuzz tests already for modules, a reader's answers, the Glicol engine's input, a
module's samples, MIDI files, VST3 presets, OSC, Link's packets, sounds, a pack's opening,
plans and scores. They were left as they are.

To run one for longer:

```sh
go test ./internal/songpack -run xxx -fuzz '^FuzzUnpack$' -fuzztime 10m
```

## What was not tried

* macOS and Windows.
* What plug-ins do with a hostile saved sound. That is each plug-in's own code.
* The decoders outside susynth that make an MP3 (`ffmpeg`, `lame`): they are given
  susynth's own sound, never the stranger's file.
* PipeWire, JACK and ALSA, which take only sound from susynth.
