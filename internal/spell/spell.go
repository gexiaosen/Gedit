// Package spell checks the English words of a note against a small embedded
// dictionary, with a per-library user dictionary and edit-distance
// suggestions. The package is pure Go: it must not import MyGo, and a corrupt
// or missing user dictionary falls back to the embedded list instead of
// failing the editor.
package spell

import (
	"bytes"
	"compress/gzip"
	_ "embed"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"unicode"
)

// words.txt.gz is the embedded headword list, one lower-case word per line,
// gzip compressed. The generator and its source are documented in
// docs/EDITING.md.
//
//go:embed assets/words.txt.gz
var wordsGZ []byte

// Issue is one flagged word: rune offsets into the checked text, from Start
// inclusive to End exclusive.
type Issue struct {
	Start int
	End   int
	Word  string
}

// Checker answers dictionary and suggestion questions for one language. The
// embedded base list is shared read-only; the user words and the session
// ignore list belong to the checker.
type Checker struct {
	lang    string
	base    map[string]struct{}
	builtin map[string]struct{}
	user    map[string]struct{}
	ignored map[string]struct{}
}

var (
	baseOnce sync.Once
	baseMap  map[string]struct{}
	baseList []string
	baseErr  error
)

// builtinWords covers the technical terms a Chinese note mixes with English
// but the small frequency list misses: markup, code and UI vocabulary. They
// are accepted but never offered as suggestions.
var builtinWords = []string{
	"markdown", "api", "xml", "html", "css", "json", "csv", "tsv", "sql",
	"git", "cli", "ui", "ux", "cpu", "gpu", "ram", "ssd", "nas", "http",
	"https", "url", "uri", "rest", "rpc", "sdk", "ide", "lsp", "cjk",
	"utf8", "utf16", "ascii", "regex", "regexp", "frontend", "backend",
	"login", "logout", "signup", "signin", "setup", "repo", "commit",
	"branch", "merge", "clone", "deploy", "dev", "prod", "staging",
	"sandbox", "daemon", "thread", "mutex", "heap", "stack", "cache",
	"buffer", "string", "slice", "struct", "pointer", "compiler", "linker",
	"runtime", "framework", "plugin", "widget", "modal", "popover", "caret",
	"gutter", "clipboard", "undo", "redo", "palette", "sidebar", "outline",
	"attachment", "spell", "spellcheck", "vim", "gedit", "mygo", "docx",
	"xlsx", "pdf", "png", "jpg", "gif", "svg", "ico", "font", "glyph",
	"theme", "popover", "tooltip", "shortcut", "keybinding", "keymap",
}

// commonWords is a small tier of high-frequency function and content words.
// The embedded list has no frequency weights, so Suggest breaks a distance
// tie by lifting these common words above rarer same-distance candidates:
// "the" stays the first correction for "teh" instead of an alphabetical
// near-miss such as "tech".
var commonWords = sliceSet([]string{
	"the", "be", "to", "of", "and", "a", "in", "that", "have", "i", "it",
	"for", "not", "on", "with", "he", "as", "you", "do", "at", "this",
	"but", "his", "by", "from", "they", "we", "say", "her", "she", "or",
	"an", "will", "my", "one", "all", "would", "there", "their", "what",
	"so", "up", "out", "if", "about", "who", "get", "which", "go", "me",
	"when", "make", "can", "like", "no", "just", "him", "know", "take",
	"into", "your", "good", "some", "could", "them", "see", "other",
	"than", "then", "now", "only", "come", "its", "over", "think",
	"also", "after", "use", "two", "how", "our", "work", "first", "well",
	"way", "even", "new", "want", "because", "any", "these", "give",
	"most", "us", "are", "was", "were", "had", "did", "has", "been",
})

// New returns a checker for the language: "en" checks English words; "zh"
// skips everything, because Chinese has no segmentation here.
func New(lang string) *Checker {
	return &Checker{
		lang:    lang,
		base:    loadBase(),
		builtin: sliceSet(builtinWords),
		user:    map[string]struct{}{},
		ignored: map[string]struct{}{},
	}
}

// SetLanguage swaps the checker's language without dropping its user words.
func (c *Checker) SetLanguage(lang string) { c.lang = lang }

