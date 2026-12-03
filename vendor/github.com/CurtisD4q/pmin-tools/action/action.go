// Package action is the contract every Mint pack follows when it does
// something: Describe it in plain words, Plan the exact commands, Preview
// them when it can, ask for agreement as the Risk requires, Run them
// without a shell, and Record what happened.
//
// This package is the stable centre of mint-tools: a pull request that
// changes its API incompatibly fails CI. It has no UI and runs nothing by
// itself; an Executor runs commands (see package run), an Asker asks a
// person (see package ui), and a Recorder keeps the record (see package
// audit).
package action

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"
	"unicode"
)

// Risk is how much an action can change, and so how it is agreed to.
type Risk int

const (
	// Read only looks. It runs without asking.
	Read Risk = iota
	// Change changes something that can be put back. It asks first.
	Change
	// Destroy is hard or impossible to undo. The person types the target
	// to agree.
	Destroy
)

func (r Risk) String() string {
	switch r {
	case Read:
		return "read"
	case Change:
		return "change"
	case Destroy:
		return "destroy"
	}
	return fmt.Sprintf("risk(%d)", int(r))
}

// Command is one program and its arguments. It is always run directly,
// never through a shell, so no text in Argv is ever read as shell syntax.
type Command struct {
	Argv []string
	// Dir is the folder to run in; empty means the caller's.
	Dir string
	// Env holds extra KEY=VALUE pairs on top of the executor's clean base.
	Env []string
	// Stdin, optional, is fed to the program's standard input.
	Stdin []byte
	// Timeout, optional, stops the program after this long.
	Timeout time.Duration
	// OKExits are exit statuses that mean success for this program as
	// well as 0: grep exits 1 when nothing matched, which is an empty
	// result, not a failure.
	OKExits []int
}

// Succeeded reports whether exit status code means success for c.
func (c Command) Succeeded(code int) bool {
	if code == 0 {
		return true
	}
	for _, ok := range c.OKExits {
		if code == ok {
			return true
		}
	}
	return false
}

// shells start their arguments as shell syntax, which Command exists to
// avoid.
var shells = map[string]bool{
	"sh": true, "bash": true, "dash": true, "zsh": true, "ksh": true, "mksh": true,
	"ash": true, "fish": true, "csh": true, "tcsh": true, "busybox": true,
}

// Validate refuses a command that cannot be run safely: no program, a
// shell as the program, or a NUL in any argument (no program could receive
// it). Line breaks are allowed: with no shell they are just characters,
// and a commit message may need them.
func (c Command) Validate() error {
	if len(c.Argv) == 0 || strings.TrimSpace(c.Argv[0]) == "" {
		return errors.New("no program to run")
	}
	if shells[filepath.Base(c.Argv[0])] {
		return fmt.Errorf("%s is a shell; run the program directly", c.Argv[0])
	}
	for _, a := range c.Argv {
		if strings.ContainsRune(a, 0) {
			return fmt.Errorf("argument %q has a NUL in it", a)
		}
	}
	for _, e := range c.Env {
		if k, _, ok := strings.Cut(e, "="); !ok || k == "" {
			return fmt.Errorf("environment entry %q is not KEY=VALUE", e)
		}
	}
	return nil
}

// String is the command as a person would type it, quoting any argument
// that a shell would otherwise read differently. It is for showing only.
func (c Command) String() string {
	out := make([]string, len(c.Argv))
	for i, a := range c.Argv {
		out[i] = Quote(a)
	}
	return strings.Join(out, " ")
}

// Quote returns a as a shell would need it written, for display. Text
// with control characters (a line break, a tab) is written $'…', so it
// stays on one line.
func Quote(a string) string {
	if a == "" {
		return "''"
	}
	for _, r := range a {
		if unicode.IsControl(r) {
			return ansiQuote(a)
		}
	}
	for _, r := range a {
		if !(unicode.IsLetter(r) || unicode.IsDigit(r) || strings.ContainsRune("-_./:=,@+%^", r)) {
			return "'" + strings.ReplaceAll(a, "'", `'\''`) + "'"
		}
	}
	return a
}

