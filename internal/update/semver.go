package update

import (
	"strconv"
	"strings"
)

// version is a small semantic-version tuple with an optional prerelease
// suffix. It covers the MAJOR.MINOR.PATCH forms Gedit publishes; full
// semver build metadata is ignored.
type version struct {
	major, minor, patch int
	pre                 string
}

// ParseVersion parses "v1.2.3", "1.2.3" or "1.2.3-rc.1". An empty input
// is treated as 0.0.0 so a missing manifest version never crashes check.
func ParseVersion(s string) (version, error) {
	s = strings.TrimSpace(strings.TrimPrefix(s, "v"))
	if s == "" {
		return version{}, nil
	}
	pre := ""
	if i := strings.Index(s, "-"); i >= 0 {
		pre = s[i+1:]
		s = s[:i]
	}
	parts := strings.Split(s, ".")
	if len(parts) > 3 {
		return version{}, &versionError{input: s}
	}
	v := version{pre: pre}
	for i, p := range parts {
		n, err := strconv.Atoi(strings.TrimSpace(p))
		if err != nil || n < 0 {
			return version{}, &versionError{input: s}
		}
		switch i {
		case 0:
			v.major = n
		case 1:
			v.minor = n
		case 2:
			v.patch = n
		}
	}
	return v, nil
}

type versionError struct{ input string }

func (e *versionError) Error() string { return "update: invalid semantic version: " + e.input }

// CompareVersion returns -1, 0 or 1 like strings.Compare: a < b, equal, a > b.
// A release build ranks above any prerelease of the same tuple.
func CompareVersion(a, b string) int {
	va, errA := ParseVersion(a)
	vb, errB := ParseVersion(b)
	if errA != nil || errB != nil {
		// Unparseable versions fall back to lexical order so a malformed
		// manifest can never crash the checker.
		return strings.Compare(a, b)
	}
	if va.major != vb.major {
		return intCmp(va.major, vb.major)
	}
	if va.minor != vb.minor {
		return intCmp(va.minor, vb.minor)
	}
	if va.patch != vb.patch {
		return intCmp(va.patch, vb.patch)
	}
	return comparePre(va.pre, vb.pre)
}

func intCmp(a, b int) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

// comparePre implements the subset of semver prerelease ordering: numeric
// identifiers compare numerically, others lexically; a missing prerelease
// (release) is greater than any prerelease.
func comparePre(a, b string) int {
	if a == b {
		return 0
	}
	if a == "" {
		return 1
	}
	if b == "" {
		return -1
	}
	as := strings.Split(a, ".")
	bs := strings.Split(b, ".")
	for i := 0; i < len(as) && i < len(bs); i++ {
		x, y := as[i], bs[i]
		xn, xErr := strconv.Atoi(x)
		yn, yErr := strconv.Atoi(y)
		switch {
		case xErr == nil && yErr == nil:
			if c := intCmp(xn, yn); c != 0 {
				return c
			}
		case xErr == nil:
			return -1 // numeric identifier precedes a string one
		case yErr == nil:
			return 1
		default:
			if c := strings.Compare(x, y); c != 0 {
				return c
			}
		}
	}
	return intCmp(len(as), len(bs))
}
