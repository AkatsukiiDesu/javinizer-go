//go:build windows

package organizer

import (
	"errors"
	"syscall"

	"golang.org/x/sys/windows"
)

// isCrossVolumeLinkError reports whether a hard link failed because source and
// destination are on different volumes.
func isCrossVolumeLinkError(err error) bool {
	return errors.Is(err, syscall.EXDEV) || errors.Is(err, windows.ERROR_NOT_SAME_DEVICE)
}

// isHardlinkFallbackError reports whether a failed hard link means "this
// destination cannot hold a hard link of the source" so link mode "auto"
// should fall back to a byte copy: a different volume, a filesystem without
// hard-link support (FAT/exFAT report ERROR_INVALID_FUNCTION, some network
// shares ERROR_NOT_SUPPORTED) or the per-file link-count ceiling.
func isHardlinkFallbackError(err error) bool {
	if err == nil {
		return false
	}
	for _, target := range []error{
		syscall.EXDEV,
		syscall.EINVAL,
		windows.ERROR_NOT_SAME_DEVICE,
		windows.ERROR_INVALID_FUNCTION,
		windows.ERROR_NOT_SUPPORTED,
		windows.ERROR_TOO_MANY_LINKS,
	} {
		if errors.Is(err, target) {
			return true
		}
	}
	return false
}