// AddUser adds a word to the user dictionary: lower-cased, trimmed and
// validated. The word is accepted from this call on.
func (c *Checker) AddUser(word string) {
	if w, ok := normalizeWord(word); ok {
		c.user[w] = struct{}{}
		delete(c.ignored, w)
	}
}

// Ignore forgets a word for this session only: it is not written to the user
// dictionary and comes back after a restart.
func (c *Checker) Ignore(word string) {
	if w, ok := normalizeWord(word); ok {
		c.ignored[w] = struct{}{}
	}
}

// UserWords returns the saved user words, sorted and unique.
func (c *Checker) UserWords() []string {
	out := make([]string, 0, len(c.user))
	for w := range c.user {
		out = append(out, w)
	}
	sort.Strings(out)
	return out
}

// SetUserWords replaces the user dictionary after it has been read from disk.
func (c *Checker) SetUserWords(words []string) {
	c.user = map[string]struct{}{}
	for _, w := range words {
		if n, ok := normalizeWord(w); ok {
			c.user[n] = struct{}{}
		}
	}
}

// Check scans text and returns every flagged word. Offsets are rune offsets
// into text. A nil or empty result means nothing was flagged.
func (c *Checker) Check(text string) []Issue {
	if c.lang == "zh" || strings.TrimSpace(text) == "" {
		return nil
	}
	runes := []rune(text)
	skip := c.skipMask(runes)
	var issues []Issue
	for i := 0; i < len(runes); {
		if !isWordRune(runes[i]) {
			i++
			continue
		}
		j := i
		for j < len(runes) && (isWordRune(runes[j]) || runes[j] == '\'') {
			j++
		}
		word := strings.Trim(string(runes[i:j]), "'")
		if c.checkable(runes, skip, i, j, word) && !c.accepted(word) {
			lw := strings.ToLower(strings.ReplaceAll(word, "'", ""))
			if _, bad := c.ignored[lw]; !bad {
				issues = append(issues, Issue{Start: i, End: j, Word: word})
			}
		}
		i = j
	}
	return issues
}

// accepted reports whether the token should pass the spell check: it is
// known in any inflected shape, or a capitalized word without a plausible
// dictionary correction, which we treat as a proper noun. A capitalized
// word whose lower-case shape is unknown still passes only when no
// near-miss candidate exists; "Teh" has the candidate "the" and stays
// flagged, while an invented name like "Qwxyz" does not.
func (c *Checker) accepted(word string) bool {
	if c.known(word) {
		return true
	}
	lw := strings.ToLower(strings.ReplaceAll(word, "'", ""))
	if isTitleCase(word) && !c.plausible(lw) {
		return true
	}
	return false
}

// plausible reports whether the lower-case word has an obvious dictionary
// correction: a collapsed-doubling stem that is known, or an edit-distance-1
// candidate in the base, built-in or user dictionary. It does not count a
// correction against inflection stems, so a real inflected form is never
// pushed here by its own suffix handling.
func (c *Checker) plausible(lw string) bool {
	if len(lw) < 2 || len(lw) > 16 || !asciiWord(lw) {
		return false
	}
	if folded := collapseDoubles(lw); folded != lw && c.inDictionary(folded) {
		return true
	}
	return c.edit1Known(lw)
}

// inDictionary reports whether w is in the base list, the built-in glossary
// or the user dictionary, without consulting inflection stems.
func (c *Checker) inDictionary(w string) bool {
	if w == "" {
		return true
	}
	if _, ok := c.base[w]; ok {
		return true
	}
	if _, ok := c.builtin[w]; ok {
		return true
	}
	_, ok := c.user[w]
	return ok
}

// edit1Known generates every deletion, transposition, substitution and
// insertion candidate and looks each up in the flat dictionary set.
func (c *Checker) edit1Known(w string) bool {
	r := []rune(w)
	// Deletion.
	for i := range r {
		cand := string(append(append([]rune{}, r[:i]...), r[i+1:]...))
		if c.inDictionary(cand) {
			return true
		}
	}
	// Adjacent transposition.
	for i := 0; i+1 < len(r); i++ {
		s := append([]rune{}, r...)
		s[i], s[i+1] = s[i+1], s[i]
		if c.inDictionary(string(s)) {
			return true
		}
	}
	// Substitution.
	for i := range r {
		for _, a := range alphabet {
			if a == r[i] {
				continue
			}
			s := append([]rune{}, r...)
			s[i] = a
			if c.inDictionary(string(s)) {
				return true
			}
		}
	}
	// Insertion.
	for i := 0; i <= len(r); i++ {
		for _, a := range alphabet {
			s := make([]rune, 0, len(r)+1)
			s = append(s, r[:i]...)
			s = append(s, a)
			s = append(s, r[i:]...)
			if c.inDictionary(string(s)) {
				return true
			}
		}
	}
	return false
}

