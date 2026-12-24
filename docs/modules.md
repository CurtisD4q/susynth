# Making a module

A module is a folder that a person adds to susynth and takes away again, without building
susynth. It holds one file that says what the module is, `module.json`, and the files that
file names. susynth takes a module from a folder on the same computer and fetches none
itself.

This guide was written from the code at commit `8286a06` (24 December 2026). Where the code
for something is not in `main` at that commit, the guide says so. The last section names the
file each part was taken from.

## What a module can bring

| What | Listed in `files` as | What it is | Is it run? |
| --- | --- | --- | --- |
| A language's reader | `reader` | a WebAssembly file that reads a set's text: its parts, its comments, its samples, what is wrong in it | yes, shut in a sandbox inside susynth |
| An effects helper | `helper-linux-amd64`, `helper-linux-arm64`, … (one for each kind of computer) | a program that makes the sound of effects, running beside susynth | yes, as a program like any other, **not** shut in |
| Samples | `samples` | a zip archive of FLAC files, each named for its sample (`808bd.flac`) | no: it is only read |

A module has one `kind`, which is either `language` or `effects`:

- a **language** must have a `reader`, and must say the endings of its files (`extensions`);
- **effects** must have at least one helper program, and may not have `extensions`.

Either kind may list other files too. The Glicol module is a language that lists a `reader`
and `samples`.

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
| `susynth` | yes | the form `module.json` is written in | `1`. A higher number is refused as written for a later susynth; a missing one is refused |
| `name` | yes | the module's name, and the name of its folder once added | a small letter, then small letters, digits and `-`, 40 characters at most |
| `kind` | yes | what the module is | `language` or `effects` |
| `version` | yes | the module's own version | a letter or digit, then letters, digits, `.`, `+` and `-`, 40 characters at most |
| `about` | no | a line for the person, shown by `susynth modules` | one line, 200 characters at most |
| `license` | no | the module's licence | one line, 80 characters at most |
| `source` | no | where the module comes from | one line, 200 characters at most |
| `extensions` | a language: yes; effects: must be absent | the endings of the language's files | 1 to 8, each a `.` then 1 to 15 small letters or digits |
| `files` | yes | the module's files, by what each is for | 1 to 16 entries |

Each entry of `files` has a key, which says what the file is for, and two fields:

| Part | What susynth accepts |
| --- | --- |
| the key (`reader`, `helper-linux-amd64`, `samples`) | a small letter, then small letters, digits and `-`, 40 characters at most |
| `name` | the file's name in the module's folder: letters, digits, `.`, `_` and `-`, 80 characters at most, starting with a letter or digit, with no `..` in it, and not `module.json`. No folders. Two entries may not name the same file, whatever the case of its letters |
| `sha256` | the SHA-256 of the file, 64 small hex digits. **Needed for a helper program.** For any other file it may be left out; where it is given, it is checked |

A field susynth does not know is refused: `module.json` may hold only the fields above.

**Sizes.** `module.json` may be 64 KiB at most, and each file 64 MiB at most. Every file must
be a plain file: a link, a folder or a device is refused.

**Two languages, one ending.** If two added language modules claim the same file ending, the
first by name has it, and `susynth modules` says so.

## The commands

