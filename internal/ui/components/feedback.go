package components

import "github.com/egoist/mygo/ui"

// CardOptions configures a surface card: a titled panel on its own face,
// separated from the background by a hairline border.
type CardOptions struct {
	// Title is the card's heading, bold and 13.
	Title string
	// Detail is the secondary line under the title, muted and 11.
	Detail string
	// Children builds the optional card body below the title block.
	Children func()
	// Footer builds an optional trailing row (actions, metadata) at the
	// bottom of the card.
	Footer func()
}

// Card builds a card. The returned element is the card's root.
func Card(c *ui.Context, opts CardOptions) ui.Element {
	t := c.Theme()
	card := ui.Column(c).Gap(t.Space(1)).Padding(t.Space(2)).Radius(t.Radius).
		Background(t.Surface).Border(1, t.Border)
	card.Children(func() {
		if opts.Title != "" {
			ui.Text(c, opts.Title).FontSize(13).Bold()
		}
		if opts.Detail != "" {
			ui.Text(c, opts.Detail).FontSize(11).TextColor(t.TextMuted)
		}
		if opts.Children != nil {
			opts.Children()
		}
		if opts.Footer != nil {
			opts.Footer()
		}
	})
	return card
}

// ListItemOptions configures one row of a list: a leading mark, a two-line
// title / subtitle block, optional detail text and a trailing control.
type ListItemOptions struct {
	// Title is the primary line.
	Title string
	// Subtitle is the secondary muted line under the title.
	Subtitle string
	// Detail is a short right-aligned muted piece of metadata (date, count).
	Detail string
	// Leading builds an optional leading icon or mark; it does not shrink.
	Leading func()
	// Trailing builds an optional trailing control (button, badge, chevron).
	Trailing func()
	// Selected paints the row with the pressed surface.
	Selected bool
}

// ListItem builds a list row that stretches to its parent width.
func ListItem(c *ui.Context, opts ListItemOptions) ui.Element {
	t := c.Theme()
	row := ui.Row(c).Gap(t.Space(1.5)).Padding(t.Space(1), t.Space(1.5)).
		AlignItems(ui.Center).FillWidth()
	if opts.Selected {
		row.Background(t.SurfacePressed)
	}
	row.Children(func() {
		if opts.Leading != nil {
			opts.Leading()
		}
		body := ui.Column(c).Grow(1).Gap(1)
		body.Children(func() {
			ui.Text(c, opts.Title).FontSize(13).MaxLines(1)
			if opts.Subtitle != "" {
				ui.Text(c, opts.Subtitle).FontSize(11).TextColor(t.TextMuted).MaxLines(1)
			}
		})
		if opts.Detail != "" {
			ui.Text(c, opts.Detail).FontSize(11).TextColor(t.TextMuted).MaxLines(1)
		}
		if opts.Trailing != nil {
			opts.Trailing()
		}
	})
	return row
}

// ChipOptions configures a small pill tag. Active chips take the accent
// fill; quiet chips sit on the secondary surface.
type ChipOptions struct {
	// Text is the tag label.
	Text string
	// Icon is an optional leading SVG.
	Icon *ui.SVG
	// Active switches the chip to the accent face.
	Active bool
}

// Chip builds a tag pill.
func Chip(c *ui.Context, opts ChipOptions) ui.Element {
	t := c.Theme()
	bg, fg := SurfaceAlt(t), Muted(t)
	if opts.Active {
		bg, fg = Accent(t), OnAccent(t)
	}
	chip := ui.Row(c).Gap(t.Space(1)).Padding(t.Space(0.75), t.Space(2)).Radius(999).
		Background(bg).TextColor(fg)
	chip.Children(func() {
		if opts.Icon != nil {
			ui.Icon(c, opts.Icon).Size(13, 13)
		}
		ui.Text(c, opts.Text).FontSize(11)
	})
	return chip
}

// BadgeTone picks the badge's color role.
type BadgeTone int

const (
	// BadgeNeutral is a quiet count or status on the secondary surface.
	BadgeNeutral BadgeTone = iota
	// BadgeAccent emphasizes a count or status with the accent fill.
	BadgeAccent
	// BadgeDanger marks attention or error, in the danger tint.
	BadgeDanger
)

// BadgeOptions configures a short status pill, smaller and denser than a
// chip because it usually sits beside a sidebar label or list title.
type BadgeOptions struct {
	// Text is the badge content, usually a count or a short state.
	Text string
	// Tone picks the color role.
	Tone BadgeTone
}