func ansiQuote(a string) string {
	var b strings.Builder
	b.WriteString("$'")
	for _, r := range a {
		switch {
		case r == '\n':
			b.WriteString(`\n`)
		case r == '\t':
			b.WriteString(`\t`)
		case r == '\r':
			b.WriteString(`\r`)
		case r == '\\' || r == '\'':
			b.WriteRune('\\')
			b.WriteRune(r)
		case unicode.IsControl(r) && r < 0x80:
			fmt.Fprintf(&b, `\x%02x`, r)
		default:
			b.WriteRune(r)
		}
	}
	b.WriteString("'")
	return b.String()
}

// Pipeline is commands joined so that each one's output feeds the next,
// as "a | b | c" does, but without a shell. One command is a pipeline of
// one.
type Pipeline []Command

// Validate checks every command in the pipeline.
func (p Pipeline) Validate() error {
	if len(p) == 0 {
		return errors.New("nothing to run")
	}
	for i, c := range p {
		if err := c.Validate(); err != nil {
			if len(p) == 1 {
				return err
			}
			return fmt.Errorf("stage %d: %w", i+1, err)
		}
		if i > 0 && c.Stdin != nil {
			return fmt.Errorf("stage %d: only the first stage can be given input", i+1)
		}
	}
	return nil
}

// String is the pipeline as a person would type it.
func (p Pipeline) String() string {
	out := make([]string, len(p))
	for i, c := range p {
		out[i] = c.String()
	}
	return strings.Join(out, " | ")
}

// One makes a pipeline of a single command.
func One(argv ...string) Pipeline { return Pipeline{{Argv: argv}} }

// Action is one thing a program does on a person's behalf.
type Action struct {
	// Name is short: "Restart web", "Copy photos to backup".
	Name string
	// Describe says in plain words what it does and why.
	Describe string
	// Target is what it acts on. A Destroy action asks for it to be typed,
	// and the record names it.
	Target string
	Risk   Risk
	// Steps run in order; the first that fails stops the rest.
	Steps []Pipeline
	// Preview, optional, is a dry run shown before agreeing. It must only
	// read: it runs without asking.
	Preview Pipeline
	// Undo, optional, says how to put things back. It is shown before
	// agreeing; it is not run.
	Undo []Pipeline
}

// Validate refuses an action that could not be agreed to or run safely.
func (a Action) Validate() error {
	if strings.TrimSpace(a.Name) == "" {
		return errors.New("the action has no name")
	}
	if a.Risk < Read || a.Risk > Destroy {
		return fmt.Errorf("unknown risk %d", int(a.Risk))
	}
	if a.Risk == Destroy && strings.TrimSpace(a.Target) == "" {
		return errors.New("an action that destroys must name its target")
	}
	if len(a.Steps) == 0 {
		return errors.New("the action has no steps")
	}
	for i, s := range a.Steps {
		if err := s.Validate(); err != nil {
			return fmt.Errorf("step %d: %w", i+1, err)
		}
	}
	if a.Preview != nil {
		if err := a.Preview.Validate(); err != nil {
			return fmt.Errorf("preview: %w", err)
		}
		// A preview runs without asking, whatever the action's risk.
		for _, c := range a.Preview {
			if why := Changes(c); why != "" {
				return fmt.Errorf("the preview must only read, and %s", why)
			}
		}
	}
	// A Read action runs without asking, so it may not hold a command
	// known to change something: its risk would be understated.
	if a.Risk == Read {
		for i, s := range a.Steps {
			for _, c := range s {
				if why := Changes(c); why != "" {
					return fmt.Errorf("step %d is marked as a read, and %s; mark the action as a change", i+1, why)
				}
			}
		}
	}
	for i, u := range a.Undo {
		if err := u.Validate(); err != nil {
			return fmt.Errorf("undo %d: %w", i+1, err)
		}
	}
	return nil
}

// Plan is an action as a person reads it before agreeing.
type Plan struct {
	Name, Describe, Target string
	Risk                   Risk
	Commands               []string
	Preview                string
	Undo                   []string
}

// Plan writes the action out for reading.
func (a Action) Plan() Plan {
	p := Plan{Name: a.Name, Describe: a.Describe, Target: a.Target, Risk: a.Risk}
	for _, s := range a.Steps {
		p.Commands = append(p.Commands, s.String())
	}
	if a.Preview != nil {
		p.Preview = a.Preview.String()
	}
	for _, u := range a.Undo {
		p.Undo = append(p.Undo, u.String())
	}
	return p
}