// collapseDoubles turns every run of adjacent repeated letters into one, so
// "dogg" compares against "dog" and "bussiness" against "busines"-style stems.
func collapseDoubles(w string) string {
	r := []rune(w)
	var b []rune
	for i, x := range r {
		if i > 0 && x == r[i-1] {
			continue
		}
		b = append(b, x)
	}
	return string(b)
}

const alphabet = "abcdefghijklmnopqrstuvwxyz"

func isTitleCase(word string) bool {
	r := []rune(word)
	if len(r) < 2 || !unicode.IsUpper(r[0]) {
		return false
	}
	for _, x := range r[1:] {
		if unicode.IsUpper(x) {
			return false
		}
	}
	return true
}

func asciiWord(w string) bool {
	for _, r := range w {
		if r < 'a' || r > 'z' {
			return false
		}
	}
	return true
}

// checkable reports whether the run [i, j) may be checked at all: it skips
// code, links, URLs, mentions, acronyms and camelCase words before the
// dictionary is asked.
func (c *Checker) checkable(runes []rune, skip []bool, i, j int, word string) bool {
	if len([]rune(word)) < 3 {
		return false
	}
	for k := i; k < j; k++ {
		if skip[k] {
			return false
		}
	}
	lower := strings.ToLower(word)
	// All-caps abbreviations (API, XML, TODO) are not checked.
	if word == strings.ToUpper(word) && len(word) >= 2 {
		return false
	}
	// camelCase and PascalCase carry their own spelling; a capital after a
	// lower-case letter marks the word as a compound identifier.
	for k := 1; k < len(word); k++ {
		if word[k] >= 'A' && word[k] <= 'Z' && word[k-1] >= 'a' && word[k-1] <= 'z' {
			return false
		}
	}
	// Digits, hyphenated compounds and non-ASCII (accented) words belong to
	// code, names or prose this checker does not segment.
	if strings.ContainsAny(lower, "0123456789-_") {
		return false
	}
	for _, r := range word {
		if r != '\'' && (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') {
			return false
		}
	}
	return true
}

// known reports whether the word, in any of its common inflected shapes, is in
// the embedded list, the built-in technical glossary or the user dictionary.
func (c *Checker) known(word string) bool {
	lw := strings.ToLower(strings.ReplaceAll(word, "'", ""))
	if lw == "" {
		return true
	}
	if _, ok := c.base[lw]; ok {
		return true
	}
	if _, ok := c.builtin[lw]; ok {
		return true
	}
	if _, ok := c.user[lw]; ok {
		return true
	}
	for _, stem := range stems(lw) {
		if _, ok := c.base[stem]; ok {
			return true
		}
		if _, ok := c.builtin[stem]; ok {
			return true
		}
		if _, ok := c.user[stem]; ok {
			return true
		}
	}
	return false
}

// skipMask marks the runes that never belong to a checkable word: fenced code
// blocks, inline code, Wiki-style [[links]], Markdown link targets, URLs and
// @mentions.
func (c *Checker) skipMask(runes []rune) []bool {
	skip := make([]bool, len(runes))
	inFence := false
	inlineCode := false
	for i := 0; i < len(runes); i++ {
		if atLineStart(runes, i) && startsFence(runes, i) {
			inFence = !inFence
			j := lineEnd(runes, i)
			for k := i; k < j; k++ {
				skip[k] = true
			}
			i = j - 1
			continue
		}
		if inFence {
			skip[i] = true
			continue
		}
		if runes[i] == '`' {
			inlineCode = !inlineCode
			skip[i] = true
			continue
		}
		if inlineCode {
			skip[i] = true
			continue
		}
	}
	// Pair-based spans, collected on the un-fenced text.
	c.markPair(runes, skip, "[[", "]]")
	c.markLinkTarget(runes, skip)
	c.markURLs(runes, skip)
	c.markMentions(runes, skip)
	return skip
}

