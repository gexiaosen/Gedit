package docxml

import (
	"sort"

	"github.com/egoist/mygo/ui"
)

// namedColors maps Quiet's DocxXML color names to the hex values Gedit
// renders. The names are what survives a round trip: the editor stores the
// name on the run (see the color tag below), not the resolved color, so an
// unedited span writes back with its original name.
var namedColors = map[string]string{
	"red":          "#dc2626",
	"orange":       "#ea580c",
	"yellow":       "#ca8a04",
	"green":        "#16a34a",
	"blue":         "#2563eb",
	"purple":       "#7c3aed",
	"gray":         "#6b7280",
	"light-red":    "#fecaca",
	"light-orange": "#fed7aa",
	"light-yellow": "#fef08a",
	"light-green":  "#bbf7d0",
	"light-blue":   "#bfdbfe",
	"light-purple": "#ddd6fe",
	"light-gray":   "#e5e7eb",
	"light-pink":   "#fbcfe8",
}

// ColorName reports whether name is a supported Quiet color name.
func ColorNameValid(name string) bool {
	_, ok := namedColors[name]
	return ok
}

// ColorHex returns the hex value of a supported color name.
func ColorHex(name string) (string, bool) {
	h, ok := namedColors[name]
	return h, ok
}

// ColorOf resolves a supported color name to a ui.Color for rendering. An
// unknown name takes a zero color, which leaves the editor's theme color.
func ColorOf(name string) ui.Color {
	if h, ok := namedColors[name]; ok {
		return ui.Hex(h)
	}
	if h, ok := ColorHexValue(name); ok {
		return ui.Hex(h)
	}
	return ui.Color{}
}

// ColorNames lists the supported color names, sorted for a menu.
func ColorNames() []string {
	names := make([]string, 0, len(namedColors))
	for n := range namedColors {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}