```sh
susynth modules                    # what is added, each one checked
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

A module whose folder in the modules folder has another name than the module does is listed
as wrong, and is not used.

Listing, adding and removing run nothing that is in a module. `check` does: it loads a
language's reader into its sandbox, or starts an effects module's helper program.

## A language's reader

**Write it.** In a repository of your own, with Go:

1. `go mod init`, then `go get github.com/CurtisD4q/susynth`.
2. Write a type with `Describe` and `Read` (a `lang.Reader`, from `kit/lang`), and a `main`
   package that serves it: `func init() { modguest.Serve(myReader{}) }` and an empty
   `func main() {}`.
3. Build it:
   `GOOS=wasip1 GOARCH=wasm go build -buildmode=c-shared -o reader.wasm .`
4. Beside it, write a `module.json` with `"kind": "language"`, the `extensions`, and
   `reader.wasm` under `files` as `reader`. Then `susynth modules add FOLDER` and
   `susynth modules check NAME SET`.

`kit/example/knock` is a whole language in one file, and `kit/README.md` lists the kit's
packages and the abilities a reader may answer beyond reading.

**What susynth asks of the file.** It must be WebAssembly that exports `susynth_alloc`,
`susynth_call` and `susynth_free` and has a memory; `modguest.Serve` provides these. susynth
asks it questions as JSON (`kit/modwire`). A reader says which form of questions it answers
(`modwire.Wire`, now 1), and susynth refuses one that answers in another form.

**How it is shut in.** The reader runs inside susynth, in a WebAssembly sandbox:

- it is given no files, no network, no arguments and no environment; it is given a clock and
  nothing else;
- its memory is bounded at 512 MB;
- it has one minute to load and ten seconds to answer a question;
- one answer may be 32 MB at most;
- what it answers is checked before the program sees it: a line it names that the text does
  not have is left out, and what it says in words is kept to one line of plain characters,
  400 at most;
- a reader that fails, stops or takes too long is closed, and is not asked again until
  susynth is started again.

susynth keeps the reader compiled to machine code in its cache folder, so that it loads
quickly after the first time, and keeps the last eight readings, so that the same text is
not read twice.

## An effects helper

**Write it.** A helper is a small program built with `kit/fxhelp`. Its `main` gives a source
of effects (an `fx.Source`, from `kit/fx`) to `fxhelp.Serve(source, os.Stdin, os.Stdout)`,
which answers susynth until its input ends. Build one program for each kind of computer the
module is to run on, and list each in `module.json` as `helper-GOOS-GOARCH` (for example
`helper-linux-amd64`), each with its `sha256`, in a module of `"kind": "effects"`.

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
  ringing in them. While it is gone, or if it does not answer in time, the sound goes by
  unchanged.
- A module with no helper for this kind of computer is passed over, with a note that says
  so.

**Where it runs.** A helper needs memory two programs can share, which susynth has on Unix
systems (Linux, macOS, the BSDs) and not on Windows. The README says Linux only for now, and
the one effects module there is has helpers for Linux only; this guide's author did not run
a helper on anything but Linux.

**A set that needs an effect that is not here is not played.** susynth says which effect was
not found, on its line, and which module to add, for the modules it knows of (`glicol` and
`sonicpi`).

## Samples

**Not in `main` at `8286a06`.** There, a module may list a `samples` file and `add` checks
and copies it, but nothing reads it. The code that reads it is `internal/modsamples`, on the
branch `out-all` (commit `99bf6c4`), and what follows is taken from that branch. It may
change before it is merged.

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
| Is it run? | yes, inside susynth | yes, as its own program | no |
| Shut in? | **yes**: no files, no network, no arguments, no environment; bounded memory and time | **no**: it runs with the rights of whoever runs susynth, and can do what that person can | nothing to shut in: they are read |
| Is its file checked? | against its `sha256` where one is given, as it is added and each time it is loaded | against its `sha256`, which it must give, as it is added and each time it is started | against its `sha256` where one is given |
| Is what it gives checked? | yes: line numbers and words | the sound is taken as it comes | names and sizes |

Three things follow for whoever adds a module:

- **Add an effects module only if you trust it.** `add` says so when a module holds a
  program: it "will run as it is, with your rights on this computer".
- **A SHA-256 in `module.json` shows that a file is the one the module names. It does not
  show that the module is safe,** or who made it: whoever writes the files writes the
  SHA-256 too. susynth has no signatures and no list of trusted makers.
- **A reader's SHA-256 may be left out,** and then the file is not checked against anything.
  The sandbox is what shuts a reader in, not the checksum.

## What is not built yet

At `8286a06`:

- **A set is not played in a module's language.** susynth reads a set with a language module
  only when asked (`modules check NAME SET`). The editor and the commands that play use the
  language compiled in, which is Glicol.
- **The engine.** `module.json` may list an `engine` file, and `add` checks and copies it,
  but nothing loads or runs one. A language module is a reader only.
- **Samples from a module** are read only on the branch `out-all`, as said above.
- **The abilities that are not plain data** stay with a language compiled in: writing a whole
  set from a plan, a language's starter sets, and its own samples as the synthesiser holds
  them (`internal/compiledin`).
- **`modules check` does not show the abilities** a reader answers beyond reading, checking
  and writing notes as code.
- **Helpers on Windows.** There is no shared memory for them there.
- **Fetching.** susynth downloads no module; a person downloads one and adds it from where
  it is.
- **Signatures, and a list of modules to choose from.** There are none. susynth knows two
  modules by name (`glicol`, `sonicpi`), only so that it can say which to add when a set
  needs one.
- **Versions of the kit.** The kit's packages can still change and have no version of their
  own. A reader built against another form of questions is refused, not misread.

## Where each part comes from

| Part | Code |
| --- | --- |
| `module.json`, its fields and limits; adding, listing, removing | `internal/modules/modules.go` |
| the modules susynth knows by name | `internal/modules/known.go` |
| the commands and what they print | `cmd/susynth/modules.go` |
| where modules are kept | `internal/paths/paths.go` |
| how a reader is loaded, shut in and asked | `internal/modhost/host.go`, `kit/modwire` |
| writing a reader | `kit/README.md`, `kit/modguest`, `kit/example/knock` |
| how a helper is started and waited for | `internal/fxhost/fxhost.go`, `internal/fxhost/modules.go` |
| writing a helper; the lines it talks in | `kit/fxhelp/fxhelp.go`, `kit/beside` |
| a set that needs an effect that is not here | `internal/live/missing.go` |
| samples | `internal/modsamples/modsamples.go`, on the branch `out-all` only |
