package scrape

import (
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/javinizer/javinizer-go/internal/aggregator"
	"github.com/javinizer/javinizer-go/internal/config"
	"github.com/javinizer/javinizer-go/internal/models"
)

// A scraper set to English returns the Japanese title when it has no English
// one, and the aggregator stores that title in the English record. It must
// still be translated.
func TestTranslate_AggregatedFallbackTitle(t *testing.T) {
	for _, tt := range []struct {
		name, title, want string
		wantCalls         int32
	}{
		{"no English title", "元の題名", "Translated", 1},
		{"official English title", "Official Title", "Official Title", 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var calls atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				calls.Add(1)
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"<<<JZ_0>>>\nTranslated"}}]}`))
			}))
			defer server.Close()

			agg := aggregator.New(&aggregator.Config{Metadata: &aggregator.MetadataConfig{}, ScrapersPriority: []string{"r18dev"}}, nil, nil, nil)
			movie, _, err := agg.Aggregate([]*models.ScraperResult{{
				Source: "r18dev", Language: "en", ID: "ABC-123",
				Title: tt.title, OriginalTitle: "元の題名", Maker: "Maker",
				Translations: []models.MovieTranslation{
					{Language: "en", Maker: "Maker", OriginalTitle: "元の題名", SourceName: "r18dev"},
					{Language: "ja", Title: "元の題名", SourceName: "r18dev"},
				},
			}})
			require.NoError(t, err)

			cfg := config.DefaultConfig(nil, nil).Metadata.Translation
			cfg.Enabled, cfg.Provider = true, "openai-compatible"
			cfg.SourceLanguage, cfg.TargetLanguage = "ja", "en"
			cfg.Fields = config.TranslationFieldsConfig{Title: true}
			cfg.OpenAICompatible.BaseURL, cfg.OpenAICompatible.Model = server.URL, "m"

			warning, _, _, _ := NewTranslatorFromApp(&cfg).Translate(t.Context(), movie)
			assert.Empty(t, warning)
			assert.Equal(t, tt.want, movie.Title)
			assert.Equal(t, tt.wantCalls, calls.Load())
		})
	}
}
