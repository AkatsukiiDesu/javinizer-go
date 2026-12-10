package workflow

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/afero"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/javinizer/javinizer-go/internal/models"
	"github.com/javinizer/javinizer-go/internal/operationmode"
)

// codex P2 (PRRT_kwDORn9KaM6rLI28): with the primary deferred, multipart
// video siblings defer with it instead of copying multi-gigabyte bytes into
// the staging tree.
func TestPrepareArtifactOrganizeDefersMultipartSiblingCopies(t *testing.T) {
	base, _, source, subtitle, multipart, _, match := pr260FencedFiles(t, "defer-multipart")
	require.NotEmpty(t, multipart, "fixture carries a multipart sibling")
	dest := filepath.Join(filepath.Dir(source), "library")
	cmd := ApplyCmd{
		Movie:            &models.Movie{ContentID: "defer-multipart"},
		PublicationFence: pr260FailureArtifactFencer{},
		Match:            match,
		DestPath:         dest,
		Organize:         OrganizeOptions{MoveFiles: true},
		OperationMode:    operationmode.OperationModeOrganize,
		Download:         true,
	}

	stage, staged, err := (&applyOrchImpl{fs: base, organizer: subtitleStagingOrganizer(base)}).prepareArtifact(context.Background(), cmd)
	require.NoError(t, err)
	require.NotNil(t, stage)
	defer stage.cleanup()

	stagedSidecar := filepath.Join(stage.root, ".source", filepath.Base(subtitle))
	exists, err := afero.Exists(base, stagedSidecar)
	require.NoError(t, err)
	assert.True(t, exists, "the small subtitle sibling still stages")

	stagedPart := filepath.Join(stage.root, ".source", filepath.Base(multipart))
	exists, err = afero.Exists(base, stagedPart)
	require.NoError(t, err)
	assert.False(t, exists, "the multipart video sibling defers with the primary, no staged copy")

	videoSiblings := 0
	for _, sibling := range stage.siblings {
		if !isStagedArtifactVideoExtension(strings.ToLower(filepath.Ext(sibling.sourcePath))) {
			continue
		}
		videoSiblings++
		assert.True(t, sibling.deferred, "video sibling is tracked for direct deferred publication: %s", sibling.sourcePath)
		assert.Empty(t, sibling.stagedPath, "deferred video sibling carries no staged bytes")
		assert.True(t, sibling.identity.known, "admission identity pinned for the deferred sibling")
	}
	assert.Equal(t, 1, videoSiblings, "the multipart sibling is admitted exactly once")
	assert.Equal(t, stage.stagedSource, staged.Match.Path)
}
