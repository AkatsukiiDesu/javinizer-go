package fsutil

import (
	"io"
	"sync"
)

// copyBufferSize is the staging buffer for platforms without an in-kernel copy.
// The stdlib default (32 KiB) means one read+write syscall pair per 32 KiB —
// 32,768 pairs for a 1 GiB video, each a network round-trip on SMB/NFS. 1 MiB
// cuts that 32x and is large enough to keep an HDD streaming sequentially.
const copyBufferSize = 1 << 20

var copyBufferPool = sync.Pool{
	New: func() any {
		b := make([]byte, copyBufferSize)
		return &b
	},
}

// readerOnly / writerOnly hide the optional io.WriterTo / io.ReaderFrom methods
// of *os.File so io.CopyBuffer actually uses the supplied buffer. Without the
// wrappers, os.File.ReadFrom falls back to a private 32 KiB io.Copy on
// platforms with no kernel fast path, silently discarding the larger buffer.
type readerOnly struct{ io.Reader }
type writerOnly struct{ io.Writer }

// copyStream copies src into dst for the staged copy lanes. Where the platform
// has an in-kernel file copy (copy_file_range/sendfile/reflink on Linux and
// FreeBSD — see kernelCopyAvailable) it defers to io.Copy so *os.File pairs
// keep that zero-copy path; elsewhere it streams through a pooled 1 MiB buffer.
func copyStream(dst io.Writer, src io.Reader) (int64, error) {
	if kernelCopyAvailable {
		return io.Copy(dst, src)
	}
	bp := copyBufferPool.Get().(*[]byte)
	defer copyBufferPool.Put(bp)
	return io.CopyBuffer(writerOnly{dst}, readerOnly{src}, *bp)
}
