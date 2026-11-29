package dmm

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/go-resty/resty/v2"
	"github.com/javinizer/javinizer-go/internal/mocks"
	"github.com/javinizer/javinizer-go/internal/models"
	"github.com/javinizer/javinizer-go/internal/ratelimit"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

// fakeDump implements models.R18DevDumpLookup; only LookupByDVDID is exercised.
type fakeDump struct {
	cid string
	err error
	n   atomic.Int32
}

func (f *fakeDump) LookupByDVDID(context.Context, string) (string, error) {
	f.n.Add(1)
	return f.cid, f.err
}
func (*fakeDump) LookupByContentID(context.Context, string) (string, error) {
	return "", models.ErrDumpMiss
}
func (*fakeDump) MatchByDisplayID(context.Context, string) ([]models.DumpMatch, error) {
	return nil, models.ErrDumpMiss
}
func (*fakeDump) LookupMovie(context.Context, string) (*models.DumpMovie, error) {
	return nil, models.ErrDumpMiss
}
func (*fakeDump) LookupMovieByContentID(context.Context, string) (*models.DumpMovie, error) {
	return nil, models.ErrDumpMiss
}
func (*fakeDump) Stats(context.Context) (models.DumpStats, error) { return models.DumpStats{}, nil }

type countingTransport struct {
	hits atomic.Int32
	body string
}

func (c *countingTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	c.hits.Add(1)
	return &http.Response{
		StatusCode: 200,
		Header:     http.Header{"Content-Type": []string{"text/html"}},
		Body:       io.NopCloser(strings.NewReader(c.body)),
		Request:    r,
	}, nil
}

func newResolveFixture(t *testing.T, dump models.R18DevDumpLookup) (*scraper, *countingTransport) {
	t.Helper()
	repo := mocks.NewMockContentIDMappingRepositoryInterface(t)
	repo.EXPECT().FindBySearchID(mock.Anything, mock.Anything).Return(nil, errors.New("not found")).Maybe()
	repo.EXPECT().Create(mock.Anything, mock.Anything).Return(nil).Maybe()

	tr := &countingTransport{body: "<html><body>no results</body></html>"}
	client := resty.New().SetTransport(tr)
	return &scraper{
		settings:      models.ScraperSettings{Enabled: true},
		contentIDRepo: repo,
		dumpLookup:    dump,
		rateLimiter:   ratelimit.NewLimiter(0),
		client:        client,
	}, tr
}

func TestResolveContentID_UsesDumpBeforeSearch(t *testing.T) {
	dump := &fakeDump{cid: "118ipx00535"}
	s, tr := newResolveFixture(t, dump)

	cid, err := s.resolveContentIDCtx(context.Background(), "IPX-535")
	require.NoError(t, err)
	assert.Equal(t, "118ipx00535", cid)
	assert.Zero(t, tr.hits.Load(), "a dump hit must not touch DMM search")
	assert.EqualValues(t, 1, dump.n.Load())
}

func TestResolveContentID_DumpMissFallsBackToSearch(t *testing.T) {
	s, tr := newResolveFixture(t, &fakeDump{err: models.ErrDumpMiss})

	_, err := s.resolveContentIDCtx(context.Background(), "ZZZ-999")
	require.Error(t, err)
	assert.Positive(t, tr.hits.Load(), "a dump miss must fall through to the DMM search")
}

func TestResolveContentID_DumpErrorFallsBackToSearch(t *testing.T) {
	s, tr := newResolveFixture(t, &fakeDump{err: errors.New("corrupt sidecar")})

	_, err := s.resolveContentIDCtx(context.Background(), "ZZZ-999")
	require.Error(t, err)
	assert.Positive(t, tr.hits.Load(), "a degraded dump must not block resolution")
}

func TestResolveContentID_CancelledDumpLookupStops(t *testing.T) {
	s, tr := newResolveFixture(t, &fakeDump{err: context.Canceled})

	_, err := s.resolveContentIDCtx(context.Background(), "ZZZ-999")
	require.ErrorIs(t, err, context.Canceled)
	assert.Zero(t, tr.hits.Load())
}
