package mint

// Zoom: one pane of a screen, filling the page.
//
// z on a screen with more than one pane opens the focused pane on a page
// of its own, the way a window is maximised; z again (or back) returns to
// the screen with every pane as it was. The zoomed pane is the same pane:
// its selection, scroll and anything typed into it are shared, the
// screen's own keys still work, and it keeps refreshing. A screen that
// takes its own keys (Grab) calls Ctx.Zoom instead.

// Zoom opens the focused pane to fill the page, or, on a zoomed pane, goes
// back to the whole screen. It does nothing on a screen with one pane.
func (c *Ctx) Zoom() { c.nav.op = "zoom" }

// canZoom reports whether s has a pane to zoom: more than one pane, and
// the focus on a pane (not the dock).
func (s *Screen) canZoom() bool {
	return s.zoomOf == nil && s.paneCount() > 1 && s.focus >= 0 && s.focus < s.paneCount()
}

// zoomed is a screen showing only pane index of s.
func (s *Screen) zoomed(index int) *Screen {
	z := &Screen{
		Icon: s.Icon, Title: s.paneTitle(index), Breadcrumb: s.Breadcrumb, Context: s.Context,
		Status: s.Status, SectionSpacing: s.SectionSpacing, Boxed: s.Boxed,
		Keys: s.Keys, Grab: s.Grab, Every: s.Every, Drop: s.Drop,
		zoomOf: s,
	}
	if s.Hints != "" && s.Grab != nil {
		z.Hints = s.Hints // a screen that names its own keys keeps naming them
	} else {
		z.Hints = " ↑↓ move   ⏎ open   z all panes   b back   q quit "
	}
	take := func() {
		z.Sections = s.sectionsAt(index)
		z.ui = s.uiAt(index)
		z.Banner = s.Banner
		if index <= 0 {
			z.Draw, z.TopInfo = s.Draw, s.TopInfo
		} else if p := s.paneAt(index); p != nil {
			z.Draw, z.TopInfo = p.Draw, p.Info
		}
	}
	take()
	// The whole screen keeps refreshing behind the zoomed pane, so what
	// the pane shows stays current and the other panes are right on
	// return.
	z.Refresh = func(*Screen) {
		if s.Refresh != nil {
			s.Refresh(s)
		}
		s.refreshSplitPanes()
		take()
	}
	if s.Poll != nil {
		z.Poll = func(*Screen) bool { return s.Poll(s) }
	}
	return z
}