// Badge builds a status pill.
func Badge(c *ui.Context, opts BadgeOptions) ui.Element {
	t := c.Theme()
	var bg, fg ui.Color
	switch opts.Tone {
	case BadgeAccent:
		bg, fg = Accent(t), OnAccent(t)
	case BadgeDanger:
		bg, fg = DangerTint(t), Danger(t)
	default:
		bg, fg = SurfaceAlt(t), Muted(t)
	}
	badge := ui.Row(c).Padding(t.Space(0.5), t.Space(1.75)).Radius(999).Background(bg).TextColor(fg)
	badge.Children(func() {
		ui.Text(c, opts.Text).FontSize(10.5)
	})
	return badge
}

// EmptyStateView pairs the empty-state root with its optional action button,
// so the caller can poll Action.Clicked() without reaching into children.
type EmptyStateView struct {
	// Root is the outer centered column; use it for layout.
	Root ui.Element
	// Action is the optional action button, zero when ActionLabel is empty.
	Action ui.Element
}

// EmptyStateOptions configures an empty pane: a centered title and detail
// hint, with an optional secondary action.
type EmptyStateOptions struct {
	// Title is the primary muted line.
	Title string
	// Detail is the secondary muted hint under the title.
	Detail string
	// ActionLabel enables the optional action button; empty hides it.
	ActionLabel string
}

// EmptyState builds the centered, low-contrast state shown when a list or
// pane has no content yet.
func EmptyState(c *ui.Context, opts EmptyStateOptions) EmptyStateView {
	t := c.Theme()
	root := ui.Column(c).Grow(1).Justify(ui.Center).AlignItems(ui.Center).Gap(t.Space(1.5))
	var action ui.Element
	root.Children(func() {
		if opts.Title != "" {
			ui.Text(c, opts.Title).FontSize(13).TextColor(t.TextMuted)
		}
		if opts.Detail != "" {
			ui.Text(c, opts.Detail).FontSize(11).TextColor(t.TextMuted)
		}
		if opts.ActionLabel != "" {
			action = Button(c, ButtonOptions{Variant: ButtonSecondary, Label: opts.ActionLabel})
		}
	})
	return EmptyStateView{Root: root, Action: action}
}

// SkeletonOptions configures a placeholder block shown while content loads.
type SkeletonOptions struct {
	// Width fixes the bar width; zero is 120 DIPs.
	Width float32
	// Height fixes the bar height; zero is 12 DIPs.
	Height float32
	// Radius overrides the theme corner radius.
	Radius float32
}

// Skeleton builds a neutral placeholder bar on the secondary surface.
func Skeleton(c *ui.Context, opts SkeletonOptions) ui.Element {
	t := c.Theme()
	w, h, r := opts.Width, opts.Height, opts.Radius
	if w == 0 {
		w = 120
	}
	if h == 0 {
		h = 12
	}
	if r == 0 {
		r = Radius(t)
	}
	return ui.Box(c).Width(w).Height(h).Radius(r).Background(SurfaceAlt(t))
}

// DividerOptions configures a hairline separation between groups.
type DividerOptions struct {
	// Vertical draws a short vertical rule instead of a horizontal line.
	Vertical bool
	// Margin controls the space around the rule; zero is one grid step.
	Margin float32
}

// Divider draws a theme-colored hairline. Horizontal rules stretch to the
// parent width; vertical rules are 16 DIPs tall for toolbars and rows.
func Divider(c *ui.Context, opts DividerOptions) ui.Element {
	t := c.Theme()
	margin := opts.Margin
	if margin == 0 {
		margin = t.Space(1)
	}
	if opts.Vertical {
		return ui.Box(c).Width(1).Height(16).Background(t.Border).Margin(0, margin)
	}
	return ui.Box(c).Height(1).FillWidth().Background(t.Border).MarginY(margin)
}

// Kbd builds a keyboard-key hint: a small mono pill on the secondary
// surface, showing one shortcut such as ⌘K or Esc.
func Kbd(c *ui.Context, keys string) ui.Element {
	t := c.Theme()
	kbd := ui.Row(c).Padding(t.Space(0.6), t.Space(1.5)).Radius(6).
		Background(SurfaceAlt(t)).Border(1, t.Border)
	kbd.Children(func() {
		ui.Text(c, keys).Font("monospace").FontSize(11).TextColor(t.TextMuted)
	})
	return kbd
}
