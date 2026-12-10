package update

import (
	"strconv"
	"strings"
)

// release is a parsed version like "v1.2.3". Builds between releases look
// like "v1.2.3-4-gabc1234" (git describe); they count as v1.2.3 plus a bit,
// so they're never older than the release they grew from.
type release struct {
	major, minor, patch int
	ahead               bool // commits after the tag, or uncommitted changes
}

// parseVersion reads "v1.2.3", "v1.2.3-4-gabc1234" or "v1.2.3-dirty".
// Anything else ("dev", a bare commit hash) reports false.
func parseVersion(s string) (release, bool) {
	s, ok := strings.CutPrefix(s, "v")
	if !ok {
		return release{}, false
	}
	core, rest, _ := strings.Cut(s, "-")
	parts := strings.Split(core, ".")
	if len(parts) != 3 {
		return release{}, false
	}
	var n [3]int
	for i, p := range parts {
		v, err := strconv.Atoi(p)
		if err != nil || v < 0 {
			return release{}, false
		}
		n[i] = v
	}
	return release{major: n[0], minor: n[1], patch: n[2], ahead: rest != ""}, true
}

// newer reports whether version a should replace version b. An unreadable b
// (a build made before there were any release tags) is older than any
// release; an unreadable a is never newer.
func newer(a, b string) bool {
	ra, ok := parseVersion(a)
	if !ok {
		return false
	}
	rb, ok := parseVersion(b)
	if !ok {
		return true
	}
	if ra.major != rb.major {
		return ra.major > rb.major
	}
	if ra.minor != rb.minor {
		return ra.minor > rb.minor
	}
	if ra.patch != rb.patch {
		return ra.patch > rb.patch
	}
	return ra.ahead && !rb.ahead
}
