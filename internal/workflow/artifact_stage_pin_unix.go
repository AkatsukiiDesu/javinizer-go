//go:build !windows

package workflow

import (
	"os"

	"github.com/spf13/afero"
)

// pinArtifactStage holds a freshly allocated stage open. Best-effort: cleanup
// opens the directory by name when there is no pin.
func pinArtifactStage(fs afero.Fs, root string) *os.Root {
	if !artifactStageDirectoryIdentity(fs, root).hasDevIno {
		return nil
	}
	pin, err := os.OpenRoot(root)
	if err != nil {
		return nil
	}
	return pin
}
