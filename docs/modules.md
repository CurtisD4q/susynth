# Making a module

A module is a folder that a person adds to susynth and takes away again, without building
susynth. It holds one file that says what the module is, `module.json`, and the files that
file names. susynth takes a module from a folder on the same computer and fetches none
itself.

**susynth holds no language of its own.** Until a language module is added it plays nothing,
and says what to add. If you came here to play and not to make a module, you need the Glicol
module and nothing else on this page:

```sh
git clone https://github.com/CurtisD4q/susynth-glicol-module
susynth modules add susynth-glicol-module
```

If you came to make one, know before you start that a language of yours gives **notes**, and
susynth, or voices that the module brings ([voices.md](voices.md)), make the sound of them. It can be a
WebAssembly file that susynth shuts in ([A language's reader](#a-languages-reader)), or run in a program beside susynth ([A language in a
helper](#a-language-in-a-helper)). Only Glicol makes its own sound inside susynth. To write a module in another language than Go,
[lines.md](lines.md) has every line and byte that crosses.

This guide was written from the code at commit `8286a06` and brought up to `1ffca1b`
(24 December 2026), when a language module was built from this guide alone, by someone who
had not seen the program's code, and then broken on purpose. What that trial found is in
[Build one, start to finish](#build-one-start-to-finish) and [When it goes
wrong](#when-it-goes-wrong). Every command in it was run again, and every message in its
tables seen again, at `81ad0ee` (25 December 2026), with the Glicol module at 0.4.0. The last
section names the file each part was taken from.

Two words used throughout: the **kit** is susynth's `kit/` folder, the Go packages a module
is written with (they are public, and hold nothing of any one language); a **set** is a file
of music in a language, such as `song.glicol`.

## What a module can bring

| What | Listed in `files` as | What it is | Is it run? |
| --- | --- | --- | --- |
| A language's reader | `reader` | a WebAssembly file that reads a set's text: its parts, its comments, its samples, what is wrong in it | yes, shut in a sandbox inside susynth |
| A helper | `helper-linux-amd64`, `helper-linux-arm64`, … (one for each kind of computer) | a program that runs beside susynth and makes the sound of effects, or is that and a language | yes, as a program like any other, **not** shut in |
| A language's engine | `engine`, and `engine-0-13-5` for another version a set can ask for | a WebAssembly file that plays a set | yes, shut in, but so far only the Glicol module's: see [What is not built yet](#what-is-not-built-yet) |
| Samples | `samples` | a zip archive of FLAC files, each named for its sample (`kick.flac`) | no: it is only read |

A module has one `kind`, which is `language`, `effects` or `both`:

- a **language** must have a `reader`, and must say the endings of its files (`extensions`);
- **effects** must have at least one helper program, and may not have `extensions`;
- **both** is a language and effects in one helper program. It must have at least one helper and
  must say its `extensions`, and it has no `reader`: susynth runs nothing of such a language inside
  itself. It is of form 2 (`"susynth": 2`), and susynth 2.0.3 and earlier refuse it as written
  for a later susynth. A module of the other kinds goes on saying `1`, so that they take it.

Any kind may list other files too. The Glicol module is a language that lists a `reader`,
an `expander` (what runs a set's JavaScript), an `engine`, an `engine-0-13-5` and `samples`.

## module.json

```json
{
  "susynth": 1,
  "name": "taps",
  "kind": "language",
  "version": "0.1.0",
  "about": "Knocks on a door.",
  "license": "MIT",
  "source": "https://example.org/taps",
  "extensions": [".taps"],
  "files": {
    "reader": { "name": "reader.wasm", "sha256": "…" }
  }
}
```

| Field | Needed | What it holds | What susynth accepts |
| --- | --- | --- | --- |
| `susynth` | yes | the form `module.json` is written in | `1`, or `2`, which `both` needs. A higher number is refused as written for a later susynth; a missing one is refused |
| `name` | yes | the module's name, and the name of its folder once added | a small letter, then small letters, digits and `-`, 40 characters at most |
| `kind` | yes | what the module is | `language`, `effects` or `both` |
| `version` | yes | the module's own version | a letter or digit, then letters, digits, `.`, `+` and `-`, 40 characters at most |
| `about` | no | a line for the person, shown by `susynth modules` | one line, 200 characters at most |
| `license` | no | the module's licence | one line, 80 characters at most |
| `source` | no | where the module comes from | one line, 200 characters at most |
| `extensions` | a language, and both: yes; effects: must be absent | the endings of the language's files | 1 to 8, each a `.` then 1 to 15 small letters or digits |
| `voices` | no | that the helper sounds the notes of its language too: see [voices.md](voices.md) | `true` or `false`, and only where `kind` is `both` |
| `needs-also` | no | words for what was added to that interface later, which the module cannot do without | a list of words, each of small letters, digits and `-`. One that this susynth does not know refuses the module as needing a later one |
| `needs` | no | the least [interface](#the-interface-and-its-number) susynth has to have for it | a number from 1. One that needs more than this susynth has is refused as needing a later one |
| `files` | yes | the module's files, by what each is for | 1 to 16 entries |

Each entry of `files` has a key, which says what the file is for, and two fields:

| Part | What susynth accepts |
| --- | --- |
| the key (`reader`, `helper-linux-amd64`, `samples`) | a small letter, then small letters, digits and `-`, 40 characters at most |
| `name` | the file's name in the module's folder: letters, digits, `.`, `_` and `-`, 80 characters at most, starting with a letter or digit, with no `..` in it, and not `module.json`. No folders. Two entries may not name the same file, whatever the case of its letters |
| `sha256` | the SHA-256 of the file, 64 small hex digits (`sha256sum reader.wasm` prints it; capital letters are refused). **Needed for a helper program, and for an engine if it is to be loaded.** For any other file it may be left out; where it is given, it is checked |

**A field susynth does not know** does not stop the module: a later susynth may know it. `modules add` and `susynth
modules` say which it is, as it may be a slip. One that begins with `x-` is yours, and nothing is said of it. In `files`, whose
programs are run, only `name` and `sha256` are taken.

**Sizes.** `module.json` may be 64 KiB at most, and each file 64 MiB at most. Every file must
be a plain file: a link, a folder or a device is refused.

**Two languages, one ending.** If two added language modules claim the same file ending, the
first by name has it, and `susynth modules` says so. Sets are played with the module named
`glicol`, whatever other module claims `.glicol`.

**The name is in three places, and they must agree:** `name` in `module.json`, the `Name` the
reader gives in its `Describe`, and the folder in the modules folder (which `add` names for
you). The reader's `Extensions` must each be among `extensions` in `module.json` too. `add`
does not look inside the reader, so a disagreement shows only at `modules check NAME`.

## The interface and its number

All that a module and susynth agree on is one interface with one number, now **1**: `module.json`, the questions
of `kit/modwire`, and the lines and the memory of a helper. The number goes up when something in it is taken away or comes
to mean something else, and never for what is added. How something is added, and what each side does with what it does not know, is in
[the interface's page](design/module-interface-1.md). What it was as it was given out is written down in `kit/testdata/interface-1`. Two small modules
built to it are kept as files in `internal/frozen`, with a set and what it gave: every susynth has to get the same from them.

- **susynth says its number**: `"interface": 1` in the `describe` question, and the environment variable `SUSYNTH_INTERFACE=1` to a helper.
- **A language says its own** in its answer to `describe`, as `"interface": 1`. In Go, `kit/modwire` does it, and a reader that wants to know
  susynth's has a method `AskedBy(number int)` (`lang.AskedBy`).
- **Names in JSON are in small letters**, with `_` between words. Modules from before wrote some with capitals (`CommentMark`); those are read as well.
- **An option may be a text**: `{"name": "vowel", "value": 0, "type": "text", "text": "a"}`. One whose `type` you do not know, leave out; do not read
  its `value` as a number.
- **Which effects a language takes** by name it says itself, if it answers `takes-fx` (`lang.EffectTaker`): for each name whether it is taken, and if not what
  to write instead. susynth then does not tell a person to add a module that would not help.
- **What is not known** is treated alike by susynth and by all three helpers (`kit/fxhelp`, `kit/langhelp`, `kit/voicehelp`). An unknown
  field, kind of event, kind of `came` or ability is passed over in silence, and the rest is done. An unknown **line**, or one with too few or too many
  parts, ends the talk: the helper ends, or susynth ends it, says why, and starts it again. So a helper writes nothing else to its
  standard output; what it has to say to its maker goes to standard error.
- **A language needs a comment that runs to the end of its line** (`comment_mark`: `//`, `#`, `--`). susynth keeps a song's sections, its mix and its
  takes in such lines of a set, and writes them itself: each a line of its own, that begins with the mark, and may be put between any two lines of the set. **A language whose text is a
  grid, or whose comments have an end mark, fits if it lets a set have such lines beside its own**: whether they are its comments anyway, or are set aside for this. Do not name half
  of a comment as the mark (`(*` of `(* … *)`), or susynth writes lines that break the set.
- **What is added to the interface later has a word.** susynth says the words that it knows, and there is none yet. A module that cannot do without one has it in `"needs-also": ["…"]`,
  and a susynth that does not know it refuses the module as needing a later one. **A module that says no `needs` is of interface 1.**
- **The answer to `came` is empty.** One day it may hold something. Whatever is in it now, susynth passes over.
- **How far ahead a language is asked** is susynth's to choose, and may change. Do not count on a quarter of a second.

### What 0 means

JSON leaves a number out where it is 0, so a field that is not there and one that is 0 are the same. For some that is a value like any
other, and for some it is "not said". This is each number that crosses:

| Of | Field | 0, or not there |
| --- | --- | --- |
| a description | `min_tempo`, `max_tempo` | not allowed: susynth refuses the language |
| a reading | `tempo` | the set names none |
| a part | `first`, `last` | not allowed: a line is counted from 1 |
| a comment | `line` | not allowed |
| a mistake | `line` | it is of the whole set |
| a mistake, an event | `from`, `to` | `from` is a place, counted from 0. `to` 0: the whole line |
| an event | `at` | a time: the start of the set |
| an event | `line` | nobody knows where in the set |
| an event | `pitch` | **a value: the MIDI note 0.** A note that a voice plays always has its pitch, and there is no "not said". That of a note with a `drum` is not read |
| an event | `level` | not said: the note is as loud as the voice has it. A note that is to be silent is left out, or is given a level just above 0 |
| an event | `length` | not said: the voice's own length, and a sample to its end |
| an event | `id` | the note is never changed. Not allowed of an effect, its end and a change |
| an event | `into` | into no effect |
| an event | `tempo` | not allowed of a tempo; no other kind has it |
| an event | `beats` | not said: the bar goes on as it was |
| an option | `value` | a value. What is not said is an option that is not there |
| what is given | `up_to` | a time: nothing has been given yet |
| code to run | `at` | a time |
| code to run | `tempo` | the program says none |
| code to run | `lengths` | each is of a sample whose file does not say how long it is |
| a question | `at`, `to` | a time |
| a question | `most` | as many events as you like to give at once |
| what came in | `at` | a time |
| what came in | `channel` | it has none: it is a cue |
| what came in | `number` | a value: the MIDI note 0, or the controller 0. A cue has none |
| what came in | `level` | a value: a key was let go, or a knob is at its lowest |
| a value | `number` | the number 0, where its `type` says that it is a number ([lines.md](lines.md)) |
| a question, an answer | `interface` | from before it was said: read it as 1 |
| an answer | `wire` | the same |
| a note of the voices | `slot` | a value: the first |
| an effect's name | `mix` | a value: nothing of the effect is heard |

An `engine` is no part of it: what an engine is asked is Glicol's own, and a module of another name that lists one is refused.

## The commands

```sh
susynth modules                    # what is added, each one's files checked against its module.json (nothing is run)
susynth modules add FOLDER         # copy a module in from a folder on this computer
susynth modules add -replace FOLDER   # the same, in place of one of that name
susynth modules check NAME         # a language: what its reader says of itself; effects: the effects its helper has
susynth modules check NAME SET     # a language: what its reader reads in a set
susynth modules remove NAME        # take one away
susynth modules folder             # where they are kept
```

Modules are kept in the `modules` folder of susynth's data folder: `$SUSYNTH_DATA/modules` if
that is set, or else `$XDG_DATA_HOME/susynth/modules`, or else
`~/.local/share/susynth/modules`.

What `add` does, in order:

1. reads and checks the module where it lies: `module.json`, then that each file it names is
   there, is a plain file within its size, and has the SHA-256 given for it;
2. refuses if a module of that name is added already, unless `-replace` is given;
3. copies `module.json` and the files it names, and nothing else that is in the folder;
4. makes each helper program runnable;
5. reads and checks the copy again, so that a file changed during the copy is found;
6. puts the copy in place whole, or not at all.

If it fails or is stopped (a full disk, a folder that cannot be written in, Ctrl+C), nothing is
added, nothing is left behind, and with `-replace` the module you had is as it was: `add` says
so. If susynth is killed, or the computer goes off, it can clean nothing up. The next susynth
to start does: it deletes the unfinished copy, and if the old module had been moved aside and
the new one was not in its place yet, it puts the old one back and says so. One susynth adds or
removes a module at a time; another waits for it, for a minute at most.

A susynth that is open goes on with the module it began with when another takes its place, or it
is removed: the sound does not stop. It says so once, and what to do to hear the new one: close
susynth and open it again.

A module whose folder in the modules folder has another name than the module does is listed
as wrong, and is not used.

Listing, adding and removing run nothing that is in a module. `check` does: it loads a
language's reader into its sandbox, or starts a module's helper program. So `add`
and `susynth modules` say a module is well when its files are the ones `module.json` names.
Of what is in them `add` looks at one thing: a reader must begin as a WebAssembly file
does, so a `reader.wasm` that is a text file, or empty, is refused. A WebAssembly file that
is not a reader is added and listed without complaint. **Run `modules check NAME` after
every `add`**; it is the first thing that runs the reader.

`susynth check SET` reads a set with the reader of the language that has the set's ending, and
says what is wrong in it. Where the language can be played, `check`, `render`, `export`, `midi`,
`events`, `soak`, `hear` and `balance` play the set, with the Glicol module added or without it;
where it can only be read, they say so. `susynth guide`, `chords` and `compose`, which are given no set, speak Glicol, or with
`-lang NAME` another language you have added. With no Glicol module added, susynth says that it
has no language yet. That is the program as it stands, not a fault in your module.

The editor lists, opens, saves and packs sets by the endings of the languages that are added, and
reads each with its own reader. One that has an engine, or gives notes, is played: running its set stops a set in
another language, once the new one is accepted. One that has neither is read, and at Alt+Enter it says
that it is not played. A Glicol set is
called by its file's name without the ending, `night`; a set in another language by the whole
name, `door.knock`. So `door.glicol` and `door.knock` are two sets, and what is kept beside them is
kept apart: `door.state` and `door.knock.state`. A Glicol set in `door.knock.glicol`
is then called by its whole name too, with `door.knock.glicol.state`. A module that is taken away
is used by the susynth that is open until it is closed.

## A language's reader

**Write it.** In a repository of your own, with Go 1.26 or newer:

1. `go mod init example.org/taps`, then take the kit by **the commit of a release** of susynth, 2.1.0 or later:

   ```sh
   at=$(git ls-remote https://github.com/CurtisD4q/susynth v2.1.0 | cut -f1)   # the release's commit
   go get github.com/CurtisD4q/susynth/kit/...@$at
   ```

   `go.mod` then names that commit, and stays with it until you take another. **The release's number itself
   does not work** (`@v2.1.0`: `module path must match major version`), since the program's address does not end in
   `/v2`; without a commit Go takes release 1.5.2, which is from before the kit; and `@main` is
   another susynth each day. The download is the whole of susynth, since the kit is a folder of it: about 9 MB, and 15 MB
   unpacked.
2. Write a type with `Describe` and `Read` (a `lang.Reader`, from `kit/lang`), and a `main`
   package that serves it: `func init() { modguest.Serve(myReader{}) }` and an empty
   `func main() {}`.
3. Build it:
   `GOOS=wasip1 GOARCH=wasm go build -buildmode=c-shared -o reader.wasm .`
   **Do not leave out `-buildmode=c-shared`.** Without it the build succeeds, the file is
   added, and `modules check` then says `it is built as a program and not as a library
   susynth can ask`.
4. Beside it, write a `module.json` with `"kind": "language"`, the `extensions`, and
   `reader.wasm` under `files` as `reader`. Then `susynth modules add FOLDER` and
   `susynth modules check NAME SET`.

`kit/example/knock` is a whole language in one file, `kit/example/rounds` is one that also gives
the notes of its sets, and so is played, and `kit/README.md` lists the kit's
packages and the abilities a reader may answer beyond reading. `kit/lang/lang.go` says what
each field of a `Description` and a `Reading` is.

### Build one, start to finish

This is every command, with what susynth answers. The language is `kit/example/knock`, which
you can copy as your `main.go`; it calls itself `knock` and reads `.knock` files.

```sh
mkdir knock && cd knock
go mod init example.org/knock
at=$(git ls-remote https://github.com/CurtisD4q/susynth v2.1.0 | cut -f1)
go get github.com/CurtisD4q/susynth/kit/...@$at
cp "$(go list -m -f '{{.Dir}}' github.com/CurtisD4q/susynth)/kit/example/knock/main.go" .
chmod u+w main.go
GOOS=wasip1 GOARCH=wasm go build -buildmode=c-shared -o reader.wasm .   # about 4 MB

mkdir module && cp reader.wasm module/
cat > module/module.json <<EOF
{
  "susynth": 1,
  "name": "knock",
  "kind": "language",
  "version": "0.1.0",
  "about": "Knocks on a door.",
  "extensions": [".knock"],
  "files": {
    "reader": { "name": "reader.wasm", "sha256": "$(sha256sum reader.wasm | cut -d' ' -f1)" }
  }
}
EOF
printf '# two doors\nfront: x . x .\nback:  . x . x\n' > two.knock

susynth modules add module
susynth modules check knock
susynth modules check knock two.knock
```

```
added knock 0.1.0 (.knock) to /home/you/.local/share/susynth/modules/knock
susynth reads .knock sets from now on, and plays them if the language gives their notes

knock 1: a language of notes, files .knock, comments #, a part is a door
its reader reads a set; it knows 2 words

knock 1: a language of notes, files .knock, comments #, a part is a door
its reader reads a set; it knows 2 words
two.knock: 2 parts, 1 comment line, 0 samples
  front                line 2
  back                 line 3
```

A mistake your reader finds is shown as `mistake, line 2: …`, and `check` then ends with
status 1. After a change, build again, copy `reader.wasm` into `module/`, write its new
SHA-256 into `module.json`, and `susynth modules add -replace module`. `susynth modules
remove knock` takes it away.

The first `modules check` of a reader takes a second or two, while susynth compiles it; after
that it is quick. What it compiled is kept in susynth's cache
(`~/.cache/susynth/glicol/compiled`), about 15 MB for a reader, in a folder named by the
sha256 of the file. When you have replaced or removed the module, susynth deletes that folder,
unless another susynth is open and still uses it: then it goes the next time one starts.

### When it goes wrong

Each of these was done on purpose, at `1ffca1b` and again at `81ad0ee`. `add` finds the first
group; the rest are found only by `modules check NAME`, since `add` runs nothing. In `add`'s
messages, the words in brackets at the end, `(such as glicol)`, give an example of a good one
and not something found in your module. `check` begins each of its messages with the module
it is about, `the knock module's reader is not loaded:`, which the table leaves out.

| What you did | What susynth says | What to do |
| --- | --- | --- |
| a `sha256` that is not the file's | `reader.wasm is not the file its module says it is (its sha256 differs)` | you built again: put the new `sha256sum` in `module.json` |
| a `sha256` in capital letters, or cut short | `the sha256 of reader.wasm is not 64 small hex digits` | small letters, all 64 |
| a file `module.json` names is not in the folder | `it has no reader.wasm` | copy it in beside `module.json` |
| a capital letter in `name` | `its name is not small letters, digits and -, forty at most (such as glicol)` | small letters |
| an ending without its dot | `"knock" is not a file ending (one is a dot and letters, such as .glicol)` | `".knock"` |
| a file in a folder (`"bin/reader.wasm"`) | `"bin/reader.wasm" is not a plain file name` | the file beside `module.json`, named without a folder |
| the file is a link | `reader.wasm is not a plain file` | copy it, do not link it |
| a field of your own in `module.json` | nothing is refused; `modules add` says `module.json says "author", which this susynth does not know: a later one may do more with this module` | begin its name with `x-`, or take it out |
| a comma too many, or other broken JSON | `module.json is not JSON at line 7: invalid character ']' looking for beginning of value` | the line is given; `python3 -m json.tool module.json` finds it too |
| gave `add` the `module.json` and not its folder | `it is a file: give the folder that holds module.json` | give the folder |
| added it twice | `you have a module called knock already: modules add -replace FOLDER puts this one in its place` | `-replace` |
| no room for the copy | `reader.wasm could not be copied: no space left on device` | make room: `-replace` needs room for both, the old one goes last |
| the modules folder is not yours to write in | `the modules folder … cannot be written in: permission denied` | `susynth modules folder` says which it is |
| the file is not WebAssembly, or is empty | `reader.wasm is not a WebAssembly file, which a reader is (GOOS=wasip1 GOARCH=wasm go build -buildmode=c-shared makes one)` | it is not the file `go build` wrote |
| the reader's `Name` is not the module's `name` | `it calls itself "thump", and its module knock` | make the two the same |
| the reader's `Extensions` are not in `module.json` | `it reads .beat files, which its module does not say` | make the two the same |
| built without `-buildmode=c-shared` | `it is built as a program and not as a library susynth can ask: build it with -buildmode=c-shared` | build with the flag |
| no `modguest.Serve` in an `init` | `this module serves no reader` | call it from `func init()`, not from `main` |
| WebAssembly that is not a reader | `it does not export susynth_alloc, susynth_call and susynth_free` | import `kit/modguest` and build as above |
| `Read` fails (a Go panic) | `mistake, line 0: the knock module's reader gave no answer: the reader stopped: runtime error: index out of range …` | the Go error is the one to fix: `Read` must never fail, whatever text it is given |
| `Read` never returns | after ten seconds, `mistake, line 0: the knock module's reader gave no answer: it stopped (no answer in 10s)`; the same text again says `it stopped on this text before, and is not asked about it again` | a loop that does not end, on that text |
| an `init` never returns | after a whole minute, `it did not start in 1m0s`, each time it is tried | a loop in `init`, or in something a package does as it starts |
| answers that are not answers (lines the set does not have, a part with no name, text of many lines) | nothing: they are left out or cut to one line of 400 characters, and `check` shows what is left | compare what `check` lists with what you meant |
| the folder in the modules folder was renamed | `susynth modules`: `not a module susynth can use: it is called knock, and its folder beat` | name it back, or remove it and add it again |
| a file was changed after it was added | `reader.wasm is not the file its module says it is (its sha256 differs)`, from `susynth modules` and from `check` | add it again with `-replace` |

**What susynth asks of the file.** It must be WebAssembly that exports `susynth_alloc`,
`susynth_call` and `susynth_free` and has a memory; `modguest.Serve` provides these. susynth
asks it questions as JSON (`kit/modwire`). A reader says which form of questions it answers
(`modwire.Wire`, now 1), and susynth refuses one that answers in another form.

**How it is shut in.** The reader runs inside susynth, in a WebAssembly sandbox:

- it is given no files, no network, no arguments and no environment; it is given a clock and
  nothing else;
- its memory is bounded at 512 MB;
- it has twenty minutes to be compiled, the first time, which on a computer of today takes seconds; then two minutes to start, and ten seconds to answer a question;
- one answer may be 32 MB at most;
- what it answers is checked before the program sees it: a line it names that the text does
  not have is left out, and what it says in words is kept to one line of plain characters,
  400 at most;
- a reader that fails, stops or takes too long is closed. It is started again for the next
  text, and not asked about the one it stopped on. After six stops in ten minutes it is left
  until some of them are ten minutes old.

susynth keeps the reader compiled to machine code in its cache folder, so that it loads
quickly after the first time, and keeps the last eight readings, so that the same text is
not read twice.

## An effects helper

**Write it.** A helper is a small program built with `kit/fxhelp`. Its `main` gives a source
of effects (an `fx.Source`, from `kit/fx`) to `fxhelp.Serve(source, os.Stdin, os.Stdout)`,
which answers susynth until its input ends. Build one program for each kind of computer the
module is to run on, and list each in `module.json` as `helper-GOOS-GOARCH` (for example
`helper-linux-amd64`), each with its `sha256`, in a module of `"kind": "effects"`.

**A module that is `both` may have no effects:** its helper then answers `names` with an empty list (in Go: `fxhelp.Serve(fx.None{}, os.Stdin, os.Stdout)`).

The Sonic Pi module is the one effects module there is; its `build.sh` builds the helper for
`linux/amd64` and `linux/arm64` with `CGO_ENABLED=0 go build -trimpath` and writes the
`module.json` with each file's SHA-256
(https://github.com/CurtisD4q/susynth-sonicpi-module).

**How susynth runs it.**

- The helper is started the first time a set asks for an effect, and not before: a command
  that plays nothing starts no program. `susynth modules check NAME` starts it too, to list
  its effects.
- The module is read and checked again as the helper is started, so the program run is the
  one whose SHA-256 `module.json` gives. A module with anything wrong in it has its program
  left alone.
- susynth and the helper talk in lines over the helper's input and output (the helper's
  first line is `hello susynth-fx 1`), and hand each block of sound over in memory the two
  programs share. A block holds 4,096 frames of stereo sound at most.
- susynth waits for each block, two seconds at most, so an effect is never late by a block.
- A helper that stops is started again, and its effects begin again without what was still
  ringing in them. One that hangs is ended and started again: where an effect does not answer,
  the helper is asked for its `names`, and has to give them while the effect is waited for.
  While it is gone, or if an effect does not answer in time, the sound goes by unchanged.
- When a helper does not make an effect it lists, the sound goes by unchanged and the person
  is told. The source can say why: if it has a `Tell` (`fx.Teller`, in `kit/fx`), it is given
  a function that shows one line of plain words, in the module's name.
- A module with no helper for this kind of computer is passed over, with a note that says
  so.

**Where it runs.** An effects helper needs memory two programs can share, which susynth has on Unix
systems (Linux, macOS, the BSDs) and not on Windows. The README says Linux only for now, and
the one effects module there is has helpers for Linux only; this guide's author did not run
a helper on anything but Linux.

**A set that needs an effect that is not here is not played.** susynth says which effect was
not found, on its line, and which module to add, for the modules it knows of (`glicol` and
`sonicpi`).

## A language that gives notes

A `reader` that is a `lang.NotePlayer` too (`kit/lang/ahead.go`) is played as well as read. One copy of it, in the sandbox, reads for the editor, and one more is
opened for each set that plays. susynth's own voices play the notes: a tone for each part, the person's samples, or the instrument a comment gives the
part. It has two seconds to answer a question as a set plays. One that takes longer or stops is started again from the
moment that has come, and left stopped after three times in a row. Voices of the module's own need a helper.

## A language in a helper

A language can run in the module's helper program, beside susynth, and not in the sandbox inside
it. It is for a language that has to be kept apart from susynth, as Sonic Pi's is, being under
another licence. Any other is better off as a `reader`: susynth shuts that in by itself.

**Write it.** The helper is one program that is started twice: with no word for its effects, and
with the word `language` (`langhelp.Arg`) for its language, in a process of its own, so that a
language that hangs stops no sound. For its language, `main` gives `langhelp.Serve(open,
os.Stdin, os.Stdout)` a function that opens a copy of it (`kit/langhelp`). Each copy answers the
questions of `kit/modwire`, as a reader does. `internal/knocktest/testdata/both` in susynth's
source is a small one.

**Shutting a set in is the helper's to do.** If a set in your language is a program, or can become
one, run it in a sandbox: with no files, no network and nothing of what the helper was started
with. The Sonic Pi module's `language/shut` does that, with wazero, and its tests ask for what
must not be there. susynth cannot see whether a helper does.

**How susynth runs it.**

- The helper is started when a set in the language is first opened, or when `modules check` or
  `modules add` asks. Its first line is `hello susynth-lang 1`. The module is read and checked
  again each time it is started.
- One copy reads for the editor, and one more is opened for each set that plays. Each is asked one
  question at a time, on one line, and answers on one. `langhelp` sends on no answer that is not
  one line.
- It has twenty minutes to open a copy, as the first time may compile it on a slow computer; then ten seconds to answer the editor, and two for a set that plays.
  The helper is to stop a copy that takes longer. If it has said nothing a second after that,
  susynth ends the whole helper, and starts another when it next asks.
- A helper that writes a line that is none of `langhelp`'s, or answers what it was not asked, is
  ended.
- What it answers is checked as a reader's answers are, and so are the notes it gives: their order
  and times, their numbers, and that every name is plain.
- A text that a copy stopped on is not asked about again, and after six stops in ten minutes the
  language is left for a while, as a reader is. A set that plays is given to a new copy from the
  moment that has come, and is left stopped after three times in a row.
- What is compiled for it may be kept in a folder susynth names as it opens a copy, which goes
  when the module does.

**Voices of its own.** The helper can sound the language's notes as well, with synths and samples of
the module's: `module.json` then has `"voices": true`, and the helper is started a third time, with
the word `voices`. [voices.md](voices.md) has all that it must answer. Where a module has none,
susynth plays each part with a tone of its own. The person's own samples are susynth's to play,
unless the voices say that they sound them (`own`).

**Its sets are played by the editor and by the commands**, with those voices or susynth's own. As
a set is made for a file (`render`, `export`, `midi`, `hear`) nothing is late: susynth waits for each
answer, up to the two seconds. If the helper stops or does not answer, the command ends there, says
at what second of the set, and writes no file. What the set says as it plays, and what goes wrong in
it, is told at the end, each thing once. `render -raw` and `bench` are about a language's own sound,
and say that there is none.

A mistake that `Mistakes` marks as a `Warning` fails `check`, and the set is rendered and exported
all the same: it is what to give for a sound that is not there. Where the sound is the language's own
and is left out of the module, mark it `Absent` too: `check` then warns of it, and the set passes, as
nothing in it is wrong.

## Samples

**Make it.** A zip archive of FLAC files, one for each sample, at the top of the archive:

- a sample's file is named for it, `NAME.flac`, where NAME starts with a letter or digit and
  holds letters, digits, `_` and `-`, 64 characters at most;
- a sample may be 32 MiB at most once unpacked, and an archive may hold 4,096 samples at
  most;
- the whole archive is a file of the module, so it may be 64 MiB at most;
- anything else in the archive (a folder, a note, a path that leads out) is passed over.

List it in `module.json` under `files` as `samples`. Giving its `sha256` is not required, and
where it is given the archive is checked against it each time it is read.

**How susynth reads it.** The archives of the added modules are read the first time a sample
is asked for, and not before. A name that two modules have is the first module's, by name.
The files are read and decoded as sound; nothing in an archive is run.

## What susynth trusts

| | A reader | A helper program | Samples |
| --- | --- | --- | --- |
| Is it run? | yes, inside susynth | yes, as its own program, for its effects and for its language | no |
| Shut in? | **yes**: no files, no network, no arguments, no environment; bounded memory and time | **no**: it runs with the rights of whoever runs susynth, and can do what that person can. Whether it shuts in the sets of its language is its own doing | nothing to shut in: they are read |
| Is its file checked? | against its `sha256` where one is given, as it is added and each time it is loaded | against its `sha256`, which it must give, as it is added and each time it is started | against its `sha256` where one is given |
| Is what it gives checked? | yes: line numbers and words | the sound is taken as it comes; what its language says is checked as a reader's answers are | names and sizes |

Three things follow for whoever adds a module:

- **Add a module that has a helper only if you trust it.** `add` says so when a module holds a
  program: it "will run as it is, with your rights on this computer".
- **A SHA-256 in `module.json` shows that a file is the one the module names. It does not
  show that the module is safe,** or who made it: whoever writes the files writes the
  SHA-256 too. susynth has no signatures and no list of trusted makers.
- **A reader's SHA-256 may be left out,** and then the file is not checked against anything.
  The sandbox is what shuts a reader in, not the checksum.

## What is not built yet

With Glicol taken out of the program:

- **A set in another language than Glicol is played** where the language gives notes (`play`), in a reader or in
  a helper. One that gives none is read (`susynth check SET`, `modules check NAME SET`) and not played. The editor
  starts with whichever language is there; what writes a set (`compose`, `start`) needs the Glicol module.
- **The engine of a new language.** There is none: a module of another name than `glicol` that lists an `engine` is refused. What an
  engine is asked is Glicol's own, and no part of [the interface](#the-interface-and-its-number).
- **A kit for another language than Go.** [lines.md](lines.md) has all that such a module needs. A small one in Python was written
  from it, to try the page.
- **Effects helpers on Windows.** There is no shared memory for them there. A language in a helper
  needs none, and was not tried there.
- **Fetching.** susynth downloads no module; a person downloads one and adds it from where
  it is.
- **Signatures, and a list of modules to choose from.** There are none. susynth knows two
  modules by name (`glicol`, `sonicpi`), only so that it can say which to add when a set
  needs one.
- **Versions of the kit.** The kit has no number of its own yet: a module names the commit of a release ([A language's reader](#a-languages-reader)). What
  crosses is kept as [the interface](#the-interface-and-its-number) says, whichever commit a module is built with.

## Where each part comes from

| Part | Code |
| --- | --- |
| `module.json`, its fields and limits; listing | `internal/modules/modules.go` |
| adding, replacing, removing | `internal/modules/add.go` |
| the modules susynth knows by name | `internal/modules/known.go` |
| the commands and what they print | `cmd/susynth/modules.go` |
| where modules are kept | `internal/paths/paths.go` |
| how a reader is loaded, shut in and asked | `internal/modhost/host.go`, `kit/modwire` |
| writing a reader | `kit/README.md`, `kit/modguest`, `kit/example/knock` |
| how a helper is started and waited for | `internal/fxhost/fxhost.go`, `internal/fxhost/modules.go` |
| writing an effects helper; the lines it talks in | `kit/fxhelp/fxhelp.go`, `kit/beside` |
| writing a language for a helper; the lines it talks in | `kit/langhelp/langhelp.go` |
| how a language's helper is started, ended and asked | `internal/langhost/langhost.go`, `internal/modhost/beside.go` |
| what is checked of the notes a module gives | `internal/modhost/notes.go` |
| a set that needs an effect that is not here | `internal/live/missing.go` |
| samples | `internal/modsamples/modsamples.go` |
| a module's engine | `internal/modengine/modengine.go` |
