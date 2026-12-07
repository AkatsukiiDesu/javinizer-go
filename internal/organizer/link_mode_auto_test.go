package organizer

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/javinizer/javinizer-go/internal/models"
	"github.com/javinizer/javinizer-go/internal/operationmode"
	"github.com/spf13/afero"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// failingLinker fails every hard link and otherwise behaves like production.
type failingLinker struct{ OSLinker }

func (failingLinker) hardlink(string, string) error {
	return &os.LinkError{Op: "link", Err: syscall.EXDEV}
}

func linkFixture(t *testing.T, configured LinkMode, l linker) (*Organizer, OrganizeCmd) {
	t.Helper()
	tmpDir := t.TempDir()
	src := filepath.Join(tmpDir, "source", "ipx-535.mp4")
	require.NoError(t, os.MkdirAll(filepath.Dir(src), 0o755))
	require.NoError(t, os.WriteFile(src, []byte("video-bytes"), 0o644))
	require.NoError(t, os.MkdirAll(filepath.Join(tmpDir, "dest"), 0o755))
	cfg := &Config{FolderFormat: "<ID>", FileFormat: "<ID>", RenameFile: true, OperationMode: operationmode.OperationModeOrganize, DefaultLinkMode: configured}
	org := NewOrganizer(afero.NewOsFs(), cfg, nil, nil)
	if l != nil {
		org.linker = l
	}
	return org, OrganizeCmd{
		Match:   models.FileMatchInfo{Path: src, Name: "ipx-535.mp4", Extension: ".mp4", MovieID: "IPX-535"},
		Movie:   createTestMovie(),
		DestDir: filepath.Join(tmpDir, "dest"),
	}
}

func TestConcreteLinkMode(t *testing.T) {
	for _, tc := range []struct {
		name       string
		configured LinkMode
		requested  LinkMode
		move       bool
		operation  operationmode.OperationMode
		want       LinkMode
	}{
		{name: "unset takes configured auto", configured: LinkModeAuto, want: LinkModeHard},
		{name: "unset takes configured soft", configured: LinkModeSoft, want: LinkModeSoft},
		{name: "no configured default copies", want: LinkModeNone},
		{name: "explicit copy beats the default", configured: LinkModeAuto, requested: LinkModeCopy, want: LinkModeNone},
		{name: "explicit soft beats the default", configured: LinkModeAuto, requested: LinkModeSoft, want: LinkModeSoft},
		{name: "move never links", configured: LinkModeHard, move: true, want: LinkModeNone},
		{name: "in-place never takes the default", configured: LinkModeHard, operation: operationmode.OperationModeInPlace, want: LinkModeNone},
	} {
		t.Run(tc.name, func(t *testing.T) {
			org, cmd := linkFixture(t, tc.configured, nil)
			cmd.LinkMode, cmd.MoveFiles, cmd.OperationMode = tc.requested, tc.move, tc.operation
			assert.Equal(t, tc.want, org.ConcreteLinkMode(t.Context(), cmd))
		})
	}
}

func TestConcreteLinkMode_AutoCopiesWhenLinkingFails(t *testing.T) {
	org, cmd := linkFixture(t, LinkModeAuto, failingLinker{})
	assert.Equal(t, LinkModeNone, org.ConcreteLinkMode(t.Context(), cmd))

	result, err := org.Organize(t.Context(), cmd)
	require.NoError(t, err)
	got, err := os.ReadFile(result.NewPath)
	require.NoError(t, err)
	assert.Equal(t, "video-bytes", string(got))
}

func TestConcreteLinkMode_ProbeLeavesNothingBehind(t *testing.T) {
	org, cmd := linkFixture(t, LinkModeAuto, nil)
	require.Equal(t, LinkModeHard, org.ConcreteLinkMode(t.Context(), cmd))
	entries, err := os.ReadDir(cmd.DestDir)
	require.NoError(t, err)
	assert.Empty(t, entries)
}
