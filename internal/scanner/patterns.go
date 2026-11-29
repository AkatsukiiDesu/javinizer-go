package scanner

import (
	"path/filepath"
	"strings"
)

// nameMatcher evaluates a set of filepath.Match-style glob patterns against a
// base name. Patterns made only of literal text with `*` at the ends — by far
// the common shape ("*-trailer*", "@eaDir", "*.part") — are compiled once into
// exact/prefix/suffix/contains checks that need no glob parsing per file;
// anything else keeps the exact filepath.Match semantics. Because the input is
// always a base name (it never contains a path separator), `*` matching "any
// run of non-separator characters" is identical to "any run of characters".
type nameMatcher struct {
	exact    map[string]struct{}
	prefixes []string
	suffixes []string
	contains []string
	complex  []string
}

func newNameMatcher(patterns []string) *nameMatcher {
	m := &nameMatcher{exact: make(map[string]struct{})}
	for _, p := range patterns {
		if p == "" {
			continue
		}
		// Invalid globs never match under filepath.Match; keep that behavior by
		// routing every non-trivially-literal pattern through it unchanged.
		core := strings.Trim(p, "*")
		if core == "" || strings.ContainsAny(core, `*?[\`) {
			m.complex = append(m.complex, p)
			continue
		}
		lead, trail := strings.HasPrefix(p, "*"), strings.HasSuffix(p, "*")
		// More than one leading/trailing star collapses to one; a pattern like
		// "**x" is equivalent to "*x" for base names.
		switch {
		case lead && trail:
			m.contains = append(m.contains, core)
		case lead:
			m.suffixes = append(m.suffixes, core)
		case trail:
			m.prefixes = append(m.prefixes, core)
		default:
			m.exact[core] = struct{}{}
		}
	}
	return m
}

func (m *nameMatcher) empty() bool {
	return m == nil || (len(m.exact) == 0 && len(m.prefixes) == 0 && len(m.suffixes) == 0 && len(m.contains) == 0 && len(m.complex) == 0)
}

func (m *nameMatcher) matches(name string) bool {
	if m.empty() {
		return false
	}
	if _, ok := m.exact[name]; ok {
		return true
	}
	for _, s := range m.contains {
		if strings.Contains(name, s) {
			return true
		}
	}
	for _, s := range m.prefixes {
		if strings.HasPrefix(name, s) {
			return true
		}
	}
	for _, s := range m.suffixes {
		if strings.HasSuffix(name, s) {
			return true
		}
	}
	for _, p := range m.complex {
		if ok, err := filepath.Match(p, name); err == nil && ok {
			return true
		}
	}
	return false
}