// markPair skips the text between two delimiter strings, including the
// delimiters themselves.
func (c *Checker) markPair(runes []rune, skip []bool, open, close string) {
	or, cr := []rune(open), []rune(close)
	for i := 0; i <= len(runes)-len(or); i++ {
		if matchAt(runes, i, or) {
			end := indexAt(runes, i+len(or), cr)
			if end < 0 {
				end = len(runes)
			} else {
				end += len(cr)
			}
			for k := i; k < end; k++ {
				skip[k] = true
			}
			i = end - 1
		}
	}
}

// markLinkTarget skips the URL inside a Markdown [text](target) link.
func (c *Checker) markLinkTarget(runes []rune, skip []bool) {
	for i := 1; i < len(runes); i++ {
		if runes[i-1] == ']' && runes[i] == '(' {
			end := i + 1
			for end < len(runes) && runes[end] != ')' {
				end++
			}
			for k := i; k <= end && k < len(runes); k++ {
				skip[k] = true
			}
			i = end
		}
	}
}

// markURLs skips http(s) and www URLs up to the first whitespace or closing
// punctuation.
func (c *Checker) markURLs(runes []rune, skip []bool) {
	urls := []string{"https://", "http://", "www."}
	for _, u := range urls {
		ur := []rune(u)
		for i := 0; i <= len(runes)-len(ur); i++ {
			if !matchAt(runes, i, ur) {
				continue
			}
			end := i + len(ur)
			for end < len(runes) {
				r := runes[end]
				if r == ' ' || r == '\n' || r == ')' || r == ']' || r == '>' || r == '"' || r == '\'' {
					break
				}
				end++
			}
			for k := i; k < end; k++ {
				skip[k] = true
			}
			i = end - 1
		}
	}
}

// markMentions skips @mentions: the @ and the latin run after it.
func (c *Checker) markMentions(runes []rune, skip []bool) {
	for i := 0; i < len(runes); i++ {
		if runes[i] != '@' {
			continue
		}
		j := i + 1
		for j < len(runes) && isLetter(runes[j]) {
			j++
		}
		if j > i+1 {
			for k := i; k < j; k++ {
				skip[k] = true
			}
		}
	}
}

// Suggest returns up to limit corrections for a misspelled word, nearest
// first: edit distance, then shared prefix, then length difference. Words
// more than two edits away are not offered.
func (c *Checker) Suggest(word string, limit int) []string {
	lw, ok := normalizeWord(word)
	if !ok || limit <= 0 {
		return nil
	}
	type cand struct {
		word   string
		common bool
		dist   int
		prefix int
		shared int
		length int
	}
	var out []cand
	pool := make(map[string]struct{}, len(c.base)+len(c.user))
	for w := range c.base {
		pool[w] = struct{}{}
	}
	for w := range c.user {
		pool[w] = struct{}{}
	}
	for w := range pool {
		if w == lw || abs(len(w)-len(lw)) > 2 {
			continue
		}
		d := levenshtein(lw, w, 2)
		if d < 0 || d > 2 {
			continue
		}
		_, common := commonWords[w]
		out = append(out, cand{w, common, d, commonPrefix(lw, w), sharedChars(lw, w), abs(len(w) - len(lw))})
	}
	sort.Slice(out, func(a, b int) bool {
		x, y := out[a], out[b]
		if x.dist != y.dist {
			return x.dist < y.dist
		}
		if x.common != y.common {
			return x.common
		}
		if x.prefix != y.prefix {
			return x.prefix > y.prefix
		}
		if x.shared != y.shared {
			return x.shared > y.shared
		}
		if x.length != y.length {
			return x.length < y.length
		}
		return x.word < y.word
	})
	if len(out) > limit {
		out = out[:limit]
	}
	res := make([]string, len(out))
	for i, c := range out {
		res[i] = c.word
	}
	return res
}

// FrontMatterLang extracts the checker-language override from a document's
// front matter. The keys spellLang and lang accept "en" or "zh"; quotes,
// surrounding whitespace and other keys are ignored. An empty result means
// the note does not override the global SpellLang preference.
func FrontMatterLang(front string) string {
	for _, line := range strings.Split(front, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		switch strings.TrimSpace(strings.ToLower(key)) {
		case "spelllang", "lang":
			lang := normalizeLangValue(value)
			if lang != "" {
				return lang
			}
		}
	}
	return ""
}

