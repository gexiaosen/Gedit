// Package comment keeps the review-thread model shared by DocxXML pages
// and Markdown notes. A thread quotes a span of the document (or marks the
// whole page), carries a reply list and a solved state, and survives a
// round trip through either storage backend. The package is pure Go: it
// must not import MyGo.
package comment

import (
	"crypto/rand"
	"encoding/binary"
	"strconv"
	"strings"
)

// Attr is one unknown attribute kept in source order, so a round trip can
// write it back exactly as it was read.
type Attr struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// Reaction is one emoji added by one reader to a reply.
type Reaction struct {
	Emoji string `json:"emoji"`
	Who   string `json:"who"`
}

// Reply is one message in a thread. The first reply is the comment itself;
// later replies are the discussion.
type Reply struct {
	ID        string     `json:"id"`
	Author    string     `json:"author"`
	At        int64      `json:"at"`
	Edited    int64      `json:"edited,omitempty"`
	Text      string     `json:"text"`
	Reactions []Reaction `json:"reactions,omitempty"`
	// Extra keeps reply-level attributes the model does not name, in source
	// order, so unknown DocxXML attributes survive a round trip.
	Extra []Attr `json:"extra,omitempty"`
}

// Thread is one review discussion anchored to a quoted span, or to the whole
// document when Whole is true.
type Thread struct {
	ID       string            `json:"id"`
	Quote    string            `json:"quote"`
	Whole    bool              `json:"whole"`
	Solved   bool              `json:"solved"`
	SolvedBy string            `json:"solvedBy,omitempty"`
	SolvedAt int64             `json:"solvedAt,omitempty"`
	Replies  []Reply           `json:"replies"`
	Attrs    map[string]string `json:"attrs,omitempty"`
	// Extra keeps comment-level attributes the model does not name, in source
	// order. Attrs mirrors Extra as a lookup map.
	Extra []Attr `json:"extra,omitempty"`
}

// SetAttr records an unknown attribute, preserving its position. A value
// of "" deletes the attribute.
func (t *Thread) SetAttr(name, value string) {
	if t.Attrs == nil {
		t.Attrs = map[string]string{}
	}
	if value == "" {
		delete(t.Attrs, name)
		out := t.Extra[:0]
		for _, a := range t.Extra {
			if a.Name != name {
				out = append(out, a)
			}
		}
		t.Extra = out
		return
	}
	if _, ok := t.Attrs[name]; !ok {
		t.Extra = append(t.Extra, Attr{Name: name, Value: value})
	} else {
		for i := range t.Extra {
			if t.Extra[i].Name == name {
				t.Extra[i].Value = value
				break
			}
		}
	}
	t.Attrs[name] = value
}

// UnknownAttrs splits named known attributes from the extras, keeping the
// extras in the order they appeared.
func splitAttrs(atrs []Attr, known map[string]bool) (map[string]string, []Attr) {
	knownOut := map[string]string{}
	var extra []Attr
	for _, a := range atrs {
		if known[a.Name] {
			knownOut[a.Name] = a.Value
		} else {
			extra = append(extra, a)
		}
	}
	return knownOut, extra
}

// knownThreadAttrs names the <comment> attributes the model stores.
var knownThreadAttrs = map[string]bool{
	"id": true, "quote": true, "whole": true, "solved": true,
	"solved-by": true, "solved-at": true,
}

// knownReplyAttrs names the <reply> attributes the model stores.
var knownReplyAttrs = map[string]bool{
	"id": true, "by": true, "at": true, "edited": true,
}

// NewID returns a document-unique comment or reply identifier: prefix c or
// r, followed by 12 base36 characters. existing is the set of IDs already
// in the document, so a collision re-rolls.
func NewID(prefix string, existing map[string]bool) string {
	for {
		var b [8]byte
		_, _ = rand.Read(b[:])
		n := binary.BigEndian.Uint64(b[:])
		base := strings.ToUpper(strconv.FormatUint(n, 36))
		if len(base) > 12 {
			base = base[len(base)-12:]
		}
		for len(base) < 12 {
			base = "0" + base
		}
		id := prefix + base
		if existing == nil || !existing[id] {
			return id
		}
	}
}

// ReplyIDs returns the set of IDs used by replies in these threads, so new
// identifiers can avoid a collision inside the same document.
func ReplyIDs(threads []*Thread) map[string]bool {
	out := map[string]bool{}
	for _, t := range threads {
		if t == nil {
			continue
		}
		out[t.ID] = true
		for _, r := range t.Replies {
			out[r.ID] = true
		}
	}
	return out
}

// FirstReply returns the root message of the thread, if any.
func (t *Thread) FirstReply() *Reply {
	if t == nil || len(t.Replies) == 0 {
		return nil
	}
	return &t.Replies[0]
}

// LastReplyTime returns the newest reply timestamp, or 0 when the thread is
// empty. Threads are ordered by this when the UI sorts by creation time.
func (t *Thread) LastReplyTime() int64 {
	var max int64
	for _, r := range t.Replies {
		if r.At > max {
			max = r.At
		}
	}
	return max
}
