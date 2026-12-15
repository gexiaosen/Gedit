// Package components is the reusable, thin layer over the MyGo native UI
// toolkit used by Gedit. It gathers the controls the app keeps drawing by
// hand into constructors with an options struct, so buttons, inputs, lists
// and overlays share one set of colors, spacing and radius.
//
// The layer deliberately stays thin: every constructor composes MyGo widgets
// (or MyGo element nodes) instead of owning a rendering model. A component
// returns a ui.Element, so callers keep the framework's fluent modifiers and
// the Clicked / Changed /Submitted poll methods.
//
// Design rules captured here match the app's "de facto" style, read back from
// theme_semantic.go, quietTheme / darkTheme and the existing screens:
//
//   - Semantic colors only: code asks for a role (surface, border, muted
//     text, accent, danger), never a literal hex.
//   - Spacing follows the theme 4 DIP grid; radius is the theme Radius (8).
//   - One primary action per surface; secondary and ghost controls carry
//     less weight.
//   - Chinese is the UI language; comments and API names stay English.
//
// Why a package instead of a single components.go file: the scope covers
// roughly twenty controls, each with its own options struct and doc comment,
// plus a smoke test. Splitting them into grouped files keeps constructors
// discoverable and lets other internal packages reuse the controls without
// pulling package main.
package components
