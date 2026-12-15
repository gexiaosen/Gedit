package components

import "github.com/egoist/mygo/ui"

// TextFieldOptions configures a text field: single-line by default, multiline
// when Multiline is set. The control wraps the framework's bare input in the
// app's own chrome (surface face, hairline border, radius) so an icon, error
// border and read-only state follow one shared look.
type TextFieldOptions struct {
	// Value is the string the input edits in place; it must point to a stable
	// string owned by the caller (the framework mutates it in place).
	Value *string
	// Label names the field for assistive technology; it renders above the
	// control through Field.
	Label string
	// Placeholder shows a hint while Value is empty.
	Placeholder string
	// Icon is an optional leading SVG inside the field.
	Icon *ui.SVG
	// Error shows an error message below the control and paints the border
	// danger; empty means the field is valid.
	Error string
	// Description adds a neutral hint below the control; Error wins when both
	// are set.
	Description string
	// ReadOnly keeps the text readable but non-editable.
	ReadOnly bool
	// Disabled greys the field out and blocks input.
	Disabled bool
	// Multiline switches the field to a growing text area.
	Multiline bool
	// Width fixes the field width; leave zero for the natural width.
	Width float32
	// Height fixes the multiline area height; ignored for single line.
	Height float32
	// Grow lets the field take the free horizontal space of its row.
	Grow bool
}

// TextField builds a labeled text field. The returned element is the Field,
// which forwards the control's Changed / Submitted through the framework:
//
//	field := components.TextField(c, components.TextFieldOptions{Value: &name, Label: "名称"})
//	if field.Submitted() { confirm() }
func TextField(c *ui.Context, opts TextFieldOptions) ui.Element {
	t := c.Theme()
	vpad, hpad := InputPadding(t)

	field := ui.Field(c, opts.Label, func() {
		row := ui.Row(c).Gap(t.Space(1)).Padding(vpad, hpad).Radius(t.Radius).
			Background(t.Surface).Border(1, fieldBorder(t, opts.Error))
		if opts.Width > 0 {
			row = row.Width(opts.Width)
		}
		if opts.Multiline {
			if opts.Height > 0 {
				row = row.Height(opts.Height)
			}
			row = row.AlignItems(ui.Start)
		}
		row.Children(func() {
			if opts.Icon != nil {
				ui.Icon(c, opts.Icon).Size(15, 15).TextColor(t.TextMuted)
			}
			input := ui.TextInputBase(c, opts.Value)
			if opts.Multiline {
				input = ui.TextAreaBase(c, opts.Value)
			}
			if opts.Placeholder != "" {
				_ = input.Placeholder(opts.Placeholder)
			}
			_ = input.ReadOnly(opts.ReadOnly)
			if opts.Disabled {
				_ = input.Disabled(true)
			}
		})
	})
	if opts.Error != "" {
		field = field.Error(opts.Error)
	} else if opts.Description != "" {
		field = field.Description(opts.Description)
	}
	if opts.Grow {
		field = field.Grow(1)
	}
	return field
}

// fieldBorder picks the border color: danger while an error is shown, the
// theme border otherwise.
func fieldBorder(t *ui.Theme, err string) ui.Color {
	if err != "" {
		return t.Danger
	}
	return t.Border
}

// SelectFieldOptions configures a drop-down choosing one option.
type SelectFieldOptions struct {
	// Selected points to the currently chosen option.
	Selected *string
	// Options are the labels shown in the drop-down.
	Options []string
	// Label names the field for assistive technology.
	Label string
	// Error shows an error below the control and tints the border danger.
	Error string
	// Description adds a neutral hint below the control.
	Description string
	// Disabled greys the control out.
	Disabled bool
	// Width fixes the control width; zero is natural.
	Width float32
}

// SelectField builds a labeled drop-down. The returned element forwards the
// control's Changed so the caller can react to a new choice.
func SelectField(c *ui.Context, opts SelectFieldOptions) ui.Element {
	field := ui.Field(c, opts.Label, func() {
		sel := ui.Select(c, opts.Selected, opts.Options)
		if opts.Disabled {
			_ = sel.Disabled(true)
		}
		if opts.Width > 0 {
			_ = sel.Width(opts.Width)
		}
	})
	if opts.Error != "" {
		field = field.Error(opts.Error)
	} else if opts.Description != "" {
		field = field.Description(opts.Description)
	}
	return field
}

// CheckboxFieldOptions configures a labeled check box.
type CheckboxFieldOptions struct {
	// Checked points to the box's on/off state.
	Checked *bool
	// Label is the text beside the box.
	Label string
	// Description adds a neutral hint below the row.
	Description string
	// Error shows an error below the row.
	Error string
	// Disabled greys the box out.
	Disabled bool
}

// CheckboxField builds a check box wrapped in a field so the hint and error
// line up with the other form controls. The returned element forwards Changed.
func CheckboxField(c *ui.Context, opts CheckboxFieldOptions) ui.Element {
	field := ui.Field(c, "", func() {
		cb := ui.Checkbox(c, opts.Checked, opts.Label)
		if opts.Disabled {
			_ = cb.Disabled(true)
		}
	})
	if opts.Error != "" {
		field = field.Error(opts.Error)
	} else if opts.Description != "" {
		field = field.Description(opts.Description)
	}
	return field
}

// SwitchFieldOptions configures a labeled toggle switch.
type SwitchFieldOptions struct {
	// On points to the switch's state.
	On *bool
	// Label is the text beside the switch.
	Label string
	// Description adds a neutral hint below the row.
	Description string
	// Disabled greys the switch out.
	Disabled bool
}

// SwitchField builds a switch wrapped in a field so hints line up with the
// other form controls. The returned element forwards Changed.
func SwitchField(c *ui.Context, opts SwitchFieldOptions) ui.Element {
	field := ui.Field(c, "", func() {
		sw := ui.Switch(c, opts.On).Label(opts.Label)
		if opts.Disabled {
			_ = sw.Disabled(true)
		}
	})
	if opts.Description != "" {
		field = field.Description(opts.Description)
	}
	return field
}
