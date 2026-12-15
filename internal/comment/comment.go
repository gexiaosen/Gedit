// Package comment keeps the review-thread model shared by DocxXML pages
// and Markdown notes. A thread quotes a span of the document (or marks the
// whole page), carries a reply list and a solved state, and survives a
// round trip through either storage backend. The package is pure Go: it
// must not import MyGo.
package comment

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Attr is one unknown attribute kept in source order, so a round trip can
// write it back exactly as it was read.
type Attr struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// Reaction is one emoji added by one reader to a reply or thread.
type Reaction struct {
	Emoji string `json:"emoji"`
	Who   string `json:"who"`
}

// AllowedReactions is the fixed emoji picker offered in the UI.
var AllowedReactions = []string{"👍", "❤️", "🎉", "😀", "😮", "😢", "😡", "👀"}

// Anchor locates a thread's quoted span inside one document block: a richtext
// paragraph in the rendered view, or a source line in plain-text mode. Block
// index and range are block-local rune offsets; QuoteHash detects that the
// span text changed without a full document re-search.
type Anchor struct {
	BlockIndex int    `json:"blockIndex,omitempty"`
	BlockTag   string `json:"blockTag,omitempty"`
	RangeStart int    `json:"rangeStart,omitempty"`
	RangeEnd   int    `json:"rangeEnd,omitempty"`
	Quote      string `json:"quote,omitempty"`
	QuoteHash  string `json:"quoteHash,omitempty"`
	// Range comments may span several blocks. StartBlock/StartOffset and
	// EndBlock/EndOffset delimit the selection across blocks; when EndBlock
	// equals BlockIndex the anchor is single-block and the legacy RangeStart/
	// RangeEnd fields apply. The zero value keeps old single-block anchors
	// valid.
	StartBlock  int `json:"startBlock,omitempty"`
	EndBlock    int `json:"endBlock,omitempty"`
	StartOffset int `json:"startOffset,omitempty"`
	EndOffset   int `json:"endOffset,omitempty"`
}

// Block is one renderable text unit supplied by the app layer. The comment
// package stays MyGo-free and only matches plain text.
type Block struct {
	Tag  string
	Text string
}

// ResolveStatus reports how a thread's anchor fared against the current
// document.
type ResolveStatus int

const (
	// ResolveWhole marks a whole-page thread: it anchors nothing specific.
	ResolveWhole ResolveStatus = iota
	// ResolveHit means the block index and quote hash still match.
	ResolveHit
	// ResolveRelocated means the index or hash drifted, but the quote substring
	// was found again in another block or another range.
	ResolveRelocated
	// ResolveOrphan means the quote could not be found; the thread is kept as
	// a whole-page comment and flagged in the UI.
	ResolveOrphan
)

