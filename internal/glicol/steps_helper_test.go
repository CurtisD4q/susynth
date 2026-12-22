package glicol

// SeqSteps is SeqStepsAt at the set's own tempo.
func SeqSteps(code string) map[string]Steps {
	s := Parse(code)
	return s.steps(s.Tempo)
}

// SeqStepsAt is the steps of code played at bpm.
func SeqStepsAt(code string, bpm float64) map[string]Steps { return Parse(code).steps(bpm) }
