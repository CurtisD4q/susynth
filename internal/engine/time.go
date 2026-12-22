package engine

// SetTime gives the set's time signature: bars are then num notes of 1/den
// long. A beat stays a quarter note, as the tempo counts it.
func (e *Engine) SetTime(num, den int) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if num <= 0 || den <= 0 {
		num, den = 4, 4
	}
	e.num, e.den = num, den
}

// Bar is how many beats (quarter notes) a bar has.
func (e *Engine) Bar() float64 {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.bar()
}

func (e *Engine) bar() float64 {
	if e.num <= 0 || e.den <= 0 {
		return BeatsPerCycle
	}
	return float64(e.num) * 4 / float64(e.den)
}

// counts is how many beats a bar is counted in.
func (e *Engine) counts() int {
	if e.num <= 0 {
		return BeatsPerCycle
	}
	return e.num
}
