//go:build linux || freebsd

package fsutil

// kernelCopyAvailable: Go's os.File.ReadFrom/WriteTo use copy_file_range (and
// sendfile/reflink where the filesystem supports it) on this platform, so plain
// io.Copy between two *os.File values never touches user space.
const kernelCopyAvailable = true
