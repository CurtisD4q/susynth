# A loop longer than a bar, as its set is mixed out

A set that is mixed out gets new names for its chains, and Glicol starts a chain it has not
seen from its top. In a loop of one bar nobody hears that, since a mix comes in on the bar
line. A loop of two bars (`pad: speed 0.5 >> seq 48 55`), mixed out after an odd number of
bars, plays its first bar twice.

**What susynth tells the module.** Only susynth knows when Glicol took each chain in: a chain
added at bar 5 counts from bar 5. So it asks one new question, `Turned` (`lang.Turner`): here
is the code of the set going out, as the engine is to have it, and for each of its chains how
many beats it has played on the bar line where the mix comes in. The module writes each `seq`
so that its first step is the one due then, and answers with the code and with how far round
it turned what each heard chain plays. susynth turns the levels and lengths of the notes by as
much. The module leaves alone the chains its score shapes, which it turns already.

**Old and new together.** It is an ability of its own.

| | |
|---|---|
| a new susynth, an older module | the module does not say it can, and is not asked: the loop begins from its top, as now |
| an older susynth, a new module | susynth passes over an ability it does not know, and never asks: as now |

**A mix that falls inside a word.** At `speed 0.29167` with 64 words the bar line falls part-way
through one. The words are then written with their notes inside them (`_60_`), as swing is. A
note is within 1/192 of a word of its place: half a millisecond in that set.

**What still cannot be done.**

- A note that is sounding on the bar line is cut there, and is not struck again. So is the tail
  of a `plate`, `reverb` or `delay` written in the chain. That is so of every chain mixed out.
- What is not a `seq` begins anew: a slow `sin`, `saw` or `imp` that moves a filter, say.
- A `choose` picks other notes, as it does each time round.
- A `seq` with a word susynth does not take for notes and rests, or a speed that is not a
  number, begins from its top.
- If the tempo was changed while the set played, a loop stands where Glicol had it, which may
  not be on a beat; it goes on from there.
