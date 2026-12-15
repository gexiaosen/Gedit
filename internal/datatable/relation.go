package datatable

import (
	"os"
	"strings"
)

// relationSep splits a stored relation cell into the target library-relative
// CSV path and the row identifier (the target row's first-column value):
//
//	<relative/path.csv>@<首列值>
//
// The path is library-relative, slashed, and the row key is matched
// case-insensitively after trimming spaces. Both halves are required; an
// empty or malformed cell renders as a broken reference instead of opening
// anything.
const relationSep = "@"

// RelationRef is the parsed form of one relation cell.
type RelationRef struct {
	Rel       string
	Key       string
	Empty     bool
	Malformed bool
}

// ParseRelation splits a raw cell value into target path and row key.
func ParseRelation(cell string) RelationRef {
	c := strings.TrimSpace(cell)
	if c == "" {
		return RelationRef{Empty: true}
	}
	i := strings.Index(c, relationSep)
	if i < 0 {
		return RelationRef{Rel: c, Malformed: true}
	}
	rel := strings.TrimSpace(c[:i])
	key := strings.TrimSpace(c[i+1:])
	if rel == "" || key == "" {
		return RelationRef{Rel: rel, Key: key, Malformed: true}
	}
	return RelationRef{Rel: rel, Key: key}
}

// RelationStatus reports why a resolved reference is (or is not) usable.
type RelationStatus int

const (
	// RelUnset: the cell is empty.
	RelUnset RelationStatus = iota
	// RelOK: target CSV and keyed row both exist.
	RelOK
	// RelInvalidFormat: the cell does not hold a path@key reference.
	RelInvalidFormat
	// RelMissingTarget: the target CSV does not exist under the library.
	RelMissingTarget
	// RelMissingRow: the target CSV exists but has no row with that key.
	RelMissingRow
)

// ResolveRelation loads the target CSV under root and locates the row whose
// first column matches the stored key. The target table is returned only
// when status is RelOK; other statuses carry enough information for the UI to
// draw a broken chip without opening anything.
func ResolveRelation(root, cell string) (RelationRef, *Table, int, RelationStatus) {
	ref := ParseRelation(cell)
	if ref.Empty {
		return ref, nil, -1, RelUnset
	}
	if ref.Malformed {
		return ref, nil, -1, RelInvalidFormat
	}
	target, err := Load(root, ref.Rel)
	if err != nil {
		if os.IsNotExist(err) {
			return ref, nil, -1, RelMissingTarget
		}
		return ref, nil, -1, RelMissingTarget
	}
	idx := target.FindRowByKey(ref.Key)
	if idx < 0 {
		return ref, target, -1, RelMissingRow
	}
	return ref, target, idx, RelOK
}

// FindRowByKey returns the first row whose first column equals key after
// trimming, or -1 when no row matches.
func (t *Table) FindRowByKey(key string) int {
	want := strings.TrimSpace(key)
	for i, row := range t.Rows {
		if len(row) > 0 && strings.TrimSpace(row[0]) == want {
			return i
		}
	}
	return -1
}
