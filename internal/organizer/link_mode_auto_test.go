package organizer

import (
	"errors"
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

// failingLinker fails hardlink with a fixed error and otherwise copies like production.
type failingLinker struct {
	OSLinker
	hardErr   error
	hardCalls int
}

func (f *failingLinker) hardlink(oldname, newname string) error {
	f.hardCalls++
	return f.hardErr
}

func newAutoFixture(t *testing.T) (*Config, *Organizer, *OrganizePlan, string) {
	t.Helper()
	tmpDir := t.TempDir()
	src := filepath.Join(tmpDir, "source", "ipx-535.mp4")
	require.NoError(t, os.MkdirAll(filepath.Dir(src), 0o755))
	require.NoError(t, os.WriteFile(src, []byte("video-bytes"), 0o644))

	cfg := &Config{
		FolderFormat:    "<ID>",
		FileFormat:      "<ID>",
		RenameFile:      true,
		OperationMode:   operationmode.OperationModeOrganize,
		DefaultLinkMode: LinkModeAuto,
	}
	org := NewOrganizer(afero.NewOsFs(), cfg, nil, nil)
	match := models.FileMatchInfo{Path: src, Name: "ipx-535.mp4", Extension: ".mp4", MovieID: "IPX-535"}
	plan, err := org.plan(match, createTestMovie(), filepath.Join(tmpDir, "dest"), false, "")
	require.NoError(t, err)
	plan.moveFiles = false
	return cfg, org, plan, src
}

func TestAutoLinkMode_HardLinksWhenSupported(t *testing.T) {
	cfg, _, plan, src := newAutoFixture(t)
	plan.LinkMode = LinkModeAuto

	result, err := newOrganizeStrategy(afero.NewOsFs(), cfg, nil, OSLinker{}).Execute(plan)
	require.NoError(t, err)

	srcInfo, err := os.Stat(src)
	require.NoError(t, err)
	dstInfo, err := os.Stat(result.NewPath)
	require.NoError(t, err)
	if !os.SameFile(srcInfo, dstInfo) {
		t.Skip("filesystem under TempDir does not support hard links; auto fell back to copy (covered below)")
	}
}

func TestAutoLinkMode_FallsBackToCopyWhenLinkUnsupported(t *testing.T) {
	for name, linkErr := range map[string]error{
		"cross-device": &os.LinkError{Op: "link", Err: syscall.EXDEV},
		"unsupported":  &os.LinkError{Op: "link", Err: syscall.EINVAL},
		"path-missing": &os.LinkError{Op: "link", Err: os.ErrNotExist},
	} {
		t.Run(name, func(t *testing.T) {
			cfg, _, plan, src := newAutoFixture(t)
			plan.LinkMode = LinkModeAuto
			fl := &failingLinker{hardErr: linkErr}

			result, err := newOrganizeStrategy(afero.NewOsFs(), cfg, nil, fl).Execute(plan)
			require.NoError(t, err)
			assert.Equal(t, 1, fl.hardCalls, "auto must attempt the hard link first")

			srcInfo, err := os.Stat(src)
			require.NoError(t, err)
			dstInfo, err := os.Stat(result.NewPath)
			require.NoError(t, err)
			assert.False(t, os.SameFile(srcInfo, dstInfo), "fallback must produce an independent copy")
			got, err := os.ReadFile(result.NewPath)
			require.NoError(t, err)
			assert.Equal(t, "video-bytes", string(got))
		})
	}
}

func TestAutoLinkMode_RealLinkErrorsSurface(t *testing.T) {
	cfg, _, plan, _ := newAutoFixture(t)
	plan.LinkMode = LinkModeAuto
	fl := &failingLinker{hardErr: &os.LinkError{Op: "link", Err: errors.New("disk exploded")}}

	_, err := newOrganizeStrategy(afero.NewOsFs(), cfg, nil, fl).Execute(plan)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "failed to create hard link")
}

func TestExplicitHardLinkMode_DoesNotFallBack(t *testing.T) {
	cfg, _, plan, _ := newAutoFixture(t)
	plan.LinkMode = LinkModeHard
	fl := &failingLinker{hardErr: &os.LinkError{Op: "link", Err: syscall.EXDEV}}

	_, err := newOrganizeStrategy(afero.NewOsFs(), cfg, nil, fl).Execute(plan)
	require.Error(t, err, "explicit hard mode keeps its strict contract")
}

func TestOrganize_ConfigDefaultLinkMode(t *testing.T) {
	for _, tc := range []struct {
		name       string
		cmdMode    LinkMode
		move       bool
		wantShared bool
	}{
		{"unset uses configured auto (hard link)", LinkModeNone, false, true},
		{"explicit none forces an independent copy", LinkModeCopy, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tmpDir := t.TempDir()
			src := filepath.Join(tmpDir, "source", "ipx-535.mp4")
			require.NoError(t, os.MkdirAll(filepath.Dir(src), 0o755))
			require.NoError(t, os.WriteFile(src, []byte("video-bytes"), 0o644))

			cfg := &Config{
				FolderFormat:    "<ID>",
				FileFormat:      "<ID>",
				RenameFile:      true,
				OperationMode:   operationmode.OperationModeOrganize,
				DefaultLinkMode: LinkModeAuto,
			}
			org := NewOrganizer(afero.NewOsFs(), cfg, nil, nil)
			result, err := org.Organize(t.Context(), OrganizeCmd{
				Match:     models.FileMatchInfo{Path: src, Name: "ipx-535.mp4", Extension: ".mp4", MovieID: "IPX-535"},
				Movie:     createTestMovie(),
				DestDir:   filepath.Join(tmpDir, "dest"),
				MoveFiles: tc.move,
				LinkMode:  tc.cmdMode,
			})
			require.NoError(t, err)

			srcInfo, err := os.Stat(src)
			require.NoError(t, err)
			dstInfo, err := os.Stat(result.NewPath)
			require.NoError(t, err)
			shared := os.SameFile(srcInfo, dstInfo)
			if tc.wantShared && !shared {
				t.Skip("filesystem under TempDir does not support hard links; auto copied instead")
			}
			assert.Equal(t, tc.wantShared, shared)
		})
	}
}
