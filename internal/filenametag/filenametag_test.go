package filenametag

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestCarriesTag(t *testing.T) {
	tags := []string{"LTX"}
	cases := map[string]bool{
		"ABC-123-LTX.mp4":                    true,
		"ABC-123 LTX.mp4":                    true,
		"ABC-123_ltx.mp4":                    true,
		"[LTX] ABC-123.mp4":                  true,
		"ABC-123.[LTX].mkv":                  true,
		"LTX-ABC-123.mp4":                    true,
		"ABC-123-LTX-pt1.mp4":                true,
		"/inbox/sub/ABC-123-LTX.mp4":         true,
		"ABC-123.mp4":                        false,
		"ABC-123-LTXX.mp4":                   false, // not a whole word
		"ULTXA-123.mp4":                      false, // inside another word
		"ABC-123LTX.mp4":                     false, // fused to the id
		"ABC-123-HD.mp4":                     false,
		"/library/LTX/ABC-123.mp4":           false, // the folder is not part of the decision
		"":                                   false,
	}
	for name, want := range cases {
		assert.Equal(t, want, CarriesTag(name, tags), name)
	}

	assert.False(t, CarriesTag("ABC-123-LTX.mp4", nil), "no tags configured")
	assert.False(t, CarriesTag("ABC-123-LTX.mp4", []string{"", "  "}), "blank tags are ignored")
	assert.True(t, CarriesTag("ABC-123-uncut.mp4", []string{"LTX", "Uncut"}), "any configured tag, case-insensitive")
	assert.True(t, CarriesTag("ABC-123-C++.mp4", []string{"C++"}), "tags are literal text, never regular expressions")
	assert.False(t, CarriesTag("ABC-123-LTX.mp4", []string{".*"}), "regexp metacharacters do not widen the match")
}

func TestMatchingTags(t *testing.T) {
	assert.Equal(t, []string{"LTX"}, MatchingTags("ABC-123-LTX.mp4", []string{"LTX", "Uncut"}))
	assert.Equal(t, []string{"LTX", "Uncut"}, MatchingTags("[LTX] ABC-123 uncut.mp4", []string{"LTX", "Uncut"}), "configured spelling and order are kept")
	assert.Empty(t, MatchingTags("ABC-123.mp4", []string{"LTX"}))
	assert.Empty(t, MatchingTags("ABC-123-LTXX.mp4", []string{"LTX"}), "whole words only")
	assert.Empty(t, MatchingTags("ABC-123-LTX.mp4", nil))
	assert.Equal(t, []string{"LTX"}, MatchingTags("ABC-123-LTX.mp4", []string{"LTX", "ltx", " LTX "}), "duplicates and blanks collapse")
}
