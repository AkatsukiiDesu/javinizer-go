package nfo

import (
	"testing"

	"github.com/javinizer/javinizer-go/internal/models"
	"github.com/spf13/afero"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Filename-derived tags (metadata.nfo.filename_tags) reach the NFO as plain
// <tag> elements, which is the form Jellyfin imports as item tags.
func TestGenerate_CallerTagsAreWrittenAsTagElements(t *testing.T) {
	fs := afero.NewMemMapFs()
	g := NewGenerator(fs, &Config{FilenameTemplate: "<ID>.nfo"})
	movie := &models.Movie{ID: "ABC-123", ContentID: "abc00123", Title: "Synthetic"}

	require.NoError(t, g.Generate(t.Context(), movie, "/out", "", "", []string{"LTX", "JAV"}))
	body, err := afero.ReadFile(fs, "/out/ABC-123.nfo")
	require.NoError(t, err)
	assert.Contains(t, string(body), "<tag>LTX</tag>")
	assert.Contains(t, string(body), "<tag>JAV</tag>")

	require.NoError(t, g.Generate(t.Context(), movie, "/plain", "", "", nil))
	plain, err := afero.ReadFile(fs, "/plain/ABC-123.nfo")
	require.NoError(t, err)
	assert.NotContains(t, string(plain), "<tag>", "no tag element when there are no tags")
}
