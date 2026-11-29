//go:build !windows

package organizer

import (
	"errors"
	"syscall"
)

// isCrossVolumeLinkError reports whether a hard link failed because source and
// destination are on different filesystems.
func isCrossVolumeLinkError(err error) bool {
	return errors.Is(err, syscall.EXDEV)
}

// isHardlinkFallbackError reports whether a failed hard link means "this
// destination cannot hold a hard link of the source" — as opposed to a real
// problem with the paths themselves — so link mode "auto" should fall back to
// a byte copy. Covers cross-device links, filesystems without hard-link
// support (FAT/exFAT, many SMB/NFS/FUSE mounts report EPERM/ENOTSUP/ENOSYS/
// EOPNOTSUPP/EINVAL) and the per-inode link-count ceiling (EMLINK).
func isHardlinkFallbackError(err error) bool {
	if err == nil {
		return false
	}
	for _, target := range []error{
		syscall.EXDEV,
		syscall.EPERM,
		syscall.ENOTSUP,
		syscall.EOPNOTSUPP,
		syscall.ENOSYS,
		syscall.EMLINK,
		syscall.EINVAL,
	} {
		if errors.Is(err, target) {
			return true
		}
	}
	return false
}
