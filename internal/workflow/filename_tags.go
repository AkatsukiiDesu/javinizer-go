package workflow

import (
	"strings"

	"github.com/javinizer/javinizer-go/internal/filenametag"
	"github.com/javinizer/javinizer-go/internal/models"
)

// withFilenameTags adds the metadata.nfo.filename_tags carried by the SOURCE
// filename (organize may have renamed the file) to tags, skipping any already
// present in another letter case.
func withFilenameTags(tags []string, match models.FileMatchInfo, configured []string) []string {
	name := match.Name
	if name == "" {
		name = match.Path
	}
	have := make(map[string]bool, len(tags))
	for _, tag := range tags {
		have[strings.ToLower(tag)] = true
	}
	for _, tag := range filenametag.MatchingTags(name, configured) {
		if !have[strings.ToLower(tag)] {
			have[strings.ToLower(tag)] = true
			tags = append(tags, tag)
		}
	}
	return tags
}
