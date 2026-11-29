package r18devdump

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/javinizer/javinizer-go/internal/models"
)

// candidateOnlyDump holds one row reachable only by content_id: no dvd_id and no
// English title, only Japanese text — exactly the shape use_candidate_rows serves.
const candidateOnlyDump = "COPY public.derived_video (content_id, dvd_id, title_en, title_ja, comment_en, comment_ja, runtime_mins, release_date, sample_url, maker_id, label_id, series_id, jacket_full_url, jacket_thumb_url, gallery_full_first, gallery_full_last, gallery_thumb_first, gallery_thumb_last, site_id, service_code) FROM stdin;\n" +
	"lulu00441\t\\N\t\\N\t同居することになった上京デカ尻女友達\t\\N\t日本語の説明\t160\t2026-07-03\t\\N\t40136\t\\N\t\\N\tdigital/video/lulu00441/lulu00441pl\tdigital/video/lulu00441/lulu00441ps\t\\N\t\\N\t\\N\t\\N\t2\tdigital\n" +
	"\\.\n" +
	"COPY public.derived_maker (id, name_en, name_ja) FROM stdin;\n40136\tLUNATICS\tルナティクス\n\\.\n" +
	"COPY public.derived_actress (id, name_romaji, image_url, name_kanji, name_kana) FROM stdin;\n7001\tTest Actress\t\\N\t試験女優\t\\N\n\\.\n" +
	"COPY public.derived_video_actress (content_id, actress_id, ordinality, release_date) FROM stdin;\nlulu00441\t7001\t1\t2026-07-03\n\\.\n"

func openCandidateOnlyStore(t *testing.T) *Store {
	t.Helper()
	path := t.TempDir() + "/r18dev_dump.db"
	_, err := Import(context.Background(), strings.NewReader(candidateOnlyDump), path, ImportOptions{SourceDate: "2026-07-01"})
	require.NoError(t, err)
	store, err := Open(path)
	require.NoError(t, err)
	t.Cleanup(func() { _ = store.Close() })
	return store
}

func TestLookupMovieByContentID_ServesRowWithoutDVDIDOrEnglishTitle(t *testing.T) {
	store := openCandidateOnlyStore(t)

	m, err := store.LookupMovieByContentID(context.Background(), "lulu00441")
	require.NoError(t, err)
	assert.Equal(t, "lulu00441", m.ContentID)
	assert.Empty(t, m.DVDID)
	assert.Empty(t, m.TitleEn)
	assert.Equal(t, "同居することになった上京デカ尻女友達", m.TitleJa)
	assert.Equal(t, "日本語の説明", m.CommentJa)
	assert.Equal(t, 160, m.Runtime)
	require.NotNil(t, m.Maker)
	assert.Equal(t, "LUNATICS", m.Maker.NameEn)
	require.Len(t, m.Actresses, 1)
	assert.Equal(t, "試験女優", m.Actresses[0].NameKanji)
}

// The verified lookup must keep refusing the same row: use_candidate_rows widens
// what the scraper accepts, never what LookupMovie itself vouches for.
func TestLookupMovie_StillRefusesRowWithoutDVDID(t *testing.T) {
	store := openCandidateOnlyStore(t)
	_, err := store.LookupMovie(context.Background(), "LULU-441")
	assert.True(t, errors.Is(err, models.ErrDumpMiss))
}

func TestLookupMovieByContentID_MissAndNilSafety(t *testing.T) {
	store := openCandidateOnlyStore(t)
	_, err := store.LookupMovieByContentID(context.Background(), "nope00001")
	assert.True(t, errors.Is(err, models.ErrDumpMiss))
	_, err = store.LookupMovieByContentID(context.Background(), "")
	assert.True(t, errors.Is(err, models.ErrDumpMiss))

	var nilStore *Store
	_, err = nilStore.LookupMovieByContentID(context.Background(), "lulu00441")
	assert.True(t, errors.Is(err, models.ErrDumpMiss))
	assert.False(t, nilStore.CandidateRowsEnabled())
	nilStore.SetCandidateRows(true) // must not panic
}

func TestCandidateRowsFlag_DefaultsOffAndToggles(t *testing.T) {
	store := openCandidateOnlyStore(t)
	assert.False(t, store.CandidateRowsEnabled(), "opt-in must default to off")
	store.SetCandidateRows(true)
	assert.True(t, store.CandidateRowsEnabled())
	store.SetCandidateRows(false)
	assert.False(t, store.CandidateRowsEnabled())
}
