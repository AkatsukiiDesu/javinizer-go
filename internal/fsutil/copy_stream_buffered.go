//go:build !linux && !freebsd

package fsutil

// kernelCopyAvailable is false where Go has no in-kernel file-to-file copy
// (Windows, macOS, other BSDs); copyStream then uses a large pooled buffer.
const kernelCopyAvailable = false
