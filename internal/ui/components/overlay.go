package components

import "github.com/egoist/mygo/ui"

// PopoverOptions configures a small anchored popover panel. The helper adds
// the shared panel chrome (surface face, hairline, radius, padding) and an
// optional title; the framework's Popover keeps the anchor, open state and
// the placement rules.
type PopoverOptions struct {
	// Anchor is the element the panel attaches to; it must be built before
	// the popover.
	Anchor ui.Element
	// Open points to the open state the panel shares with its anchor.
	Open *bool
	// Title is an optional bold heading at the top of the panel.
	Title string
	// Content builds the panel body.
	Content func()
	// Width fixes the panel width; zero is the natural width.
	Width float32
}

// Popover builds an anchored panel with the shared card look.
func Popover(c *ui.Context, opts PopoverOptions) ui.Element {
	t := c.Theme()
	return ui.Popover(c, opts.Anchor, opts.Open, func() {
		panel := ui.Column(c).Gap(t.Space(1.5)).Padding(t.Space(2)).Radius(t.Radius).
			Background(t.Surface).Border(1, t.Border)
		if opts.Width > 0 {
			panel = panel.Width(opts.Width)
		}
		panel.Children(func() {
			if opts.Title != "" {
				ui.Text(c, opts.Title).FontSize(13).Bold()
			}
			if opts.Content != nil {
				opts.Content()
			}
		})
	})
}

// ModalOptions configures a centered modal sheet with a header, body and
// optional footer. The helper supplies the panel chrome; the framework's
// Modal owns the dimmed backdrop, focus trapping and Escape close.
type ModalOptions struct {
	// Open points to the modal's open state.
	Open *bool
	// Title is the header heading.
	Title string
	// CloseLabel enables the header close button; empty hides it. The button
	// clears Open when clicked; the framework still closes on Escape.
	CloseLabel string
	// Content builds the modal body below the header.
	Content func()
	// Footer builds a right-aligned action row; pass a Row with Justify End.
	Footer func()
	// Width fixes the panel width; zero is 420 DIPs.
	Width float32
}

// Modal builds a centered sheet with the shared card look and a header row:
// title on the left, close action on the right.
func Modal(c *ui.Context, opts ModalOptions) ui.Element {
	t := c.Theme()
	width := opts.Width
	if width == 0 {
		width = 420
	}
	return ui.Modal(c, opts.Open, func() {
		panel := ui.Column(c).Width(width).Gap(t.Space(2)).Padding(t.Space(2.5)).
			Radius(t.Radius).Background(t.Surface).Border(1, t.Border)
		panel.Children(func() {
			header := ui.Row(c).Gap(t.Space(1.5)).AlignItems(ui.Center)
			header.Children(func() {
				ui.Text(c, opts.Title).FontSize(15).Bold().Grow(1)
				if opts.CloseLabel != "" {
					close := Button(c, ButtonOptions{Variant: ButtonGhost, Label: opts.CloseLabel})
					if close.Clicked() {
						*opts.Open = false
					}
				}
			})
			if opts.Content != nil {
				opts.Content()
			}
			if opts.Footer != nil {
				opts.Footer()
			}
		})
	})
}

// SegmentedOptions configures a segmented control: a switch between a small
// set of mutually exclusive views.
type SegmentedOptions struct {
	// Selected points to the index of the chosen label.
	Selected *int
	// Labels are the segment titles.
	Labels []string
	// Label names the control for assistive technology.
	Label string
	// FillEqually stretches the control to its parent and shares the width
	// equally among segments.
	FillEqually bool
}

// SegmentedControl builds a segmented switch. The returned element forwards
// Changed so the caller can react to a new segment.
func SegmentedControl(c *ui.Context, opts SegmentedOptions) ui.Element {
	el := ui.Segmented(c, opts.Selected, opts.Labels...)
	if opts.Label != "" {
		el.Label(opts.Label)
	}
	if opts.FillEqually {
		el.FillEqually()
	}
	return el
}

// TabStripOptions configures a row of tabs switching document-style views.
type TabStripOptions struct {
	// Selected points to the index of the chosen tab.
	Selected *int
	// Labels are the tab titles.
	Labels []string
	// Label names the control for assistive technology.
	Label string
}

// TabStrip builds a tab row. The returned element forwards Changed.
func TabStrip(c *ui.Context, opts TabStripOptions) ui.Element {
	el := ui.Tabs(c, opts.Selected, opts.Labels...)
	if opts.Label != "" {
		el.Label(opts.Label)
	}
	return el
}
