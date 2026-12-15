package main

// Z08: the shortcut registry shared by the command palette and the shortcut
// sheet. Bindings persist to <library>/.gedit/keymap.json; the registry in
// internal/keymap is the single source, this file only adapts it to MyGo
// modifiers/keys and the i18n titles.

import (
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/gexiaosen/gedit/internal/i18n"
	"github.com/gexiaosen/gedit/internal/keymap"
)

// shortcutTitle resolves a registry command ID to its localized palette /
// sheet label.
func shortcutTitle(id string) string {
	switch id {
	case "quick":
		return i18n.T("palette.cmd.quick")
	case "commands":
		return i18n.T("ap.addCommandLabel")
	case "shortcuts":
		return i18n.T("palette.cmd.shortcuts")
	case "find":
		return i18n.T("palette.cmd.find")
	case "save":
		return i18n.T("app.btnSave")
	case "newwindow":
		return i18n.T("palette.cmd.newwindow")
	case "quicknote":
		return i18n.T("palette.cmd.quicknote")
	case "split":
		return i18n.T("palette.cmd.split")
	case "gallery":
		return i18n.T("gal.title")
	}
	return id
}

// shortcutCategoryLabel localizes the registry category group.
func shortcutCategoryLabel(category string) string {
	switch category {
	case "general":
		return i18n.T("sc.general")
	case "editing":
		return i18n.T("sc.editing")
	case "window":
		return i18n.T("sc.window")
	case "view":
		return i18n.T("sc.view")
	}
	return category
}

// cmdBinding returns the registry command's current binding for the palette,
// or the zero binding when the command has no persisted shortcut.
func (a *app) cmdBinding(id string) (keymap.Binding, bool) {
	if a.keymapStore == nil || !a.keymapStore.Known(id) {
		return keymap.Binding{}, false
	}
	return a.keymapStore.Binding(id), true
}

// --- binding ↔ MyGo conversion --------------------------------------------

func modsToUI(mods []string) ui.Modifiers {
	var m ui.Modifiers
	for _, token := range mods {
		switch token {
		case "Cmd":
			m |= ui.Cmd
		case "Shift":
			m |= ui.Shift
		case "Ctrl":
			m |= ui.Ctrl
		case "Alt":
			m |= ui.Alt
		}
	}
	return m
}

func modsFromUI(m ui.Modifiers) []string {
	var out []string
	if m&ui.Cmd != 0 {
		out = append(out, "Cmd")
	}
	if m&ui.Shift != 0 {
		out = append(out, "Shift")
	}
	if m&ui.Ctrl != 0 {
		out = append(out, "Ctrl")
	}
	if m&ui.Alt != 0 {
		out = append(out, "Alt")
	}
	return out
}

var keyNames = map[string]ui.Key{
	"Slash": ui.KeySlash, "Backslash": ui.KeyBackslash, "Space": ui.KeySpace,
	"Enter": ui.KeyEnter, "Escape": ui.KeyEscape, "Tab": ui.KeyTab,
	"Backspace": ui.KeyBackspace, "Delete": ui.KeyDelete, "F2": ui.KeyF2,
	"Minus": ui.KeyMinus, "Equal": ui.KeyEqual, "Comma": ui.KeyComma,
	"Period": ui.KeyPeriod, "Semicolon": ui.KeySemicolon, "Quote": ui.KeyQuote,
	"BracketLeft": ui.KeyBracketLeft, "BracketRight": ui.KeyBracketRight,
	"Backquote": ui.KeyBackquote,
}

func keyToUI(key string) (ui.Key, bool) {
	if k, ok := keyNames[key]; ok {
		return k, true
	}
	if len(key) == 1 && key >= "A" && key <= "Z" {
		return ui.Key(ui.KeyA + ui.Key(key[0]-'A')), true
	}
	if len(key) == 1 && key >= "0" && key <= "9" {
		return ui.Key(ui.Key0 + ui.Key(key[0]-'0')), true
	}
	return ui.KeyUnknown, false
}

func keyFromUI(key ui.Key) string {
	for name, k := range keyNames {
		if k == key {
			return name
		}
	}
	if key >= ui.KeyA && key <= ui.KeyZ {
		return string(rune('A' + int(key-ui.KeyA)))
	}
	if key >= ui.Key0 && key <= ui.Key9 {
		return string(rune('0' + int(key-ui.Key0)))
	}
	return ""
}

