# Golden files

What Ruby says while each set runs (`susynth-sonicpi events`, 16 seconds), kept to check
that a change to how Ruby is run leaves what plays alone.

* `examples/`: susynth-sonicpi's own examples (`examples/*.rb`).
* `sonicpi/`: the 34 examples that ship with Sonic Pi, at the commit in
  `sonicpi/COMMIT` (Sonic Pi's `etc/examples`; the sets themselves are not kept here).

Check:

    make build
    scripts/golden.sh compare examples testdata/golden/examples
    scripts/golden.sh compare path/to/sonic-pi/etc/examples testdata/golden/sonicpi

A change that is meant to change what Ruby says (a fix to the runtime, a new
Ruby) records them again, and the diff shows what changed:

    scripts/golden.sh record examples testdata/golden/examples

The comparison leaves out each line's first column (the time Go had asked Ruby
to reach), so how often Go asks may change; what Ruby says, and in what order,
may not.