// Resolved is the outcome of matching a thread against the current blocks.
type Resolved struct {
	Status ResolveStatus
	Block  int
	Start  int
	End    int
	Quote  string
	Found  bool
	// EndBlock and EndOffset relocate the tail of a multi-block range; a
	// single-block match leaves both at zero.
	EndBlock  int
	EndOffset int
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
// document when Whole is true. Anchor is the structured block/range anchor;
// Orphaned is set when the quoted text could not be relocated.
type Thread struct {
	ID        string            `json:"id"`
	Quote     string            `json:"quote"`
	Whole     bool              `json:"whole"`
	Anchor    *Anchor           `json:"anchor,omitempty"`
	Orphaned  bool              `json:"orphaned,omitempty"`
	Solved    bool              `json:"solved"`
	SolvedBy  string            `json:"solvedBy,omitempty"`
	SolvedAt  int64             `json:"solvedAt,omitempty"`
	Replies   []Reply           `json:"replies"`
	Reactions []Reaction        `json:"reactions,omitempty"`
	Attrs     map[string]string `json:"attrs,omitempty"`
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
	"block-index": true, "block-tag": true, "range-start": true,
	"range-end": true, "quote-hash": true, "orphaned": true,
	"start-block": true, "end-block": true, "start-offset": true, "end-offset": true,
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

// EditReply rewrites one reply's text and stamps Edited with the current
// time. It is the single write path behind the CLI `comment edit` and the GUI
// inline editor, so the edited-timestamp semantics are identical on both
// surfaces. An empty replyID edits the root reply. actor is the current user;
// an owned reply whose author differs from actor is refused. A blank text is
// rejected instead of clearing the reply.
func (t *Thread) EditReply(replyID, actor, text string) (*Reply, error) {
	if t == nil {
		return nil, errors.New("评论线程不存在")
	}
	body := strings.TrimSpace(text)
	if body == "" {
		return nil, errors.New("评论新正文不能为空")
	}
	target := -1
	for i := range t.Replies {
		if replyID == "" || t.Replies[i].ID == replyID {
			target = i
			break
		}
	}
	if target < 0 {
		return nil, fmt.Errorf("回复未找到: %s", replyID)
	}
	reply := &t.Replies[target]
	if reply.Author != "" && actor != "" && reply.Author != actor {
		return nil, fmt.Errorf("只能编辑自己的回复：该回复作者为 %q", reply.Author)
	}
	reply.Text = body
	reply.Edited = time.Now().Unix()
	return reply, nil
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

// normalize collapses runs of whitespace (including line separators) to
// single spaces, matching how the editor compares quoted spans.
func normalize(s string) string {
	return strings.Join(strings.Fields(strings.ReplaceAll(s, " ", " ")), " ")
}

// HashQuote returns the short content hash used to notice that a quoted span
// drifted since the comment was written.
func HashQuote(quote string) string {
	sum := sha256.Sum256([]byte(normalize(quote)))
	return hex.EncodeToString(sum[:])[:16]
}

func runeCount(s string) int { return len([]rune(s)) }

func sliceRunes(s string, lo, hi int) string {
	r := []rune(s)
	if lo < 0 {
		lo = 0
	}
	if hi > len(r) {
		hi = len(r)
	}
	if lo >= hi {
		return ""
	}
	return string(r[lo:hi])
}

// Resolve matches the thread against the current blocks. A hit keeps the
// stored block and range; a drifted hash falls back to a quote substring
// search; a missing quote is reported orphaned so the UI can keep the thread
// as a whole-page comment instead of pointing at the wrong place.
func (t *Thread) Resolve(blocks []Block) Resolved {
	if t.Whole {
		return Resolved{Status: ResolveWhole, Found: true, Quote: t.Quote}
	}
	quote := normalize(t.Quote)
	if quote == "" {
		return Resolved{Status: ResolveOrphan, Found: false}
	}
	if t.Anchor != nil {
		sb, eb := t.Anchor.StartBlock, t.Anchor.EndBlock
		so, eo := t.Anchor.StartOffset, t.Anchor.EndOffset
		// Legacy single-block anchors only carry BlockIndex/RangeStart/
		// RangeEnd; map them onto the range fields on the fly.
		if sb == 0 && eb == 0 {
			sb, eb, so, eo = t.Anchor.BlockIndex, t.Anchor.BlockIndex, t.Anchor.RangeStart, t.Anchor.RangeEnd
		}
		if sb >= 0 && sb < len(blocks) && eb >= sb && eb < len(blocks) {
			if span, ok := rangeSpan(blocks, sb, so, eb, eo); ok {
				if HashQuote(normalize(span)) == t.Anchor.QuoteHash {
					return Resolved{Status: ResolveHit, Block: sb, Start: so, End: eo, EndBlock: eb, EndOffset: eo, Quote: quote, Found: true}
				}
			}
		}
	}
	if j, s, e, ok := findInBlocks(blocks, quote, t.Quote); ok {
		return Resolved{Status: ResolveRelocated, Block: j, Start: s, End: e, EndBlock: j, EndOffset: e, Quote: quote, Found: true}
	}
	return Resolved{Status: ResolveOrphan, Found: false}
}

// rangeSpan extracts the text from block sb offset so through block eb offset
// eo: the suffix of the first block, every middle block whole, and the
// prefix of the last. Offsets outside a block's rune count make the span
// invalid so a drifted anchor never matches against the wrong text.
func rangeSpan(blocks []Block, sb, so, eb, eo int) (string, bool) {
	if sb < 0 || eb >= len(blocks) {
		return "", false
	}
	first := []rune(blocks[sb].Text)
	last := []rune(blocks[eb].Text)
	if so < 0 || so > len(first) || eo < 0 || eo > len(last) {
		return "", false
	}
	if sb == eb && so >= eo {
		return "", false
	}
	if sb == eb {
		return string(first[so:eo]), true
	}
	var b strings.Builder
	b.WriteString(string(first[so:]))
	for i := sb + 1; i < eb; i++ {
		b.WriteString(blocks[i].Text)
	}
	b.WriteString(string(last[:eo]))
	return b.String(), true
}

// ApplyResolved writes the resolved match back onto the thread in memory: a
// hit or relocation refreshes the anchor, an orphan is flagged. Saving the
// thread afterwards persists the new structure; unknown legacy files without
// an anchor are migrated the same way.
func (t *Thread) ApplyResolved(blocks []Block, res Resolved) {
	switch res.Status {
	case ResolveHit, ResolveRelocated:
		tag := ""
		if res.Block >= 0 && res.Block < len(blocks) {
			tag = blocks[res.Block].Tag
		}
		endBlock := res.EndBlock
		if endBlock == 0 {
			endBlock = res.Block
		}
		endOffset := res.EndOffset
		if endOffset == 0 {
			endOffset = res.End
		}
		t.Anchor = &Anchor{
			BlockIndex:  res.Block,
			BlockTag:    tag,
			RangeStart:  res.Start,
			RangeEnd:    res.End,
			Quote:       t.Quote,
			QuoteHash:   HashQuote(res.Quote),
			StartBlock:  res.Block,
			EndBlock:    endBlock,
			StartOffset: res.Start,
			EndOffset:   endOffset,
		}
		t.Orphaned = false
	case ResolveOrphan:
		t.Orphaned = true
	default:
		t.Orphaned = false
	}
}

func bounds(text string, lo, hi int) (int, int, bool) {
	n := runeCount(text)
	if lo < 0 || hi > n || lo >= hi {
		return 0, 0, false
	}
	return lo, hi, true
}

func findInBlocks(blocks []Block, normalizedQuote, rawQuote string) (int, int, int, bool) {
	for j, b := range blocks {
		if i := strings.Index(b.Text, strings.TrimSpace(rawQuote)); i >= 0 {
			lo := runeCount(b.Text[:i])
			hi := lo + runeCount(strings.TrimSpace(rawQuote))
			return j, lo, hi, true
		}
	}
	for j, b := range blocks {
		if strings.Contains(normalize(b.Text), normalizedQuote) {
			return j, 0, runeCount(b.Text), true
		}
	}
	return 0, 0, 0, false
}

// ReactionCount is one aggregated emoji chip: distinct responders counted,
// and whether the current reader already reacted.
type ReactionCount struct {
	Emoji string
	Count int
	Mine  bool
}

// ToggleReaction adds or removes emoji for who: the same reader cannot react
// twice with the same emoji, and clicking again removes it.
func ToggleReaction(list []Reaction, emoji, who string) []Reaction {
	out := list[:0]
	found := false
	for _, rx := range list {
		if rx.Emoji == emoji && rx.Who == who {
			found = true
			continue
		}
		out = append(out, rx)
	}
	if !found {
		out = append(out, Reaction{Emoji: emoji, Who: who})
	}
	return out
}

// CountReactions aggregates reactions by emoji, deduping responders, in the
// fixed picker order.
func CountReactions(list []Reaction, who string) []ReactionCount {
	whoSet := map[string]map[string]bool{}
	order := map[string]int{}
	for i, emoji := range AllowedReactions {
		order[emoji] = i
	}
	for _, rx := range list {
		if whoSet[rx.Emoji] == nil {
			whoSet[rx.Emoji] = map[string]bool{}
		}
		whoSet[rx.Emoji][rx.Who] = true
		if _, ok := order[rx.Emoji]; !ok {
			order[rx.Emoji] = len(order)
		}
	}
	var counts []ReactionCount
	for emoji, set := range whoSet {
		counts = append(counts, ReactionCount{Emoji: emoji, Count: len(set), Mine: set[who]})
	}
	sortReactions(counts, order)
	return counts
}

func sortReactions(counts []ReactionCount, order map[string]int) {
	for i := 1; i < len(counts); i++ {
		for j := i; j > 0; j-- {
			if order[counts[j].Emoji] < order[counts[j-1].Emoji] {
				counts[j], counts[j-1] = counts[j-1], counts[j]
			}
		}
	}
}
