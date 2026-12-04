package mint

// Nothing here yet.
//
// A list with nothing in it should say what it is for and what to do, not
// sit blank. Empty gives the rows for that: a mark and a few words on one
// line, a sentence under them, and the row that makes the first one.

// EmptyOpts is what an empty place says.
type EmptyOpts struct {
	Icon  string // one mark, such as ◇ or ⌕ (optional)
	Title string // what is missing, in a few words: "No runs yet"
	Text  string // one sentence: why, or what will appear here
	// Action, with OnActivate, is the row that makes the first one ("Add a
	// job"). Hint is shown at its right.
	Action     string
	Hint       string
	OnActivate func(*Ctx)
}

// Empty is the rows to show where there is nothing to list.
func Empty(o EmptyOpts) []Row {
	title := CleanLine(o.Title)
	if icon := Truncate(CleanLine(o.Icon), 2); icon != "" {
		title = icon + "  " + title
	}
	rows := []Row{Spacer(), Label(StyleHeading, title)}
	if o.Text != "" {
		rows = append(rows, Label(StyleCaption, CleanLine(o.Text))) // a label wraps to the width
	}
	if o.Action != "" && o.OnActivate != nil {
		rows = append(rows, Spacer(), Action(ActionOpts{ID: "empty-action", Label: o.Action, Hint: o.Hint, OnActivate: o.OnActivate}))
	}
	return rows
}
