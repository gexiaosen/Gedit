// Package emoji backs the A05 picker: a small built-in set grouped by
// category, keyword search, a capped recently-used list persisted beside the
// preferences, and the two insertion styles the editor can offer. The
// package is pure Go and deterministic; no randomness or wall clock is used.
package emoji

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode/utf8"
)

// RecentCap bounds the recently used list, matching the font recent list.
const RecentCap = 8

// Entry is one pickable emoji. Name is the shortcode without colons;
// Keywords supplement the name for search.
type Entry struct {
	Char     string
	Name     string
	Category string
	Keywords []string
}

// Categories lists the built-in groups in picker order.
var Categories = []string{
	"recent", "smileys", "people", "animals", "food",
	"activities", "travel", "objects", "symbols", "hearts",
}

// Entries is the built-in set. It deliberately covers the everyday cases
// the picker shows first; platform emoji fonts render the glyph, and the
// text style inserts the shortcode instead.
var Entries = []Entry{
	// Smileys
	{"😀", "grinning", "smileys", []string{"face", "happy", "smile"}},
	{"😃", "smiley", "smileys", []string{"face", "happy", "grin"}},
	{"😄", "smile", "smileys", []string{"face", "happy", "joy"}},
	{"😁", "beaming", "smileys", []string{"face", "happy", "grin"}},
	{"😆", "laughing", "smileys", []string{"face", "happy", "lol"}},
	{"😅", "sweat_smile", "smileys", []string{"face", "happy", "nervous"}},
	{"🤣", "rofl", "smileys", []string{"face", "laugh", "lol"}},
	{"😂", "joy", "smileys", []string{"face", "laugh", "tears"}},
	{"🙂", "slight_smile", "smileys", []string{"face", "mild", "okay"}},
	{"😉", "wink", "smileys", []string{"face", "playful", "eye"}},
	{"😊", "blush", "smileys", []string{"face", "shy", "happy"}},
	{"😍", "heart_eyes", "smileys", []string{"face", "love", "crush"}},
	{"😘", "kiss", "smileys", []string{"face", "love", "blow"}},
	{"😜", "wink_face", "smileys", []string{"face", "playful", "tongue"}},
	{"🤔", "thinking", "smileys", []string{"face", "doubt", "question"}},
	{"😐", "neutral", "smileys", []string{"face", "blank", "meh"}},
	{"😴", "sleeping", "smileys", []string{"face", "tired", "sleep"}},
	{"😷", "mask", "smileys", []string{"face", "ill", "doctor"}},
	{"😎", "cool", "smileys", []string{"face", "sunglasses", "confident"}},
	{"🥳", "party", "smileys", []string{"face", "celebration", "birthday"}},
	{"😭", "cry", "smileys", []string{"face", "sad", "tears"}},
	{"😤", "triumph", "smileys", []string{"face", "angry", "rage"}},
	{"😡", "rage", "smileys", []string{"face", "angry", "mad"}},
	{"🙏", "pray", "people", []string{"hands", "please", "thanks"}},
	{"👍", "thumbs_up", "people", []string{"hand", "yes", "approve"}},
	{"👎", "thumbs_down", "people", []string{"hand", "no", "disapprove"}},
	{"👏", "clap", "people", []string{"hands", "applause", "bravo"}},
	{"🙌", "raising_hands", "people", []string{"hands", "celebrate", "hooray"}},
	{"🤝", "handshake", "people", []string{"hands", "deal", "agree"}},
	{"✌️", "victory", "people", []string{"hand", "peace", "two"}},
	{"🖐", "hand", "people", []string{"stop", "high", "five"}},
	{"👋", "wave", "people", []string{"hand", "hello", "goodbye"}},
	{"💪", "muscle", "people", []string{"arm", "strong", "workout"}},
	{"🐱", "cat", "animals", []string{"pet", "kitten", "meow"}},
	{"🐶", "dog", "animals", []string{"pet", "puppy", "woof"}},
	{"🐰", "rabbit", "animals", []string{"bunny", "pet", "ears"}},
	{"🦊", "fox", "animals", []string{"animal", "wild", "cute"}},
	{"🐻", "bear", "animals", []string{"animal", "wild", "teddy"}},
	{"🐼", "panda", "animals", []string{"animal", "bamboo", "china"}},
	{"🐨", "koala", "animals", []string{"animal", "bears", "australia"}},
	{"🦁", "lion", "animals", []string{"animal", "wild", "king"}},
	{"🐯", "tiger", "animals", []string{"animal", "wild", "stripe"}},
	{"🐸", "frog", "animals", []string{"animal", "green", "toad"}},
	{"🐵", "monkey", "animals", []string{"animal", "ape", "primate"}},
	{"🐔", "chicken", "animals", []string{"bird", "hen", "poultry"}},
	{"🐧", "penguin", "animals", []string{"bird", "cold", "ice"}},
	{"🦉", "owl", "animals", []string{"bird", "night", "wise"}},
	{"🍎", "apple", "food", []string{"fruit", "red", "snack"}},
	{"🍌", "banana", "food", []string{"fruit", "yellow", "fruit"}},
	{"🍇", "grapes", "food", []string{"fruit", "purple", "vine"}},
	{"🍓", "strawberry", "food", []string{"fruit", "red", "berry"}},
	{"🍉", "watermelon", "food", []string{"fruit", "summer", "green"}},
	{"🍒", "cherries", "food", []string{"fruit", "red", "pair"}},
	{"🍞", "bread", "food", []string{"bakery", "loaf", "toast"}},
	{"🥖", "baguette", "food", []string{"bread", "french", "bakery"}},
	{"🧀", "cheese", "food", []string{"dairy", "yellow", "dairy"}},
	{"🍔", "burger", "food", []string{"fast", "food", "hamburger"}},
	{"🍟", "fries", "food", []string{"fast", "food", "potato"}},
	{"🍕", "pizza", "food", []string{"fast", "food", "cheese"}},
	{"🍜", "noodles", "food", []string{"soup", "asian", "ramen"}},
	{"🍣", "sushi", "food", []string{"japanese", "fish", "rice"}},
	{"🍰", "cake", "food", []string{"dessert", "sweet", "birthday"}},
	{"🍩", "donut", "food", []string{"dessert", "sweet", "ring"}},
	{"🍫", "chocolate", "food", []string{"candy", "sweet", "brown"}},
	{"☕", "coffee", "food", []string{"drink", "caffeine", "morning"}},
	{"🍵", "tea", "food", []string{"drink", "green", "warm"}},
	{"🧋", "boba", "food", []string{"drink", "pearl", "milk"}},
	{"⚽", "soccer", "activities", []string{"sport", "ball", "football"}},
	{"🏀", "basketball", "activities", []string{"sport", "ball", "hoop"}},
	{"🏈", "football", "activities", []string{"sport", "ball", "american"}},
	{"🎾", "tennis", "activities", []string{"sport", "ball", "green"}},
	{"🎮", "game", "activities", []string{"play", "console", "video"}},
	{"🎲", "dice", "activities", []string{"random", "board", "chance"}},
	{"🎯", "target", "activities", []string{"aim", "goal", "bullseye"}},
	{"🎨", "art", "activities", []string{"paint", "design", "draw"}},
	{"🎵", "music", "activities", []string{"note", "song", "sound"}},
	{"🎤", "mic", "activities", []string{"sing", "voice", "karaoke"}},
	{"🎬", "movie", "activities", []string{"film", "cinema", "clapper"}},
	{"✈️", "airplane", "travel", []string{"flight", "trip", "fly"}},
	{"🚗", "car", "travel", []string{"drive", "vehicle", "road"}},
	{"🚕", "taxi", "travel", []string{"cab", "vehicle", "city"}},
	{"🚆", "train", "travel", []string{"rail", "vehicle", "metro"}},
	{"🚲", "bike", "travel", []string{"cycle", "vehicle", "ride"}},
	{"⛵", "boat", "travel", []string{"ship", "sail", "water"}},
	{"🏔", "mountain", "travel", []string{"peak", "nature", "hike"}},
	{"🌋", "volcano", "travel", []string{"mountain", "fire", "lava"}},
	{"🏖", "beach", "travel", []string{"sea", "sand", "summer"}},
	{"🌍", "earth", "travel", []string{"world", "globe", "planet"}},
	{"📚", "books", "objects", []string{"read", "study", "library"}},
	{"✏️", "pencil", "objects", []string{"write", "edit", "note"}},
	{"📝", "memo", "objects", []string{"write", "note", "edit"}},
	{"📌", "pin", "objects", []string{"mark", "save", "important"}},
	{"🔖", "bookmark", "objects", []string{"save", "read", "tag"}},
	{"📎", "paperclip", "objects", []string{"attach", "file", "clip"}},
	{"📎", "attachment", "objects", []string{"file", "attach", "clip"}},
	{"🔗", "link", "objects", []string{"url", "chain", "reference"}},
	{"🔒", "lock", "objects", []string{"secure", "private", "password"}},
	{"🔔", "bell", "objects", []string{"notify", "alert", "sound"}},
	{"💡", "bulb", "objects", []string{"idea", "light", "tip"}},
	{"🔥", "fire", "objects", []string{"hot", "trending", "burn"}},
	{"⭐", "star", "objects", []string{"favorite", "rating", "shine"}},
	{"✨", "sparkles", "objects", []string{"shine", "magic", "new"}},
	{"🎉", "tada", "objects", []string{"party", "celebrate", "hooray"}},
	{"🎁", "gift", "objects", []string{"present", "box", "surprise"}},
	{"📦", "package", "objects", []string{"box", "ship", "deliver"}},
	{"✅", "check", "symbols", []string{"done", "yes", "correct"}},
	{"❌", "cross", "symbols", []string{"no", "wrong", "close"}},
	{"❓", "question", "symbols", []string{"help", "unknown", "ask"}},
	{"❗", "exclamation", "symbols", []string{"alert", "important", "warning"}},
	{"⚡", "zap", "symbols", []string{"fast", "energy", "power"}},
	{"💯", "hundred", "symbols", []string{"perfect", "score", "pass"}},
	{"🔢", "numbers", "symbols", []string{"digits", "count", "math"}},
	{"🔤", "letters", "symbols", []string{"abc", "text", "font"}},
	{"❤️", "heart", "hearts", []string{"love", "red", "like"}},
	{"🧡", "orange_heart", "hearts", []string{"love", "warm", "orange"}},
	{"💛", "yellow_heart", "hearts", []string{"love", "joy", "yellow"}},
	{"💚", "green_heart", "hearts", []string{"love", "nature", "green"}},
	{"💙", "blue_heart", "hearts", []string{"love", "calm", "blue"}},
	{"💜", "purple_heart", "hearts", []string{"love", "royal", "purple"}},
	{"🖤", "black_heart", "hearts", []string{"love", "dark", "black"}},
	{"💔", "broken_heart", "hearts", []string{"sad", "split", "heartbreak"}},
	{"💖", "sparkling_heart", "hearts", []string{"love", "shine", "pink"}},
	{"💗", "pink_heart", "hearts", []string{"love", "pink", "soft"}},
}