// Text is the plan as a few short paragraphs, for a dialog.
func (p Plan) Text() string {
	var b strings.Builder
	if p.Describe != "" {
		b.WriteString(p.Describe + "\n\n")
	}
	if len(p.Commands) == 1 {
		b.WriteString("It runs:\n  " + p.Commands[0] + "\n")
	} else {
		b.WriteString("It runs, in order:\n")
		for _, c := range p.Commands {
			b.WriteString("  " + c + "\n")
		}
	}
	if len(p.Undo) > 0 {
		b.WriteString("\nTo put it back:\n")
		for _, u := range p.Undo {
			b.WriteString("  " + u + "\n")
		}
	} else if p.Risk == Destroy {
		b.WriteString("\nThis cannot be undone.\n")
	}
	return strings.TrimRight(b.String(), "\n")
}

// Result is what one pipeline did.
type Result struct {
	// Exit is the last non-zero exit status in the pipeline, or 0.
	Exit int
	// Stdout is the last stage's output; Stderr is every stage's errors.
	Stdout, Stderr []byte
	// Truncated says the output was longer than the executor keeps.
	Truncated bool
	Duration  time.Duration
	// Err is set when the pipeline could not start, or was stopped
	// (timeout, cancel). A program that ran and failed has Exit set and Err
	// nil.
	Err error
}

// OK reports whether the pipeline ran and every stage succeeded.
func (r Result) OK() bool { return r.Err == nil && r.Exit == 0 }

// Executor runs pipelines.
type Executor interface {
	Run(ctx context.Context, p Pipeline) Result
}

// Asker asks a person whether to go ahead with a plan. preview is the
// dry run's result when there was one. Risk says how to ask: Change wants
// a yes, Destroy wants the target typed.
type Asker interface {
	Ask(p Plan, preview *Result) bool
}

// AskFunc lets a function be an Asker.
type AskFunc func(p Plan, preview *Result) bool

// Ask calls f.
func (f AskFunc) Ask(p Plan, preview *Result) bool { return f(p, preview) }

// Entry is the record of one action.
type Entry struct {
	Time     time.Time `json:"time"`
	Name     string    `json:"name"`
	Target   string    `json:"target,omitempty"`
	Risk     string    `json:"risk"`
	Commands []string  `json:"commands"`
	// Previewed: a dry run ran first. Asked: a person was asked. Agreed:
	// they said yes (always true for Read, which does not ask).
	Previewed bool `json:"previewed,omitempty"`
	Asked     bool `json:"asked,omitempty"`
	Agreed    bool `json:"agreed"`
	// Started marks the entry written before the steps of a Change or
	// Destroy action ran: nothing changes without a record that it was
	// about to. The entry that follows it, with the same Time and Name,
	// says how it ended; a Started entry with none after it is an action
	// that was cut off part-way.
	Started bool    `json:"started,omitempty"`
	Ran     int     `json:"ran"` // how many steps ran
	Exit    int     `json:"exit"`
	Seconds float64 `json:"seconds"`
	Error   string  `json:"error,omitempty"`
}

// Recorder keeps entries.
type Recorder interface {
	Record(e Entry) error
}

// Outcome is everything that happened when an action was done.
type Outcome struct {
	Plan    Plan
	Preview *Result
	Agreed  bool
	Results []Result
	Err     error
	// RecordErr is set when the record could not be written.
	RecordErr error
}

// OK reports whether the action was agreed to and every step succeeded.
func (o Outcome) OK() bool {
	if o.Err != nil || !o.Agreed || len(o.Results) == 0 {
		return false
	}
	return o.Results[len(o.Results)-1].OK()
}

// Errors Do returns in Outcome.Err.
var (
	ErrNoExecutor = errors.New("nothing to run commands with")
	ErrNoAsker    = errors.New("this action changes things, and there is no one to ask")
	ErrDeclined   = errors.New("not agreed to; nothing was run")
	// ErrNoRecorder: only a Read action may run without a Recorder.
	ErrNoRecorder = errors.New("this action changes things, and there is nowhere to record it; nothing was run")
	// ErrNotRecorded wraps the Recorder's error when the record could not
	// be written before the steps ran.
	ErrNotRecorded = errors.New("this action could not be recorded; nothing was run")
)

