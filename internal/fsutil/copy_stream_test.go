package fsutil

import (
	"bytes"
	"io"
	"math/rand"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCopyStream_RoundTripsAcrossBufferBoundaries(t *testing.T) {
	rng := rand.New(rand.NewSource(7))
	for _, size := range []int{0, 1, copyBufferSize - 1, copyBufferSize, copyBufferSize + 1, 3*copyBufferSize + 17} {
		data := make([]byte, size)
		rng.Read(data)

		var out bytes.Buffer
		n, err := copyStream(&out, bytes.NewReader(data))
		require.NoError(t, err)
		assert.EqualValues(t, size, n)
		assert.True(t, bytes.Equal(data, out.Bytes()), "size %d", size)
	}
}

func TestCopyStream_OSFilePair(t *testing.T) {
	dir := t.TempDir()
	data := make([]byte, 2*copyBufferSize+123)
	rand.New(rand.NewSource(3)).Read(data)
	srcPath, dstPath := filepath.Join(dir, "src.bin"), filepath.Join(dir, "dst.bin")
	require.NoError(t, os.WriteFile(srcPath, data, 0o644))

	src, err := os.Open(srcPath)
	require.NoError(t, err)
	defer func() { _ = src.Close() }()
	dst, err := os.Create(dstPath)
	require.NoError(t, err)

	n, err := copyStream(dst, src)
	require.NoError(t, err)
	require.NoError(t, dst.Close())
	assert.EqualValues(t, len(data), n)

	got, err := os.ReadFile(dstPath)
	require.NoError(t, err)
	assert.True(t, bytes.Equal(data, got))
}

type failingWriter struct{ after int }

func (f *failingWriter) Write(p []byte) (int, error) {
	if f.after <= 0 {
		return 0, io.ErrShortWrite
	}
	f.after -= len(p)
	return len(p), nil
}

func TestCopyStream_PropagatesWriteErrors(t *testing.T) {
	_, err := copyStream(&failingWriter{after: 10}, bytes.NewReader(make([]byte, copyBufferSize*2)))
	assert.Error(t, err)
}
