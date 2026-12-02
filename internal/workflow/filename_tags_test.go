package workflow

import (
	"context"
	"testing"

	"github.com/javinizer/javinizer-go/internal/models"
	"github.com/javinizer/javinizer-go/internal/nfo"
	"github.com/javinizer/javinizer-go/internal/organizer"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// tagCapturingNFOGen records the caller tags handed to NFO generation.
type tagCapturingNFOGen struct {
	stubNFOGen
	tags []string
}

func (g *tagCapturingNFOGen) ResolveAndGenerate(_ context.Context, _ *models.Movie, _ string, _ nfo.NFONameConfig, _ string, tags []string) (string, error) {
	g.tags = append([]string(nil), tags...)
	return "/library/ABC-123/ABC-123.nfo", nil
}

func runNFOStep(t *testing.T, filenameTags []string, dbTags []string, match models.FileMatchInfo) []string {
	t.Helper()
	gen := &tagCapturingNFOGen{}
	orch := &applyOrchImpl{
		nfoGen:   gen,
		applyCfg: ApplyConfig{FilenameTags: filenameTags},
	}
	if dbTags != nil {
		orch.tagRepo = &stubTagRepo{tags: dbTags}
	}
	state := &applyPipelineState{
		movie:    &models.Movie{ID: "ABC-123", ContentID: "abc00123"},
		finalDir: "/library/ABC-123",
		// Organize renamed the file: the organized name no longer carries the tag.
		organizeResult: &organizer.OrganizeResult{NewPath: "/library/ABC-123/ABC-123.mp4"},
	}
	var steps stepCompletion
	require.NoError(t, orch.stepNFO(t.Context(), ApplyCmd{GenerateNFO: true, Match: match}, state, &steps))
	require.True(t, steps.NFOGenerated)
	return gen.tags
}

func TestStepNFO_AddsFilenameTagFromSourceName(t *testing.T) {
	tags := runNFOStep(t, []string{"LTX"}, nil, models.FileMatchInfo{Name: "ABC-123-LTX.mp4", Path: "/inbox/ABC-123-LTX.mp4"})
	assert.Equal(t, []string{"LTX"}, tags, "the tag comes from the source filename, not the organized one")
}

func TestStepNFO_NoTagForUntaggedFile(t *testing.T) {
	tags := runNFOStep(t, []string{"LTX"}, nil, models.FileMatchInfo{Name: "ABC-123.mp4", Path: "/inbox/ABC-123.mp4"})
	assert.Empty(t, tags)
}

func TestStepNFO_NoTagWhenFeatureOff(t *testing.T) {
	tags := runNFOStep(t, nil, nil, models.FileMatchInfo{Name: "ABC-123-LTX.mp4", Path: "/inbox/ABC-123-LTX.mp4"})
	assert.Empty(t, tags, "filename_tags is opt-in")
}

func TestStepNFO_KeepsDatabaseTagsAndDoesNotDuplicate(t *testing.T) {
	tags := runNFOStep(t, []string{"LTX", "Uncut"}, []string{"JAV", "ltx"}, models.FileMatchInfo{Name: "ABC-123-LTX.mp4", Path: "/inbox/ABC-123-LTX.mp4"})
	assert.Equal(t, []string{"JAV", "ltx"}, tags, "database tags are kept as-is and an equal tag is not added twice (case-insensitive)")

	tags = runNFOStep(t, []string{"LTX"}, []string{"JAV"}, models.FileMatchInfo{Name: "ABC-123-LTX.mp4", Path: "/inbox/ABC-123-LTX.mp4"})
	assert.Equal(t, []string{"JAV", "LTX"}, tags)
}

func TestStepNFO_FallsBackToPathWhenNameMissing(t *testing.T) {
	tags := runNFOStep(t, []string{"LTX"}, nil, models.FileMatchInfo{Path: "/inbox/ABC-123 [LTX].mp4"})
	assert.Equal(t, []string{"LTX"}, tags)
}

func TestStepNFO_FolderNameDoesNotTrigger(t *testing.T) {
	tags := runNFOStep(t, []string{"LTX"}, nil, models.FileMatchInfo{Name: "ABC-123.mp4", Path: "/inbox/LTX/ABC-123.mp4"})
	assert.Empty(t, tags, "only the file's own name counts")
}

func TestAppendMissingTags(t *testing.T) {
	assert.Equal(t, []string{"a", "b", "C"}, appendMissingTags([]string{"a", "b"}, []string{"B", "C", "c"}))
	assert.Equal(t, []string{"x"}, appendMissingTags(nil, []string{"x"}))
	assert.Nil(t, appendMissingTags(nil, nil))
}