func bindingFromUI(key ui.Key, mods ui.Modifiers) keymap.Binding {
	return keymap.Binding{Mods: modsFromUI(mods), Key: keyFromUI(key)}
}

// bindingDisplay renders a portable binding as the sheet's shortcut string.
// The platform symbol prefixes follow the existing shortcut sheet style.
func bindingDisplay(b keymap.Binding) string {
	if b.Empty() {
		return i18n.T("sc.unbound")
	}
	var parts []string
	for _, m := range b.Canonical().Mods {
		switch m {
		case "Cmd":
			parts = append(parts, "⌘")
		case "Shift":
			parts = append(parts, "⇧")
		case "Ctrl":
			parts = append(parts, "⌃")
		case "Alt":
			parts = append(parts, "⌥")
		}
	}
	key := b.Key
	if len(key) == 1 {
		key = strings.ToUpper(key)
	}
	parts = append(parts, key)
	return strings.Join(parts, "")
}

// parseBindingInput parses a user-entered shortcut such as "Cmd+Shift+P" or
// "Ctrl+K" into a canonical binding.
func parseBindingInput(input string) (keymap.Binding, error) {
	tokens := strings.Split(strings.ReplaceAll(strings.TrimSpace(input), " ", ""), "+")
	if len(tokens) == 0 {
		return keymap.Binding{}, errShortcut("sc.emptyKey")
	}
	var b keymap.Binding
	for _, t := range tokens[:len(tokens)-1] {
		switch strings.Title(strings.ToLower(t)) {
		case "Cmd", "Command", "Shift", "Ctrl", "Alt":
			b.Mods = append(b.Mods, strings.Title(strings.ToLower(t)))
		default:
			return keymap.Binding{}, errShortcut("sc.unknownModifier")
		}
	}
	key := strings.TrimSpace(tokens[len(tokens)-1])
	if _, ok := keyToUI(key); !ok {
		return keymap.Binding{}, errShortcut("sc.unknownKey")
	}
	b.Key = strings.Title(strings.ToLower(key))
	return b.Canonical(), nil
}

type shortcutError struct{ key string }

func (e shortcutError) Error() string { return i18n.T(e.key) }
func errShortcut(key string) error    { return shortcutError{key: key} }

// matchRegistry dispatches a pressed shortcut through the persisted registry
// and reports whether a command consumed it.
func (a *app) matchRegistry(c *ui.Context) bool {
	if a.keymapStore == nil {
		return false
	}
	for _, cmd := range a.keymapStore.Commands() {
		b := a.keymapStore.Binding(cmd.ID)
		if b.Empty() {
			continue
		}
		mods, key, ok := uiBinding(b)
		if !ok {
			continue
		}
		if c.Shortcut(mods, key) {
			a.runRegistryCommand(cmd.ID)
			return true
		}
	}
	return false
}

func uiBinding(b keymap.Binding) (ui.Modifiers, ui.Key, bool) {
	key, ok := keyToUI(b.Canonical().Key)
	return modsToUI(b.Mods), key, ok
}

// shortcutRaw renders the binding in the text-entry form the edit field uses.
func shortcutRaw(b keymap.Binding) string {
	if b.Empty() {
		return ""
	}
	return strings.Join(b.Canonical().Mods, "+") + "+" + b.Key
}

