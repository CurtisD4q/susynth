package main

import (
	_ "embed"
	"strings"

	"github.com/CurtisD4q/susynth/kit/lang"
)

// agentsText is what susynth guide agents prints.
//
//go:embed agents.txt
var agentsText string

// mixingText is what susynth guide mixing prints.
//
//go:embed mixing.txt
var mixingText string

// guideSet and guideTraps are what the guide says in the sets' language:
// the parts under a set's comments, and what trips people up that is the
// language's own. They are the language's to give (lang.Exampler), and
// are nothing in a language that gives none.
func guideSet() string   { return exampleOf(lang.ExampleGuideSet, "") }
func guideTraps() string { return exampleOf(lang.ExampleGuideTraps, "") }

// guideSample says whose samples susynth samples lists, and how the
// language's code names one.
func guideSample() string {
	name := language.Describe().Name
	said := strings.ToUpper(name[:1]) + name[1:] + "'s own samples"
	if word := exampleOf(lang.ExampleSampleWord, "NAME"); word != "" {
		said += " (" + word + ")"
	}
	return said
}

// guideText is what susynth guide prints: how to make a song from a
// shell, start to finish. It is the notes that everyone who made songs
// this way ended up writing for themselves, kept here so they are written
// once and stay true to the program. No line of it is in a language's
// code: those come from the language.
func guideText() string {
	return inWords(`susynth guide — making a song from a shell

FROM AN IDEA
  Write what was asked for as a plan first, in words that have one meaning each:
  susynth plan format              how a plan is written, and what may be guessed
  susynth plan words               every word for a sound, and exactly what it sets
  susynth plan song.plan           what is wrong, missing or guessed in one
  susynth compose song.plan        the set it says, balanced: song{.ext}
  susynth compose -part bass song.plan   one part of it, written into the set that is there
  susynth roll -w song.plan        chance chooses some of what the plan leaves open
  susynth hear song{.ext}         what it sounds like, in facts: clashes, crowding, loops
  susynth guide agents             all of this for an AI agent, turn by turn
  susynth guide mixing             a clear mix in five steps, for a beginner

  The set is written in {Lang} and its sounds are made with effects, so compose and
  part need two modules, {Lang} and Sonic Pi. susynth modules says which modules are
  here, and where to get one that is not.

THE STEPS
  1. Write the set: comments at the top say the song, {parts} below make the sound.
  2. susynth check song{.ext}          every mistake, with its line
  3. susynth balance -w song{.ext}     each {part} to the level of its job
  4. susynth render -levels song{.ext} how loud each track is in each section
  5. susynth render -o song.wav song{.ext}
     A song with sections is rendered whole, with 4 seconds more for what rings on.
     Read the plug-in lines it prints: each says the notes it played or the blocks it ran.

A SET
  {//} title Night Bus
  {//} bpm 116
  {//} master -14 lufs                      the loudness a render is brought to
  {//} section intro 4 bars: kick hat       who plays in each part of the song
  {//} section main 8 bars: all
  {//} intro level -6 dB                    a section's level, against the rest
  {//} bass plays Nekobi                    an instrument plug-in plays the {part}'s notes
  {//} set "Nekobi" "Cutoff" 30             one of its controls
  {//} lfo "Nekobi" "Cutoff" sine 4 beats depth 0.4   and it swings, a cycle in 4 beats, over 0.4 of its range
  {//} time 3/4                            bars of three beats; 4/4 if it does not say
  {//} chords Gm Eb Cm D                   the song's chords, a bar each; {//} chorus chords Bb F is a section's
  {//} bass follows roots                  its rhythm on the roots; pad follows chords, lead follows tones
  {//} keys arp up 16ths                   the chord a note at a time; {//} pad strum 20ms spreads it
  {//} fit \take to 16ths                  a recording's hits moved to the beat (at 60%, part of the way)
  {//} chop plays slices of \take         a note for each of its hits, from 60 up (8 slices of: equal ones)
  {//} bass slide 0.1                     notes glide from the one before; notes 2 5, bars 3 to 4, in chorus
  {//} drummer drill, busy 0.6, fill every 8   a part for each {part} named kick, snare, hat...
  {//} pattern hook: 67 _ 70 _             notes with a name
  {//} lead in chorus: hook, up 12, double speed   what a {part} plays in a section
  {//} hat in chorus: from bar 5, stop 2 beats early   when it comes in there, and stops
  {//} keys1 keys2 keys3 plays sfz piano    a sampled instrument; one line can name several {parts}
  {//} hook plays voice ah oh ee           the built-in singer: a vowel a note, in turn
  {//} sub plays tone sine                  a sine, a bell (tone bell decay 1200), noise...
  {//} bass through filter high_cut 400     a cut after everything else, on any {part}
  {//} pad plays voice choir oo             four singers; soprano alto tenor bass, or by pitch
                                          `) + `(susynth web set.glicol writes voices for glicol.org)` + inWords(`
  {//} lead plays Surge XT preset Brass     a plug-in's own preset, by part of its name
  {//} keys plays vst3:Dexed preset E.PIANO  a VST3 synth's own sounds are presets too
  {//} lead through ZamDelay                an effect plug-in, or one of the Sonic Pi module's (reverb, echo...)
  {//} bus hall through Dragonfly Hall Reverb
  {//} keys1 keys2 keys3 sends 0.3 to hall
  {//} bass ducks under kick 0.5
  {//} bass level 0.8                       a {part}'s fader, 0 to 1.5
  {//} move 16 filter bass 1200 over 4      a change at a beat, over some beats
  {//} lead vel 100 60 80                   each note's level; lead len 2 its length, in steps
`) + guideSet() + inWords(`
FINDING NAMES
  susynth samples                  `) + guideSample() + inWords(` and your banks
  susynth instruments              sampled instruments to install (piano, rhodes, bass...)
  susynth plugins                  the CLAP and VST3 plug-ins found
  susynth plugins "Nekobi"         one plug-in's controls, their ranges, and its presets
  susynth plugins check            which plug-ins work as they come, and which do not
  susynth plugins suggest          free synths and effects that play here, and how to install them
  susynth chords -plays "sfz piano" -name keys "Am F C G"
                                          {parts} for chords, ready to paste

LEVELS
  balance reads a {part}'s job from its name and sets its level to where that job
  sits in a mix (dB, where the part plays, before the master):
    kick -17   snare -24   clap -25   hat -31   open -34   ride -33   perc -33   crash -32
    bass -18   sub -22     acid -21   drums or kit (a whole kit on one {part}) -21
    lead -23   melody -23  pluck -24  piano -24 keys -25   chords -25 arp -26    stab -28
    pad -28    organ -28   strings -27  bell -32  drone -30  riser -38  air, wash, noise -40
  A name that ends in a number (keys2, pad_3) is one voice of several and sits 6 dB
  lower; a name such as bass_verse or deep_bass has the job of the word in it.
  A {part} with any other name is left as it is.

WHAT TRIPS PEOPLE UP
  - A mul at the end of a {part} does nothing to an instrument plug-in's level: use
    {//} NAME gain +6 dB (from -24 to +24), {//} NAME level, or the plug-in's own volume.
  - Nekobi starts at Volume 75: {//} set "Nekobi" "Volume" 100 is 3 dB more, and with
    its fader at 1.5 it sits with a bass.
  - A fader stops at 1.5. If a part is still too quiet, {//} NAME gain lifts it by up
    to 24 dB, on top of its fader.
  - Each name is one copy of a plug-in: a second {part} that names Kars plays
    {Lang}'s synth. Name another copy Kars#2 (its own sound and controls), or name
    several {parts} on one line ({//} c1 c2 c3 plays Kars), which gives each its own copy;
    {//} set "Kars" then sets them all. Copies are cheap: 8 of Kars render in about the
    time of one. Share an effect by putting it on a bus. A sampled instrument (sfz)
    plays as many {parts} as name it.
`) + guideTraps() + inWords(`  - A part that plays the same bar again and again can play another on every Nth
    bar: {//} bass every 4: 36 _ 48 _ (as many steps as its own bar), then
    susynth vary -w song{.ext} writes it into the {part} as plain {Lang}.
  - A reverb plug-in on a bus should have its dry level at 0, or the part is heard
    twice. The module's effects need nothing: a bus plays them alone.
  - Many effects change nothing until a control is set (compressors, EQs, some
    delays): plugins check says which.
  - Run plugins check once: from then on check and render warn about a plug-in it
    found broken, silent or doing nothing here, and name ones that work.
  - plugins check marks some effects "does nothing": the sound goes through them
    unchanged whatever their controls say. ZamVerb and ZamHeadX2 are two: they load
    their impulse responses for 44.1 kHz, and susynth runs at 48 kHz.
  - A set line names the plug-in as its plays or through line does (ZamComp, not
    clap:ZamComp); check notes one that names no plug-in of the set. A value past a
    control's range is held at its edge, and the render says so.
  - A plug-in that makes samples that are not sound is made silent and named in the
    render's warnings; pick another.
  - Nekobi is a 303: a note that begins before the last has ended slides to it and
    is not struck again. Keep its notes shorter than the gap to the next.
  - Kars with Sustain on lets notes pile up and grow louder: leave it off.
  - A comment that begins with a {part}'s name and then plays or through is an
    instruction. Write a description so that it does not (check flags one that ends
    like a sentence).
  - Drums with high peaks keep a song from reaching its loudness: the limiter holds
    8 dB at most. render -levels shows each track's peak and crest; turn the
    spikiest down.

THE EDITOR FROM A SCRIPT
  susynth -no-recovery -sink none song{.ext}     in tmux; no sound device needed
  susynth send /midi/note 64 100                   play the on-screen MIDI device
  susynth send /midi/record start | stop           record what is played as a take
  (OSC in has to be on in the settings.)

More: the README, and man susynth.
`)
}
