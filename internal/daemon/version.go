package daemon

import (
	"strconv"
	"strings"
)

// parseVersion parses "X.Y.Z" (an optional "v" prefix and a "-suffix" are
// allowed). Development builds ("dev", "0.1.0-dev") are not comparable.
func parseVersion(v string) ([3]int, bool) {
	var out [3]int
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	if v == "" || strings.Contains(v, "-") || strings.Contains(v, "+") {
		return out, false
	}
	parts := strings.Split(v, ".")
	if len(parts) != 3 {
		return out, false
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return out, false
		}
		out[i] = n
	}
	return out, true
}

// isOlder reports whether running is a release strictly older than this.
// Anything unparsable (dev builds, unknown) is never treated as older.
func isOlder(running, this string) bool {
	r, ok1 := parseVersion(running)
	t, ok2 := parseVersion(this)
	if !ok1 || !ok2 {
		return false
	}
	for i := 0; i < 3; i++ {
		if r[i] != t[i] {
			return r[i] < t[i]
		}
	}
	return false
}