// shortcutSheet lists every registry command grouped by category, with a
// search filter, per-command edit / clear / reset, a conflict warning and a
// reset-all action. Bindings persist through the shared keymap store.
func (a *app) shortcutSheet(c *ui.Context) {
	t := c.Theme()
	ui.Modal(c, &a.shortcutsOpen, func() {
		ui.Column(c).Width(540).Gap(10).Children(func() {
			ui.Text(c, i18n.T("shortcuts.title")).FontSize(15).Bold()
			ui.SearchField(c, &a.shortcutsQuery).Placeholder(i18n.T("sc.searchPlaceholder"))
			ui.Scroll(c).Grow(1).Children(func() {
				ui.Column(c).Gap(6).Children(func() {
					lastCategory := ""
					for _, cmd := range a.keymapStore.Commands() {
						title := shortcutTitle(cmd.ID)
						q := strings.ToLower(strings.TrimSpace(a.shortcutsQuery))
						if q != "" && !strings.Contains(strings.ToLower(title), q) &&
							!strings.Contains(strings.ToLower(cmd.ID), q) {
							continue
						}
						if cmd.Category != lastCategory {
							lastCategory = cmd.Category
							ui.Text(c, shortcutCategoryLabel(cmd.Category)).
								FontSize(11).Bold().TextColor(t.TextMuted)
						}
						b := a.keymapStore.Binding(cmd.ID)
						ui.Row(c).WidthPercent(100).Gap(8).Children(func() {
							ui.Text(c, title).FontSize(12.5).Grow(1).TextColor(t.Text)
							if a.shortcutEditID == cmd.ID {
								ui.TextInput(c, &a.shortcutInput).
									Placeholder(i18n.T("sc.inputPlaceholder"))
								if ui.Button(c, i18n.T("sc.apply")).Clicked() {
									a.applyShortcut(cmd.ID)
								}
								if ui.Button(c, i18n.T("ac.close")).Clicked() {
									a.shortcutEditID = ""
									a.shortcutInput = ""
									a.shortcutMsg = ""
								}
							} else {
								ui.Text(c, bindingDisplay(b)).Font("monospace").FontSize(12).Width(96)
								if ui.Button(c, i18n.T("sc.change")).Clicked() {
									a.shortcutEditID = cmd.ID
									a.shortcutInput = shortcutRaw(b)
									a.shortcutMsg = ""
								}
								if ui.Button(c, i18n.T("sc.clear")).Clicked() {
									a.clearShortcut(cmd.ID)
								}
								if !a.keymapStore.IsDefault(cmd.ID) {
									if ui.Button(c, i18n.T("sc.reset")).Clicked() {
										a.resetShortcut(cmd.ID)
									}
								}
							}
						})
					}
				})
			})
			if a.shortcutMsg != "" {
				ui.Text(c, a.shortcutMsg).FontSize(11).TextColor(t.Danger).MaxLines(2)
			}
			ui.Row(c).WidthPercent(100).Justify(ui.End).Gap(8).Children(func() {
				if ui.Button(c, i18n.T("sc.resetAll")).Clicked() {
					a.keymapStore.ResetAll()
					_ = a.keymapStore.Save()
					a.shortcutEditID = ""
					a.shortcutMsg = ""
				}
				if ui.Button(c, i18n.T("ac.close")).Clicked() {
					a.shortcutsOpen = false
				}
			})
		})
	})
}

func (a *app) applyShortcut(id string) {
	b, err := parseBindingInput(a.shortcutInput)
	if err != nil {
		a.shortcutMsg = err.Error()
		return
	}
	if other, ok := a.keymapStore.Conflict(id, b); ok {
		a.shortcutMsg = i18n.T("sc.conflict", map[string]any{"Other": shortcutTitle(other)})
		return
	}
	if err := a.keymapStore.SetBinding(id, b); err != nil {
		a.shortcutMsg = err.Error()
		return
	}
	if err := a.keymapStore.Save(); err != nil {
		a.shortcutMsg = err.Error()
		return
	}
	a.shortcutEditID = ""
	a.shortcutInput = ""
	a.shortcutMsg = ""
}

func (a *app) clearShortcut(id string) {
	_ = a.keymapStore.Clear(id)
	_ = a.keymapStore.Save()
	a.shortcutMsg = ""
}

func (a *app) resetShortcut(id string) {
	_ = a.keymapStore.Reset(id)
	_ = a.keymapStore.Save()
	a.shortcutMsg = ""
}

// runRegistryCommand maps a registry ID to the existing palette action, so the
// registry and the command panel share the same handlers.
func (a *app) runRegistryCommand(id string) {
	switch id {
	case "quick":
		a.openPalette(paletteQuick)
	case "commands":
		a.openPalette(paletteCommands)
	case "shortcuts":
		a.shortcutsOpen = true
	case "find":
		a.toggleFind()
	case "save":
		a.saveNow()
	case "newwindow":
		a.openNewWindow("")
	case "quicknote":
		a.openQuickNote()
	case "split":
		a.toggleSplit()
	case "gallery":
		a.galleryOpen = true
	}
}
