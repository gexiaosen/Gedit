package components

import "github.com/egoist/mygo/ui"

// ButtonVariant weights a button on its surface.
//
//   - Primary: the single main action of the surface; accent fill, accent
//     text. Use at most one per row or panel.
//   - Secondary: the default action when no primary dominates; neutral face
//     with a border, matching the framework's quiet button.
//   - Ghost: a quiet action on toolbars and cards; no face until hovered.
//   - Danger: a destructive action that also warns by color; tinted danger
//     background with danger text.
type ButtonVariant string

const (
	ButtonPrimary   ButtonVariant = "primary"
	ButtonSecondary ButtonVariant = "secondary"
	ButtonGhost     ButtonVariant = "ghost"
	ButtonDanger    ButtonVariant = "danger"
)

// ButtonState is the static visual state a preview or snapshot shows. The
// live control reports its own hover and pressed state through the framework;
// this enum exists so the gallery and tests can render every state side by
// side, and so a fixed snapshot can freeze one.
type ButtonState string

const (
	// StateDefault is the resting control.
	StateDefault ButtonState = ""
	// StateHovered shows the pointer-over face.
	StateHovered ButtonState = "hovered"
	// StatePressed shows the pressed face.
	StatePressed ButtonState = "pressed"
	// StateDisabled shows the inactive, non-interactive face.
	StateDisabled ButtonState = "disabled"
	// StateLoading shows a busy control: a spinner replaces the label and the
	// control cannot be clicked.
	StateLoading ButtonState = "loading"
)

// ButtonOptions configures a Button.
type ButtonOptions struct {
	// Variant picks the visual weight; Primary is the main action.
	Variant ButtonVariant
	// State freezes a static visual state for previews and snapshots; leave
	// StateDefault for an interactive button.
	State ButtonState
	// Label is the text shown after the optional glyph or icon.
	Label string
	// Glyph is a short text glyph (←, ⋯, ＋) drawn before Label.
	Glyph string
	// Icon is an optional SVG drawn before Label.
	Icon *ui.SVG
	// Tooltip names the control on hover; it also fills the accessibility
	// label when Label alone is ambiguous.
	Tooltip string
	// Disabled makes the control inactive and dimmed.
	Disabled bool
	// Loading switches the control to its busy look.
	Loading bool
}

// buttonColors resolves the background, foreground and border for a variant
// in a frozen state. Transparent faces are a zero ui.Color; the caller skips
// painting a zero background or border.
func buttonColors(t *ui.Theme, v ButtonVariant, s ButtonState) (bg, fg, border ui.Color) {
	switch v {
	case ButtonPrimary:
		bg, fg, border = t.Accent, t.AccentText, ui.Color{}
		switch s {
		case StateHovered:
			bg = t.AccentHover
		case StatePressed:
			bg = t.AccentPressed
		}
	case ButtonSecondary:
		bg, fg, border = t.Surface, t.Text, t.Border
		switch s {
		case StateHovered:
			bg = t.SurfaceHover
		case StatePressed:
			bg = t.SurfacePressed
		}
	case ButtonGhost:
		bg, fg, border = ui.Color{}, t.Text, ui.Color{}
		switch s {
		case StateHovered:
			bg = t.SurfaceHover
		case StatePressed:
			bg = t.SurfacePressed
		}
	case ButtonDanger:
		bg, fg, border = t.Danger.Alpha(0.12), t.Danger, t.Danger.Alpha(0.35)
		switch s {
		case StateHovered:
			bg = t.Danger.Alpha(0.18)
		case StatePressed:
			bg = t.Danger.Alpha(0.24)
		}
	}
	if s == StateDisabled {
		bg, fg, border = t.Surface, t.TextMuted, t.Border
	}
	return bg, fg, border
}

// Button builds one button. The returned element still exposes Clicked, so
// the caller polls it the same way as a framework button:
//
//	if components.Button(c, components.ButtonOptions{Variant: components.ButtonPrimary, Label: "保存"}).Clicked() {
//		save()
//	}
func Button(c *ui.Context, opts ButtonOptions) ui.Element {
	t := c.Theme()
	disabled := opts.Disabled || opts.State == StateDisabled ||
		opts.State == StateLoading || opts.Loading
	loading := opts.Loading || opts.State == StateLoading

	// Live Primary and Secondary reuse the framework's own button so their
	// hover, pressed and focus-ring faces keep the theme's three face colors.
	// Frozen states, Ghost and Danger paint their own face on ButtonBase.
	live := opts.State == StateDefault && !disabled
	switch {
	case opts.Variant == ButtonPrimary && live:
		el := ui.PrimaryButton(c, "")
		styleButtonContent(c, el, opts, loading)
		return el
	case opts.Variant == ButtonSecondary && live:
		el := ui.Button(c, "")
		styleButtonContent(c, el, opts, loading)
		return el
	}

	el := ui.ButtonBase(c)
	bg, fg, border := buttonColors(t, opts.Variant, opts.State)
	vpad, hpad := ButtonPadding(t)
	el.Padding(vpad, hpad).Gap(t.Space(1.5)).Radius(t.Radius)
	if bg.A > 0 {
		el.Background(bg)
	}
	if border.A > 0 {
		el.Border(1, border)
	}
	el.TextColor(fg)
	if disabled {
		el.Disabled(true)
	}
	if opts.Tooltip != "" {
		el.Tooltip(opts.Tooltip)
	}
	styleButtonContent(c, el, opts, loading)
	return el
}