// ResolveLang picks the checker language for one note: the front-matter
// override when present, otherwise the persisted global preference.
func ResolveLang(pref, front string) string {
	if lang := FrontMatterLang(front); lang != "" {
		return lang
	}
	return normalizeLangValue(pref)
}

func normalizeLangValue(v string) string {
	v = strings.ToLower(strings.Trim(strings.TrimSpace(v), "\"' "))
	switch v {
	case "en", "zh":
		return v
	}
	return ""
}

// DictionaryPath returns the per-library user dictionary beside the
// preferences: <library>/.gedit/dictionary.txt.
func DictionaryPath(root string) string {
	return filepath.Join(root, ".gedit", "dictionary.txt")
}

// LoadUserDictionary reads one word per line; blank lines and # comments are
// ignored. A missing file is an empty dictionary, not an error.
func LoadUserDictionary(path string) ([]string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var out []string
	seen := map[string]struct{}{}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if w, ok := normalizeWord(line); ok {
			if _, dup := seen[w]; !dup {
				seen[w] = struct{}{}
				out = append(out, w)
			}
		}
	}
	return out, nil
}

// SaveUserDictionary writes the words atomically: a temporary file in the
// preferences directory is written, synced and renamed over the old file, so
// a crash mid-write cannot leave a truncated dictionary.
func SaveUserDictionary(path string, words []string) error {
	clean := map[string]struct{}{}
	for _, w := range words {
		if n, ok := normalizeWord(w); ok {
			clean[n] = struct{}{}
		}
	}
	list := make([]string, 0, len(clean))
	for w := range clean {
		list = append(list, w)
	}
	sort.Strings(list)
	var buf bytes.Buffer
	for _, w := range list {
		buf.WriteString(w)
		buf.WriteByte('\n')
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".dictionary.txt.tmp-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name)
	if _, err := tmp.Write(buf.Bytes()); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Chmod(0o644); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(name, path)
}

// --- internal helpers -------------------------------------------------------

func loadBase() map[string]struct{} {
	baseOnce.Do(func() {
		baseMap = map[string]struct{}{}
		baseList = nil
		zr, err := gzip.NewReader(bytes.NewReader(wordsGZ))
		if err != nil {
			baseErr = err
			return
		}
		defer zr.Close()
		buf := make([]byte, 0, 512)
		one := make([]byte, 1)
		for {
			n, err := zr.Read(one)
			if n > 0 {
				if one[0] == '\n' {
					w := strings.TrimSpace(string(buf))
					if w != "" {
						if _, dup := baseMap[w]; !dup {
							baseList = append(baseList, w)
						}
						baseMap[w] = struct{}{}
					}
					buf = buf[:0]
				} else {
					buf = append(buf, one[0])
				}
			}
			if err != nil {
				break
			}
		}
	})
	return baseMap
}

// stems returns the word's likely lemmas after stripping common inflections.
// The checker accepts the word if any lemma is known; a false accept costs
// less than a false alarm here.
func stems(w string) []string {
	var out []string
	add := func(s string) {
		if len(s) >= 3 {
			out = append(out, s)
		}
	}
	add(w)
	if strings.HasSuffix(w, "ies") && len(w) > 5 {
		add(w[:len(w)-3] + "y")
	}
	if strings.HasSuffix(w, "es") {
		add(w[:len(w)-2])
		add(w[:len(w)-1])
	}
	if strings.HasSuffix(w, "s") && len(w) > 3 {
		add(w[:len(w)-1])
	}
	if strings.HasSuffix(w, "ied") && len(w) > 5 {
		add(w[:len(w)-3] + "y")
	}
	if strings.HasSuffix(w, "ed") {
		b := w[:len(w)-2]
		add(b)
		add(b + "e")
		add(undouble(b))
	}
	if strings.HasSuffix(w, "ing") {
		b := w[:len(w)-3]
		add(b)
		add(b + "e")
		add(undouble(b))
	}
	if strings.HasSuffix(w, "ier") && len(w) > 5 {
		add(w[:len(w)-3] + "y")
	}
	if strings.HasSuffix(w, "iest") && len(w) > 6 {
		add(w[:len(w)-4] + "y")
	}
	if strings.HasSuffix(w, "er") {
		b := w[:len(w)-2]
		add(b)
		add(b + "e")
	}
	if strings.HasSuffix(w, "est") {
		b := w[:len(w)-3]
		add(b)
		add(b + "e")
	}
	if strings.HasSuffix(w, "ly") && len(w) > 4 {
		add(w[:len(w)-2])
	}
	return out
}

// undouble reverts a doubled final consonant: stopped -> stop, running -> run.
func undouble(w string) string {
	if len(w) < 3 {
		return w
	}
	if w[len(w)-1] == w[len(w)-2] && isConsonant(w[len(w)-1]) {
		return w[:len(w)-1]
	}
	return w
}

func isConsonant(b byte) bool {
	return !(b == 'a' || b == 'e' || b == 'i' || b == 'o' || b == 'u')
}

// levenshtein returns the edit distance between a and b, counting an adjacent
// transposition (teh -> the) as one edit, or -1 once it passes cutoff, so a
// two-edit suggestion never pays for a full matrix.
func levenshtein(a, b string, cutoff int) int {
	ar, br := []rune(a), []rune(b)
	if abs(len(ar)-len(br)) > cutoff {
		return -1
	}
	n, m := len(ar), len(br)
	d := make([][]int, n+1)
	for i := range d {
		d[i] = make([]int, m+1)
	}
	for i := 0; i <= n; i++ {
		d[i][0] = i
	}
	for j := 0; j <= m; j++ {
		d[0][j] = j
	}
	for i := 1; i <= n; i++ {
		best := i
		for j := 1; j <= m; j++ {
			cost := 1
			if ar[i-1] == br[j-1] {
				cost = 0
			}
			d[i][j] = min3(d[i-1][j]+1, d[i][j-1]+1, d[i-1][j-1]+cost)
			if i > 1 && j > 1 && ar[i-1] == br[j-2] && ar[i-2] == br[j-1] {
				d[i][j] = min2(d[i][j], d[i-2][j-2]+1)
			}
			if d[i][j] < best {
				best = d[i][j]
			}
		}
		if best > cutoff {
			return -1
		}
	}
	return d[n][m]
}

func min2(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// sharedChars counts the multiset intersection of two words' runes.
func sharedChars(a, b string) int {
	var ca, cb [26]int
	for _, r := range a {
		ca[r-'a']++
	}
	for _, r := range b {
		cb[r-'a']++
	}
	n := 0
	for i := 0; i < 26; i++ {
		if ca[i] < cb[i] {
			n += ca[i]
		} else {
			n += cb[i]
		}
	}
	return n
}

func commonPrefix(a, b string) int {
	n := min(len(a), len(b))
	for i := 0; i < n; i++ {
		if a[i] != b[i] {
			return i
		}
	}
	return n
}

func normalizeWord(word string) (string, bool) {
	w := strings.ToLower(strings.Trim(strings.TrimSpace(word), "'"))
	if w == "" {
		return "", false
	}
	for _, r := range w {
		if r < 'a' || r > 'z' {
			return "", false
		}
	}
	if len(w) < 2 {
		return "", false
	}
	return w, true
}

func sliceSet(words []string) map[string]struct{} {
	out := map[string]struct{}{}
	for _, w := range words {
		out[w] = struct{}{}
	}
	return out
}

func isLetter(r rune) bool {
	return r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z'
}

// isWordRune collects Unicode letters into one token; checkable then rejects
// the token if it holds a non-ASCII letter, so accented words are never
// split into a misleading ASCII fragment.
func isWordRune(r rune) bool { return unicode.IsLetter(r) }

func matchAt(runes []rune, i int, pat []rune) bool {
	if i+len(pat) > len(runes) {
		return false
	}
	for k, p := range pat {
		if runes[i+k] != p {
			return false
		}
	}
	return true
}

func indexAt(runes []rune, i int, pat []rune) int {
	for k := i; k <= len(runes)-len(pat); k++ {
		if matchAt(runes, k, pat) {
			return k
		}
	}
	return -1
}

func atLineStart(runes []rune, i int) bool {
	if i == 0 {
		return true
	}
	return runes[i-1] == '\n'
}

func startsFence(runes []rune, i int) bool {
	return matchAt(runes, i, []rune("```"))
}

func lineEnd(runes []rune, i int) int {
	for k := i; k < len(runes); k++ {
		if runes[k] == '\n' {
			return k
		}
	}
	return len(runes)
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

func min3(a, b, c int) int {
	if a < b {
		if a < c {
			return a
		}
		return c
	}
	if b < c {
		return b
	}
	return c
}
