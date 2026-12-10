package workflow

import (
	"os"

	"github.com/spf13/afero"
)

// An open directory handle blocks rename and removal on Windows, and NTFS file
// IDs survive renames, so stages are not held open here.
func pinArtifactStage(afero.Fs, string) *os.Root { return nil }
