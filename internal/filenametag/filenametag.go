// Package filenametag matches configured tags against a video file's own name.
// It is shared by output.replace_existing_tags and metadata.nfo.filename_tags.
package filenametag

import (
	"path/filepath"
	"regexp"
	"strings"
)

// MatchingTags returns the tags, in their configured spelling and order, that the
// file's own name (never its folder) contains as whole words, case-insensitively.
// A tag matches only when a non-letter/non-digit (or the start/end of the name)
// sits on both sides, so "LTX" matches ABC-123-LTX and [LTX] ABC-123 but never
// ULTXA or ABC-123LTX. Tags are literal text, not patterns.
func MatchingTags(fileName string, tags []string) []string {
	name := filepath.Base(fileName)
	name = strings.TrimSuffix(name, filepath.Ext(name))
	var out []string
	for _, tag := range tags {
		tag = strings.TrimSpace(tag)
		if tag == "" {
			continue
		}
		wholeWord := `(?i)(?:^|[^\p{L}\p{N}])` + regexp.QuoteMeta(tag) + `(?:$|[^\p{L}\p{N}])`
		if regexp.MustCompile(wholeWord).MatchString(name) {
			out = append(out, tag)
		}
	}
	return out
}

// CarriesTag reports whether the file's name carries any of tags; see MatchingTags.
func CarriesTag(fileName string, tags []string) bool {
	return len(MatchingTags(fileName, tags)) > 0
}