// ByName returns the entry whose shortcode or char matches, if any.
func ByName(name string) (Entry, bool) {
	name = strings.TrimSpace(strings.Trim(name, ":"))
	for _, e := range Entries {
		if e.Name == name || e.Char == name {
			return e, true
		}
	}
	return Entry{}, false
}

// Search filters the built-in set by a query: a match in the name, keywords
// or category ranks the entry; an empty query returns the category order.
// Recent entries move ahead of the built-in order when the query is empty.
func Search(query string, recent []string, limit int) []Entry {
	q := strings.ToLower(strings.TrimSpace(query))
	seen := map[string]bool{}
	var out []Entry
	add := func(e Entry) {
		if len(out) >= limit || seen[e.Char] {
			return
		}
		seen[e.Char] = true
		out = append(out, e)
	}
	if q == "" {
		for _, ch := range recent {
			if e, ok := ByName(ch); ok {
				add(e)
			}
		}
		for _, e := range Entries {
			add(e)
		}
		return out
	}
	type scored struct {
		e      Entry
		prefix bool
	}
	var hits []scored
	for _, e := range Entries {
		hay := strings.ToLower(e.Name + " " + strings.Join(e.Keywords, " ") + " " + e.Category)
		if !strings.Contains(hay, q) {
			continue
		}
		prefix := strings.HasPrefix(strings.ToLower(e.Name), q)
		hits = append(hits, scored{e, prefix})
	}
	sort.SliceStable(hits, func(i, j int) bool {
		if hits[i].prefix != hits[j].prefix {
			return hits[i].prefix
		}
		return hits[i].e.Name < hits[j].e.Name
	})
	for _, h := range hits {
		add(h.e)
	}
	return out
}

