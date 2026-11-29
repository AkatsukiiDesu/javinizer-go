package r18dev

import (
	"context"
	"errors"
	"testing"

	"github.com/javinizer/javinizer-go/internal/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// optInDump layers the optional use_candidate_rows capability on the shared stub.
type optInDump struct {
	*stubDumpLookup
	enabled bool
	rows    map[string]*models.DumpMovie
	rowErr  error
	loads   []string
}

func (o *optInDump) CandidateRowsEnabled() bool { return o.enabled }

func (o *optInDump) LookupMovieByContentID(_ context.Context, cid string) (*models.DumpMovie, error) {
	o.loads = append(o.loads, cid)
	if o.rowErr != nil {
		return nil, o.rowErr
	}
	if m, ok := o.rows[cid]; ok {
		return m, nil
	}
	return nil, models.ErrDumpMiss
}

func newOptInScraper(t *testing.T, dump models.R18DevDumpLookup) (*scraper, *candidateAPITransport) {
	t.Helper()
	cfg := createTestSettings(true)
	cfg.Enabled = true
	cfg.RetryCount = 0
	s := newScraper(&cfg, testGlobalProxy, testGlobalFlareSolverr, dump)
	s.client.SetRetryCount(0)
	tr := &candidateAPITransport{body: candidateCombinedJSON}
	s.client.SetTransport(tr)
	return s, tr
}

func japaneseOnlyRow(cid string) *models.DumpMovie {
	return &models.DumpMovie{
		ContentID: cid,
		TitleJa:   "同居することになった上京デカ尻女友達",
		CommentJa: "日本語の説明",
		Runtime:   160,
	}
}

func candidateStub(cids ...string) *stubDumpLookup {
	matches := make([]models.DumpMatch, 0, len(cids))
	for _, c := range cids {
		matches = append(matches, models.DumpMatch{ContentID: c, ServiceCode: "digital"})
	}
	return &stubDumpLookup{matches: matches}
}

func TestUseCandidateRows_EnabledServesRowWithZeroHTTP(t *testing.T) {
	dump := &optInDump{stubDumpLookup: candidateStub("lulu00441"), enabled: true,
		rows: map[string]*models.DumpMovie{"lulu00441": japaneseOnlyRow("lulu00441")}}
	s, tr := newOptInScraper(t, dump)

	result, err := s.Search(context.Background(), "LULU-441")
	require.NoError(t, err)
	require.NotNil(t, result)
	assert.Zero(t, tr.count(), "an opted-in dump row must not trigger any r18.dev request")
	assert.Equal(t, "lulu00441", result.ContentID)
	assert.Equal(t, "r18dev", result.Source)
	assert.Equal(t, "同居することになった上京デカ尻女友達", result.OriginalTitle)
	assert.Equal(t, 160, result.Runtime)
}

func TestUseCandidateRows_DisabledKeepsVerifiedHTTPPath(t *testing.T) {
	dump := &optInDump{stubDumpLookup: candidateStub("lulu00441"), enabled: false,
		rows: map[string]*models.DumpMovie{"lulu00441": japaneseOnlyRow("lulu00441")}}
	s, tr := newOptInScraper(t, dump)

	result, err := s.Search(context.Background(), "LULU-441")
	require.NoError(t, err)
	assert.Equal(t, 1, tr.count(), "without the opt-in the candidate is still verified over HTTP")
	assert.Equal(t, "I Ended Up Living With My Big-assed Female Friend", result.Title)
	assert.Empty(t, dump.loads, "no dump row may be loaded while the option is off")
}

func TestUseCandidateRows_PlainLookupWithoutCapabilityIsUnchanged(t *testing.T) {
	s, tr := newOptInScraper(t, candidateStub("lulu00441"))

	_, err := s.Search(context.Background(), "LULU-441")
	require.NoError(t, err)
	assert.Equal(t, 1, tr.count(), "a lookup lacking the capability behaves exactly as before")
}

func TestUseCandidateRows_FirstMissingRowFallsThroughToNext(t *testing.T) {
	dump := &optInDump{stubDumpLookup: candidateStub("lulu00441", "lulu441"), enabled: true,
		rows: map[string]*models.DumpMovie{"lulu441": japaneseOnlyRow("lulu441")}}
	s, tr := newOptInScraper(t, dump)

	result, err := s.Search(context.Background(), "LULU-441")
	require.NoError(t, err)
	assert.Zero(t, tr.count())
	assert.Equal(t, "lulu441", result.ContentID)
	assert.Equal(t, []string{"lulu00441", "lulu441"}, dump.loads, "candidates are tried in canonical order")
}

func TestUseCandidateRows_NoRowsFallsBackToHTTP(t *testing.T) {
	dump := &optInDump{stubDumpLookup: candidateStub("lulu00441"), enabled: true}
	s, tr := newOptInScraper(t, dump)

	result, err := s.Search(context.Background(), "LULU-441")
	require.NoError(t, err)
	assert.Equal(t, 1, tr.count(), "candidates absent from the dump are fetched exactly as before")
	assert.Equal(t, "lulu00441", result.ContentID)
}

func TestUseCandidateRows_DatabaseErrorFallsBackToHTTP(t *testing.T) {
	dump := &optInDump{stubDumpLookup: candidateStub("lulu00441"), enabled: true, rowErr: errors.New("disk I/O error")}
	s, tr := newOptInScraper(t, dump)

	result, err := s.Search(context.Background(), "LULU-441")
	require.NoError(t, err, "a degraded dump must never block resolution")
	assert.Equal(t, 1, tr.count())
	assert.Equal(t, "lulu00441", result.ContentID)
}
