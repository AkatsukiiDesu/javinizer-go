//go:build !windows

package workflow

import (
	"os"
	"path/filepath"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/spf13/afero"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// renameUnstableFS models a filesystem that derives a directory's inode number
// from its path, so a rename mints a new inode for the same object. mergerfs
// does this with the default inodecalc=hybrid-hash whenever the tree is
// reached through a container bind mount.
type renameUnstableFS struct {
	afero.Fs
	mu       sync.Mutex
	saved    map[string]uint64
	known    map[string]bool
	sequence uint64
}

func newRenameUnstableFS(base afero.Fs) *renameUnstableFS {
	return &renameUnstableFS{Fs: base, saved: map[string]uint64{}, known: map[string]bool{}}
}

func (f *renameUnstableFS) identity(name string) (os.FileInfo, error) {
	info, err := f.Fs.Stat(name)
	if err != nil {
		return nil, err
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return info, nil
	}
	key := filepath.Clean(name)
	clone := *stat
	f.mu.Lock()
	f.known[key] = true
	if ino, minted := f.saved[key]; minted {
		clone.Ino = ino
	}
	f.mu.Unlock()
	return sysStatInfo{info, &clone}, nil
}

func (f *renameUnstableFS) Stat(name string) (os.FileInfo, error) { return f.identity(name) }

func (f *renameUnstableFS) LstatIfPossible(name string) (os.FileInfo, bool, error) {
	info, err := f.identity(name)
	return info, true, err
}

func (f *renameUnstableFS) Rename(oldname, newname string) error {
	if err := f.Fs.Rename(oldname, newname); err != nil {
		return err
	}
	key := filepath.Clean(newname)
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.known[key] {
		return nil
	}
	f.sequence++
	f.saved[key] = 1_000_000_000 + f.sequence
	f.known[key] = true
	return nil
}

func TestArtifactStageCleanupRemovesTreeWhenRenameWouldChangeIdentity(t *testing.T) {
	parent := t.TempDir()
	fs := newRenameUnstableFS(afero.NewOsFs())
	root := seedStagingRoot(t, fs, parent, nil)
	stage := &artifactStage{fs: fs, root: root, finalRoot: filepath.Join(parent, "MIDV-516")}

	stage.cleanup()

	entries, err := afero.ReadDir(fs, parent)
	require.NoError(t, err)
	assert.Empty(t, entries, "neither tree nor sidecar remains")
}

// With a path-derived inode, a directory swapped in at the stage's name passes
// every metadata check. Deleting through the handle held since allocation, and
// removing the name non-recursively, must still leave that directory alone.
func TestArtifactStageCleanupSparesTreeSwappedInUnderSameIdentity(t *testing.T) {
	parent := t.TempDir()
	base := afero.NewOsFs()
	root := seedStagingRoot(t, base, parent, nil)
	info, err := base.Stat(root)
	require.NoError(t, err)
	manifest, err := afero.ReadFile(base, filepath.Join(root, artifactStageManifestName))
	require.NoError(t, err)
	stage := &artifactStage{fs: &pathInodeFS{Fs: base, path: root, info: info}, root: root, pin: pinArtifactStage(base, root)}
	require.NotNil(t, stage.pin)

	aside := root + ".aside"
	require.NoError(t, os.Rename(root, aside))
	require.NoError(t, os.Mkdir(root, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(root, "foreign.bin"), []byte("foreign"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(root, artifactStageManifestName), manifest, 0o600))
	sleep := artifactSweepSleep
	t.Cleanup(func() { artifactSweepSleep = sleep })
	artifactSweepSleep = func(time.Duration) {}

	stage.cleanup()

	assert.FileExists(t, filepath.Join(root, "foreign.bin"))
	assert.NoFileExists(t, filepath.Join(aside, ".source", "MIRD-281.mp4"), "the held directory is the one emptied")
}

// pathInodeFS reports the original directory's metadata for whatever stands at
// its name.
type pathInodeFS struct {
	afero.Fs
	path string
	info os.FileInfo
}

func (f *pathInodeFS) LstatIfPossible(name string) (os.FileInfo, bool, error) {
	if name == f.path {
		return f.info, true, nil
	}
	info, err := f.Fs.Stat(name)
	return info, true, err
}