// Insert returns the text the picker inserts for a style: "native" inserts
// the glyph; "text" inserts the shortcode so the built-in text style stands in
// for a missing platform emoji face.
func Insert(style string, e Entry) string {
	if style == "text" {
		return ":" + e.Name + ":"
	}
	return e.Char
}

// charIndex maps every known glyph to its entry, built once for RenderText.
var charIndex = func() map[string]Entry {
	out := make(map[string]Entry, len(Entries))
	for _, e := range Entries {
		out[e.Char] = e
	}
	return out
}()

// RenderText converts display text according to the active style without
// touching the document bytes: native leaves glyphs untouched; text replaces
// every known emoji glyph with its ":shortcode:" form. Unknown glyphs and
// plain text are preserved byte for byte. The conversion happens at render
// time, so switching the style changes already-open documents' display
// immediately, and reverting to native restores the glyphs in place.
func RenderText(style, src string) string {
	if style != "text" || src == "" {
		return src
	}
	var b strings.Builder
	for i := 0; i < len(src); {
		var hit string
		for ch := range charIndex {
			if strings.HasPrefix(src[i:], ch) {
				hit = ch
				break
			}
		}
		if hit == "" {
			_, size := utf8.DecodeRuneInString(src[i:])
			if size == 0 {
				break
			}
			b.WriteString(src[i : i+size])
			i += size
			continue
		}
		b.WriteString(":" + charIndex[hit].Name + ":")
		i += len(hit)
	}
	return b.String()
}

