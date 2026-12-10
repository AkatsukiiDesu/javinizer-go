package workflow

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/spf13/afero"
)

func (s *artifactStage) releasePin() {
	if s.pin != nil {
		_ = s.pin.Close()
		s.pin = nil
	}
}

// Seam: deletion through the directory handle bypasses the caller's filesystem.
var removeArtifactStagePinned = (*os.Root).RemoveAll

// removeOwnedArtifactStage removes the stage this process created, under its
// own name, retrying like removeArtifactTreeWithRetry.
//
// Where the inode derives from the path, a directory swapped in at the same name
// passes the identity check. Contents are therefore deleted through the handle
// held since allocation, which follows the original directory, and the name is
// only ever removed non-recursively: a swapped-in tree survives.
func removeOwnedArtifactStage(fs afero.Fs, path string, pin *os.Root, identity artifactStageDirIdentity) error {
	var err error
	delay := 50 * time.Millisecond
	for attempt := 0; attempt < artifactRemoveAttempts; attempt++ {
		if err = removeOwnedArtifactStageOnce(fs, path, pin, identity); err == nil || os.IsNotExist(err) {
			return nil
		}
		if attempt+1 < artifactRemoveAttempts {
			artifactSweepSleep(delay)
			delay *= 2
		}
	}
	return err
}

func removeOwnedArtifactStageOnce(fs afero.Fs, path string, pin *os.Root, identity artifactStageDirIdentity) error {
	// The manifest goes last: a partial failure keeps the ownership evidence.
	if err := removeArtifactStageContents(fs, path, pin, identity); err != nil {
		return err
	}
	if !artifactStageDirMatches(fs, path, identity) {
		return fmt.Errorf("staging root identity changed before removal %s", path)
	}
	return fs.Remove(path)
}

func removeArtifactStageContents(fs afero.Fs, path string, pin *os.Root, identity artifactStageDirIdentity) error {
	info, err := lstatArtifactStageDir(fs, path)
	if err != nil {
		return err
	}
	if !identity.matches(fs, path, info) {
		return fmt.Errorf("staging root identity changed before removal %s", path)
	}
	// Without a native identity (in-memory filesystems) there is no handle to
	// bind to. A handle opened here is closed before the caller removes the
	// name, which Windows requires.
	if pin == nil && identity.hasDevIno {
		if pin, err = os.OpenRoot(path); err != nil {
			return err
		}
		defer func() { _ = pin.Close() }()
		if !artifactStageDirMatches(fs, path, identity) {
			return fmt.Errorf("staging root identity changed while opening %s", path)
		}
	}
	var names []string
	remove := func(name string) error { return fs.RemoveAll(filepath.Join(path, name)) }
	if pin != nil {
		directory, err := pin.Open(".")
		if err != nil {
			return err
		}
		names, err = directory.Readdirnames(-1)
		_ = directory.Close()
		if err != nil {
			return err
		}
		remove = func(name string) error { return removeArtifactStagePinned(pin, name) }
	} else {
		entries, err := afero.ReadDir(fs, path)
		if err != nil {
			return err
		}
		for _, entry := range entries {
			names = append(names, entry.Name())
		}
	}
	// A listing read by name must still describe the admitted directory.
	if !artifactStageDirMatches(fs, path, identity) {
		return fmt.Errorf("staging root identity changed while listing %s", path)
	}
	hasManifest := false
	for _, name := range names {
		if name == artifactStageManifestName {
			hasManifest = true
			continue
		}
		if err := remove(name); err != nil {
			return err
		}
	}
	if hasManifest {
		return remove(artifactStageManifestName)
	}
	return nil
}
