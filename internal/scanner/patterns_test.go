package scanner

import (
	"context"
	"math/rand"
	"os"
	"path/filepath"
	"sort"
	"testing"

	"github.com/spf13/afero"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The compiled matcher must agree with filepath.Match for every pattern shape,
// including malformed globs (which never match).
func TestNameMatcher_AgreesWithFilepathMatch(t *testing.T) {
	patterns := []string{
		"*-trailer*", "*-sample*", "@eaDir", "#recycle", ".Trash-*", "*.part", "lost+found",
		"**x", "*", "a?c", "[abc]*", "[", "*[", `\*`, "pre*", "*suf", "exact", "*mid*dle*", "",
	}
	rng := rand.New(rand.NewSource(1))
	alphabet := []string{"a", "b", "c", "x", "-", ".", "trailer", "sample", "@eaDir", "#recycle", ".Trash-1000", "part", "pre", "suf", "mid", "dle", "exact", "lost+found", "[", "*", "?"}
	names := []string{"", "x", "abc", "IPX-535.mp4", "IPX-535-trailer.mp4", "movie-sample.mkv", "@eaDir", "#recycle", ".Trash-1000", "a.part", "lost+found", "exact", "prefix", "mysuf"}
	for i := 0; i < 3000; i++ {
		n := rng.Intn(5)
		name := ""
		for j := 0; j < n; j++ {
			name += alphabet[rng.Intn(len(alphabet))]
		}
		names = append(names, name)
	}

	for _, p := range patterns {
		m := newNameMatcher([]string{p})
		for _, name := range names {
			want := false
			if p != "" {
				ok, err := filepath.Match(p, name)
				want = err == nil && ok
			}
			require.Equal(t, want, m.matches(name), "pattern %q vs name %q", p, name)
		}
	}
}

func TestNameMatcher_EmptyAndNil(t *testing.T) {
	var nilM *nameMatcher
	assert.False(t, nilM.matches("anything"))
	assert.False(t, newNameMatcher(nil).matches("anything"))
}

func scanNames(t *testing.T, cfg *Config, root string) []string {
	t.Helper()
	res, err := NewScanner(afero.NewOsFs(), cfg).ScanWithLimits(context.Background(), root, 0)
	require.NoError(t, err)
	var out []string
	for _, f := range res.Files {
		rel, _ := filepath.Rel(root, f.Path)
		out = append(out, filepath.ToSlash(rel))
	}
	sort.Strings(out)
	return out
}

func TestScan_ExcludeDirsPrunesWholeTrees(t *testing.T) {
	root := t.TempDir()
	for _, p := range []string{
		"keep/a.mp4",
		"@eaDir/a.mp4/SYNOFILE_THUMB.mp4",
		"nested/@eaDir/b.mp4",
		"#recycle/old/c.mp4",
		"nested/deep/d.mp4",
		".Trash-1000/files/e.mp4",
	} {
		full := filepath.Join(root, filepath.FromSlash(p))
		require.NoError(t, os.MkdirAll(filepath.Dir(full), 0o755))
		require.NoError(t, os.WriteFile(full, []byte("x"), 0o644))
	}

	base := &Config{Extensions: []string{".mp4"}}
	assert.Len(t, scanNames(t, base, root), 6, "without exclude_dirs every video is found")

	pruned := &Config{Extensions: []string{".mp4"}, ExcludeDirs: []string{"@eaDir", "#recycle", ".Trash-*"}}
	assert.Equal(t, []string{"keep/a.mp4", "nested/deep/d.mp4"}, scanNames(t, pruned, root))
}

func TestScan_ExcludeDirsNeverPrunesTheRoot(t *testing.T) {
	root := filepath.Join(t.TempDir(), "extrafanart")
	require.NoError(t, os.MkdirAll(root, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(root, "a.mp4"), []byte("x"), 0o644))

	cfg := &Config{Extensions: []string{".mp4"}, ExcludeDirs: []string{"extrafanart"}}
	assert.Equal(t, []string{"a.mp4"}, scanNames(t, cfg, root), "a root the user explicitly chose is always scanned")
}

func TestScan_CountsUnchangedByStatElision(t *testing.T) {
	root := t.TempDir()
	files := map[string]int{"a.mp4": 10, "a-trailer.mp4": 10, "b.txt": 10, "c.mp4": 3 * 1024 * 1024}
	for name, size := range files {
		require.NoError(t, os.WriteFile(filepath.Join(root, name), make([]byte, size), 0o644))
	}
	cfg := &Config{Extensions: []string{".mp4"}, ExcludePatterns: []string{"*-trailer*"}, MinSizeMB: 1}
	res, err := NewScanner(afero.NewOsFs(), cfg).ScanWithLimits(context.Background(), root, 0)
	require.NoError(t, err)

	require.Len(t, res.Files, 1)
	assert.Equal(t, "c.mp4", res.Files[0].Name)
	assert.EqualValues(t, 3*1024*1024, res.Files[0].Size)
	assert.False(t, res.Files[0].ModTime.IsZero())
	assert.Equal(t, 4, res.TotalScanned)
	assert.Equal(t, 3, res.SkippedCount, "wrong extension, excluded pattern and undersized all count as skipped")
	assert.Empty(t, res.Errors)
}
