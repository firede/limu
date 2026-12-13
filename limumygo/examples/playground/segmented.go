package main

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// segmented is a segmented control of labels, of which selected holds the index of the one
// chosen, drawn as the website's: a pill behind the segment chosen, on a track of the
// panel's color. Its colors are the theme's, which the appearances give the site's.
func segmented(selected *ui.Signal[int], labels ...string) ui.Element {
	const pill = 999
	parts := ui.SegmentedBase(selected)
	track := parts.Group.Style(s.Radius(pill), s.Background(s.Palette.Surface))
	track.Children(func() {
		for _, label := range labels {
			// The labels not chosen are muted, rather than the chosen one bold, so that a
			// choice does not change the segments' widths.
			strong := s.TextColor(s.Palette.Inverse)
			parts.Segment().Style(
				s.Padding(3, 12), s.Radius(pill), s.TextColor(s.Palette.TextMuted),
				s.Hover(strong), s.Checked(strong, s.Background(s.Palette.Border)),
			).Children(func() {
				ui.Text(label).Style(s.SingleLine(true))
			})
		}
	})
	return track
}