// styleButtonContent fills a button's child row: spinner, icon, glyph and
// label, in the order a control reads left to right.
func styleButtonContent(c *ui.Context, el ui.Element, opts ButtonOptions, loading bool) {
	if opts.Label == "" && opts.Glyph == "" && opts.Icon == nil && !loading {
		return
	}
	el.Children(func() {
		if loading {
			ui.Spinner(c).FontSize(12).Label(opts.Label)
		}
		if opts.Icon != nil {
			ui.Icon(c, opts.Icon).Size(15, 15)
		}
		if opts.Glyph != "" {
			ui.Text(c, opts.Glyph).FontSize(12)
		}
		if opts.Label != "" {
			ui.Text(c, opts.Label)
		}
	})
}

// IconButtonOptions configures a square toolbar button without a text label
// of its own. It reproduces the back / forward and search-toggle buttons the
// app already draws: 24×22, zero padding, glyph centered, tooltip and
// accessibility label.
type IconButtonOptions struct {
	// Glyph is the short text glyph shown in the button.
	Glyph string
	// Icon is an optional SVG; it replaces the glyph when set.
	Icon *ui.SVG
	// Label names the control for assistive technology and the tooltip.
	Label string
	// Tooltip overrides the hover hint; Label is reused when empty.
	Tooltip string
	// Disabled greys the button out.
	Disabled bool
	// Active highlights the button as switched on (regex / pinyin toggles).
	Active bool
	// Width / Height override the 24×22 default square.
	Width, Height float32
}

// IconButton builds a square toolbar button on the framework's quiet button
// look, so it keeps the theme's surface face, border and hover / pressed faces.
// The returned element exposes Clicked:
//
//	back := components.IconButton(c, components.IconButtonOptions{Glyph: "←", Label: "后退"})
//	if back.Clicked() { history.Back() }
func IconButton(c *ui.Context, opts IconButtonOptions) ui.Element {
	t := c.Theme()
	w, h := opts.Width, opts.Height
	if w == 0 {
		w = 24
	}
	if h == 0 {
		h = 22
	}
	el := ui.Button(c, "")
	el.Size(w, h).Padding(0, 0).Center().Radius(t.Radius)
	if opts.Active {
		el.Background(t.SurfacePressed)
	}
	if opts.Disabled {
		el.Disabled(true)
	}
	if opts.Label != "" {
		el.Label(opts.Label)
	}
	tooltip := opts.Tooltip
	if tooltip == "" {
		tooltip = opts.Label
	}
	if tooltip != "" {
		el.Tooltip(tooltip)
	}
	el.Children(func() {
		if opts.Icon != nil {
			ui.Icon(c, opts.Icon).Size(15, 15)
		}
		if opts.Glyph != "" {
			ui.Text(c, opts.Glyph).FontSize(12)
		}
	})
	return el
}

// IconTextButton builds a secondary button that pairs an icon with a label;
// it is a thin preset over Button rather than a separate widget.
func IconTextButton(c *ui.Context, opts ButtonOptions) ui.Element {
	if opts.Variant == "" {
		opts.Variant = ButtonSecondary
	}
	return Button(c, opts)
}

// ToolbarGroup lays a row of toolbar controls out with the standard gap.
// Buttons and separators inside share the toolbar's quiet face.
func ToolbarGroup(c *ui.Context, fn func()) ui.Element {
	return ui.Row(c).Gap(4).AlignItems(ui.Center).Children(fn)
}

// ToolbarSeparator draws a vertical hairline between toolbar groups.
func ToolbarSeparator(c *ui.Context) ui.Element {
	t := c.Theme()
	return ui.Row(c).Children(func() {
		ui.Box(c).Width(1).Height(16).Background(t.Border).Margin(0, t.Space(1))
	})
}
