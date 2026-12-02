// Package filenametag matches configured tags against a video file's own name.
// It is shared by output.replace_existing_tags and metadata.nfo.filename_tags.
//
package filenametag

import (
	"path/filepath"
	"regexp"
	"strings"
	"sync"
)

// tagRegexCache holds one compiled matcher per distinct tag list so the per-file
// check does no regexp compilation after the first file of a run.
var tagRegexCache sync.Map // map[string]*regexp.Regexp

func tagRegex(tags []string) *regexp.Regexp {
	quoted := make([]string, 0, len(tags))
	for _, t := range tags {
		if t = strings.TrimSpace(t); t != "" {
			quoted = append(quoted, regexp.QuoteMeta(t))
		}
	}
	if len(quoted) == 0 {
		return nil
	}
	key := strings.Join(quoted, "\x00")
	if cached, ok := tagRegexCache.Load(key); ok {
		re, _ := cached.(*regexp.Regexp)
		return re
	}
	re := regexp.MustCompile(`(?i)(?:^|[^\p{L}\p{N}])(?:` + strings.Join(quoted, "|") + `)(?:$|[^\p{L}\p{N}])`)
	tagRegexCache.Store(key, re)
	return re
}

// CarriesTag reports whether a video file's own name (never its folder) contains
// one of tags as a whole word, case-insensitively. A tag matches only when a
// non-letter/non-digit (or the start/end of the name) sits on both sides, so
// "LTX" matches ABC-123-LTX, [LTX] ABC-123 and ABC-123_ltx but never ULTXA or
// ABC-123LTX. Tags are literal text, not patterns. No tags means no match.
func CarriesTag(fileName string, tags []string) bool {
	re := tagRegex(tags)
	if re == nil {
		return false
	}
	name := filepath.Base(fileName)
	return re.MatchString(strings.TrimSuffix(name, filepath.Ext(name)))
}

// MatchingTags returns the configured tags (in their configured spelling, in
// configured order, without duplicates) that fileName carries as whole words. It
// applies exactly the CarriesTag rules to each tag individually, so a file named
// ABC-123-LTX.mp4 with tags [LTX, Uncut] yields [LTX].
func MatchingTags(fileName string, tags []string) []string {
	var out []string
	seen := map[string]bool{}
	for _, tag := range tags {
		tag = strings.TrimSpace(tag)
		if tag == "" || seen[strings.ToLower(tag)] {
			continue
		}
		if CarriesTag(fileName, []string{tag}) {
			seen[strings.ToLower(tag)] = true
			out = append(out, tag)
		}
	}
	return out
}