// Store persists the recently used emoji list beside the preferences.
type Store struct {
	Recent []string `json:"recent"`
	path   string
}

// RecentPath returns <library>/.gedit/emoji.json.
func RecentPath(root string) string {
	return filepath.Join(root, ".gedit", "emoji.json")
}

// NewStore loads the recent list, falling back to an empty one.
func NewStore(root string) *Store {
	s := &Store{path: RecentPath(root)}
	data, err := os.ReadFile(s.path)
	if err != nil {
		return s
	}
	var raw Store
	if err := json.Unmarshal(data, &raw); err != nil {
		return s
	}
	for _, ch := range raw.Recent {
		if ch != "" {
			s.Recent = append(s.Recent, ch)
		}
	}
	s.trim()
	return s
}

// NoteRecent moves ch to the front of the recent list and caps it at
// RecentCap.
func (s *Store) NoteRecent(ch string) {
	if ch == "" {
		return
	}
	out := make([]string, 0, RecentCap)
	out = append(out, ch)
	for _, r := range s.Recent {
		if r != ch && len(out) < RecentCap {
			out = append(out, r)
		}
	}
	s.Recent = out
}

func (s *Store) trim() {
	if len(s.Recent) > RecentCap {
		s.Recent = s.Recent[:RecentCap]
	}
}

// Save writes the recent list atomically.
func (s *Store) Save() error {
	s.trim()
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(s.path), ".emoji.json.tmp-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name)
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	_ = tmp.Chmod(0o644)
	_ = tmp.Sync()
	tmp.Close()
	return os.Rename(name, s.path)
}
