// Package appurl parses Gedit's external URL scheme and renders the platform
// file-type / URL-scheme association declarations. The scheme lets another
// app or the OS open a library document directly:
//
//	gedit://doc/<library-relative-path>?library=<library-id-or-path>
//
// Parsing fails with an explicit error instead of opening an empty window, so
// a malformed link never looks like an empty library.
package appurl

import (
	"errors"
	"fmt"
	"net/url"
	"path/filepath"
	"strings"
)

// Scheme is the URL scheme Gedit registers on every platform.
const Scheme = "gedit"

// Action is one parsed "open document" request. Rel is the library-relative
// document path; Library selects the library and may be empty when the caller
// already resolved it through --library or the default root.
type Action struct {
	Rel     string
	Library string
	Raw     string
}

// Sentinel parse errors. Callers match them with errors.Is to distinguish a
// bad link from an I/O failure after the link resolved.
var (
	ErrBadScheme  = errors.New("gedit: URL scheme must be gedit://")
	ErrBadHost    = errors.New("gedit: URL host must be doc")
	ErrBadFormat  = errors.New("gedit: expected gedit://doc/<relative-path>")
	ErrMissingDoc = errors.New("gedit: URL does not name a document")
	ErrTraversal  = errors.New("gedit: document path escapes the library root")
)

// IsAppURL reports whether raw looks like a Gedit URL, without validating it
// further; the CLI and GUI use it to route a command-line argument.
func IsAppURL(raw string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	return err == nil && strings.EqualFold(u.Scheme, Scheme)
}

// Parse resolves a gedit:// URL into an Action. The document path is cleaned
// and checked against traversal; the library query parameter is kept as-is
// (it is resolved by the library selector, which owns id-vs-path rules).
func Parse(raw string) (*Action, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, ErrBadFormat
	}
	u, err := url.Parse(raw)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrBadFormat, err)
	}
	if !strings.EqualFold(u.Scheme, Scheme) {
		return nil, ErrBadScheme
	}

	rel := strings.TrimPrefix(filepath.ToSlash(u.Path), "/")
	// Accept gedit://doc/<rel> (host carries the segment) and
	// gedit:///doc/<rel> (path carries it) for weak shells that drop hosts.
	host := strings.ToLower(u.Hostname())
	segments := strings.Split(strings.TrimPrefix(rel, "doc/"), "/")
	if host == "" {
		// gedit:///doc/<rel>: the first path segment names the panel.
		if len(segments) > 0 && segments[0] == "doc" {
			segments = segments[1:]
		}
	} else if host != "doc" {
		return nil, ErrBadHost
	}
	rel = strings.Join(segments, "/")
	if host == "doc" {
		// host already named the panel; the path may still repeat it.
		rel = strings.TrimPrefix(rel, "doc/")
	}

	rel = filepath.ToSlash(filepath.Clean(strings.TrimPrefix(rel, "/")))
	if rel == "." || rel == "" {
		return nil, ErrMissingDoc
	}
	if filepath.IsAbs(rel) || rel == ".." || strings.HasPrefix(rel, "../") {
		return nil, ErrTraversal
	}
	decoded, err := url.QueryUnescape(rel)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrBadFormat, err)
	}
	decoded = filepath.ToSlash(filepath.Clean(decoded))
	if decoded == "." || decoded == ".." || strings.HasPrefix(decoded, "../") {
		return nil, ErrTraversal
	}

	action := &Action{Rel: decoded, Raw: raw}
	if v := u.Query().Get("library"); v != "" {
		action.Library = v
	}
	return action, nil
}
