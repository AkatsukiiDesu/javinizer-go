package r18devdump

import (
	"context"
	"database/sql"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The single joined query must return exactly what the per-entity lookups do,
// including for dangling and unset ids.
func TestLookupJoined_ParityWithSequentialLookups(t *testing.T) {
	store, err := Open(importFullDump(t))
	require.NoError(t, err)
	defer func() { _ = store.Close() }()
	ctx := context.Background()

	ns := func(v string) sql.NullString { return sql.NullString{String: v, Valid: v != ""} }
	cases := []struct {
		name                  string
		contentID             string
		maker, label, series  sql.NullString
	}{
		{"all present", "118abw00013", ns("40136"), ns("2062442"), ns("4012940")},
		{"dangling ids", "118abw00013", ns("999"), ns("998"), ns("997")},
		{"unset ids", "118abw00013", sql.NullString{}, sql.NullString{}, sql.NullString{}},
		{"empty-string ids", "118abw00013", sql.NullString{String: "", Valid: true}, sql.NullString{String: "", Valid: true}, sql.NullString{String: "", Valid: true}},
		{"no director or trailer rows", "nonexistent", ns("40136"), sql.NullString{}, sql.NullString{}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := store.lookupJoined(ctx, tc.contentID, tc.maker, tc.label, tc.series)
			require.NoError(t, err)

			wantMaker, err := store.lookupNamedEntity(ctx, "makers", tc.maker)
			require.NoError(t, err)
			wantLabel, err := store.lookupNamedEntity(ctx, "labels", tc.label)
			require.NoError(t, err)
			wantSeries, err := store.lookupNamedEntity(ctx, "series", tc.series)
			require.NoError(t, err)
			wantDirector, err := store.lookupDirector(ctx, tc.contentID)
			require.NoError(t, err)
			wantTrailer, err := store.lookupTrailer(ctx, tc.contentID)
			require.NoError(t, err)

			assert.Equal(t, wantMaker, got.maker)
			assert.Equal(t, wantLabel, got.label)
			assert.Equal(t, wantSeries, got.series)
			assert.Equal(t, wantDirector, got.director)
			assert.Equal(t, wantTrailer, got.trailer)
		})
	}
}