// Doer carries an action through: plan, preview, ask, run, record.
type Doer struct {
	Exec Executor
	Ask  Asker // needed for any action above Read
	// Record is needed for any action above Read: a Change or Destroy
	// action is recorded before its steps run, and is refused when there is
	// no Recorder or the record cannot be written. A Read action is
	// recorded when there is a Recorder and runs without one.
	Record Recorder
	// Now, optional, is the clock (tests set it).
	Now func() time.Time
}

func (d Doer) now() time.Time {
	if d.Now != nil {
		return d.Now()
	}
	return time.Now()
}

// Prepared is an action checked and dry-run, waiting for agreement.
type Prepared struct {
	Action  Action
	Plan    Plan
	Preview *Result
	// Err is set when the action cannot go ahead at all.
	Err   error
	start time.Time
}

// NeedsAsking reports whether a person must agree before Finish runs it.
func (p Prepared) NeedsAsking() bool { return p.Err == nil && p.Action.Risk > Read }

// Prepare checks a and runs its dry run. It runs no step. A screen calls
// Prepare, asks the person itself, then calls Finish; Do does all three.
func (d Doer) Prepare(ctx context.Context, a Action) Prepared {
	p := Prepared{Action: a, Plan: a.Plan(), start: d.now()}
	switch err := a.Validate(); {
	case err != nil:
		p.Err = err
	case d.Exec == nil:
		p.Err = ErrNoExecutor
	case a.Risk > Read && d.Record == nil:
		p.Err = ErrNoRecorder
	case a.Preview != nil:
		r := d.Exec.Run(ctx, a.Preview)
		p.Preview = &r
	}
	return p
}

// Finish runs a prepared action's steps if agreed is true (Read actions
// are always agreed), stopping at the first that fails, and records the
// attempt whatever happened. A Change or Destroy action is recorded twice:
// once before its steps run (Entry.Started), so that nothing changes
// without a record, and once with how it ended. If that first record
// cannot be written, no step runs.
func (d Doer) Finish(ctx context.Context, p Prepared, agreed bool) Outcome {
	a := p.Action
	if p.start.IsZero() {
		p.start = d.now()
	}
	out := Outcome{Plan: p.Plan, Preview: p.Preview, Err: p.Err}
	if out.Err == nil && a.Risk > Read && !agreed {
		out.Err = ErrDeclined
	}
	entry := func() Entry {
		return Entry{Time: p.start, Name: a.Name, Target: a.Target, Risk: a.Risk.String(),
			Commands: out.Plan.Commands, Previewed: out.Preview != nil, Asked: a.Risk > Read && p.Err == nil}
	}
	if out.Err == nil && a.Risk > Read {
		// Finish can be reached without Prepare having checked this.
		if d.Record == nil {
			out.Err = ErrNoRecorder
		} else {
			e := entry()
			e.Agreed, e.Started = true, true
			if err := d.Record.Record(e); err != nil {
				out.RecordErr = err
				out.Err = fmt.Errorf("%w: %v", ErrNotRecorded, err)
				return out
			}
		}
	}
	if out.Err == nil {
		out.Agreed = true
		for _, s := range a.Steps {
			if err := ctx.Err(); err != nil {
				out.Err = err
				break
			}
			r := d.Exec.Run(ctx, s)
			out.Results = append(out.Results, r)
			if !r.OK() {
				break
			}
		}
	}
	if d.Record != nil {
		e := entry()
		e.Agreed, e.Ran, e.Seconds = out.Agreed, len(out.Results), d.now().Sub(p.start).Seconds()
		if n := len(out.Results); n > 0 {
			e.Exit = out.Results[n-1].Exit
			if err := out.Results[n-1].Err; err != nil {
				e.Error = err.Error()
			}
		}
		if out.Err != nil {
			e.Error = out.Err.Error()
		}
		out.RecordErr = d.Record.Record(e)
	}
	return out
}

// Do carries a through: Prepare, ask (never for a Read action, and never
// without an Asker for any other), Finish. It never runs a step of a
// Change or Destroy action unless the Asker agreed and the record that it
// is about to run was written, and records the attempt whether it ran,
// failed or was declined.
func (d Doer) Do(ctx context.Context, a Action) Outcome {
	p := d.Prepare(ctx, a)
	if p.NeedsAsking() && d.Ask == nil {
		p.Err = ErrNoAsker
	}
	agreed := true
	if p.NeedsAsking() {
		agreed = d.Ask.Ask(p.Plan, p.Preview)
	}
	return d.Finish(ctx, p, agreed)
}
