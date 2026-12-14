package main

import "github.com/egoist/mygo/ui"

// The three glyphs the sidebar needs, drawn in the same outline style as
// Quiet's own icons: a folder, a page, and a chevron that turns down when
// a folder opens.
var (
	iconFolder  = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 18 18"><path d="M2.2 5.1c0-.5.4-.9.9-.9h3.2l1.5 1.7h7.1c.5 0 .9.4.9.9v7.1c0 .5-.4.9-.9.9H3.1c-.5 0-.9-.4-.9-.9z" fill="none" stroke="currentColor" stroke-width="1.35" stroke-linejoin="round"/></svg>`))
	iconDoc     = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 18 18"><path d="M4.1 2.4h5.9l4 4v9.2H4.1z" fill="none" stroke="currentColor" stroke-width="1.35" stroke-linejoin="round"/><path d="M10 2.5v4h4" fill="none" stroke="currentColor" stroke-width="1.35" stroke-linejoin="round"/></svg>`))
	iconChevron = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 18 18"><path d="M6.8 4.7l4.4 4.3-4.4 4.3" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"/></svg>`))
	iconTrash   = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 18 18"><path d="M3.5 5.3h11M7 5.3V3.8h4v1.5M5 5.3l.7 9.2h6.6l.7-9.2M7.6 8v4M10.4 8v4" fill="none" stroke="currentColor" stroke-width="1.35" stroke-linecap="round" stroke-linejoin="round"/></svg>`))
	iconTable   = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 18 18"><rect x="2.6" y="3" width="12.8" height="12" rx="1.2" fill="none" stroke="currentColor" stroke-width="1.35"/><path d="M2.6 7.5h12.8M2.6 12h12.8M7.5 7.5V15" fill="none" stroke="currentColor" stroke-width="1.35"/></svg>`))
	iconPin     = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 18 18"><path d="M10.8 2.2l5 5-2.2 2.2-1.9-.6-2.6 2.6.6 1.9-2.5 2.5-2.8-2.8 2.5-2.5 1.9.6 2.6-2.6-.6-1.9z" fill="none" stroke="currentColor" stroke-width="1.35" stroke-linejoin="round"/></svg>`))
)
