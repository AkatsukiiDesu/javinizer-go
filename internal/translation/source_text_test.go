package translation

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/javinizer/javinizer-go/internal/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func init() { transientBackoff = time.Millisecond }

type recordingProvider struct {
	calls [][]string
	reply func(text string) string
}

func (*recordingProvider) Name() string { return "openai" }

func (p *recordingProvider) Translate(_ context.Context, _, _ string, texts []string) (*translationResult, error) {
	p.calls = append(p.calls, append([]string(nil), texts...))
	out := make([]string, len(texts))
	for i, text := range texts {
		out[i] = "EN:" + text
		if p.reply != nil {
			out[i] = p.reply(text)
		}
	}
	return &translationResult{Texts: out}, nil
}

func newRecordingService(p *recordingProvider, fields func(*Config)) *Service {
	cfg := Config{Enabled: true, Provider: "openai", SourceLanguage: "ja", TargetLanguage: "EN", ApplyToPrimary: true}
	fields(&cfg)
	return New(cfg, p)
}

func titleOnly(c *Config) { c.Fields.Title = true }

func TestTranslateMovie_RetranslatesFromOriginal(t *testing.T) {
	machine := models.MovieTranslation{Language: "en", Title: "Old English", SourceName: "translation:openai", SettingsHash: "old"}
	tests := []struct {
		name  string
		movie models.Movie
		want  [][]string
	}{
		{
			name: "source-language record",
			movie: models.Movie{Title: "Old English", Translations: []models.MovieTranslation{
				machine, {Language: "ja", Title: "元の題名", SourceName: "r18dev"},
			}},
			want: [][]string{{"元の題名"}},
		},
		{
			name:  "original title when there is no source record",
			movie: models.Movie{Title: "Old English", OriginalTitle: "元の題名", Translations: []models.MovieTranslation{machine}},
			want:  [][]string{{"元の題名"}},
		},
		{
			name:  "no original left: the translation is kept, not translated again",
			movie: models.Movie{Title: "Old English", Translations: []models.MovieTranslation{machine}},
		},
		{
			name: "official target-language title is kept",
			movie: models.Movie{Title: "Official", Translations: []models.MovieTranslation{
				{Language: "en", Title: "Official", SourceName: "r18dev", SettingsHash: "old"},
				{Language: "ja", Title: "元の題名", SourceName: "r18dev"},
			}},
		},
		{
			name: "source text filed under the target language is translated",
			movie: models.Movie{Title: "元の題名", OriginalTitle: "元の題名", Translations: []models.MovieTranslation{
				{Language: "en", Title: "元の題名", Maker: "Planet Plus", SourceName: "r18dev"},
				{Language: "ja", Title: "元の題名", SourceName: "r18dev"},
			}},
			want: [][]string{{"元の題名"}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := &recordingProvider{}
			before := tt.movie.Title
			out, warning, _, err := newRecordingService(p, titleOnly).TranslateMovie(t.Context(), &tt.movie, "new")
			require.NoError(t, err)
			assert.Empty(t, warning)
			assert.Equal(t, tt.want, p.calls)
			assert.Equal(t, "new", out.Movie.SettingsHash, "later cache hits must see these settings as handled")
			if tt.want == nil {
				assert.Equal(t, before, tt.movie.Title)
			} else {
				assert.Equal(t, "EN:元の題名", tt.movie.Title)
			}
		})
	}
}

func TestTranslateMovie_EmptyReplyIsNotRecordedAsDone(t *testing.T) {
	p := &recordingProvider{reply: func(string) string { return " " }}
	movie := &models.Movie{Title: "元の題名"}
	out, warning, code, err := newRecordingService(p, titleOnly).TranslateMovie(t.Context(), movie, "hash")
	require.NoError(t, err)
	assert.Contains(t, warning, "title: empty translation")
	assert.Equal(t, TranslationWarningDegraded, code)
	assert.Equal(t, "元の題名", movie.Title)
	assert.Empty(t, out.Movie.Title)
	assert.Empty(t, out.Movie.SettingsHash)
}

func TestTranslateMovie_ReusesNamesAcrossMovies(t *testing.T) {
	p := &recordingProvider{}
	s := newRecordingService(p, func(c *Config) { c.Fields.Title, c.Fields.Actresses = true, true })
	for _, title := range []string{"題名一", "題名二"} {
		movie := &models.Movie{Title: title, Actresses: []models.Actress{{JapaneseName: "葵つかさ"}}}
		_, _, _, err := s.TranslateMovie(t.Context(), movie, "hash")
		require.NoError(t, err)
		assert.Equal(t, "EN:"+title, movie.Title)
		assert.Equal(t, "EN:葵つかさ", movie.Actresses[0].JapaneseName)
	}
	assert.Equal(t, [][]string{{"題名一", "葵つかさ"}, {"題名二"}}, p.calls)
}

func TestTranslateMovie_SkipsTranslatedNamesOnCacheHit(t *testing.T) {
	p := &recordingProvider{}
	s := newRecordingService(p, func(c *Config) { c.Fields.Actresses, c.Fields.Genres = true, true })
	movie := &models.Movie{
		Genres:       []models.Genre{{Name: "Drama"}, {Name: "単体作品"}},
		Actresses:    []models.Actress{{JapaneseName: "Mayu Misaki"}},
		Translations: []models.MovieTranslation{{Language: "en", SourceName: "translation:openai", SettingsHash: "old"}},
	}
	_, _, _, err := s.TranslateMovie(t.Context(), movie, "new")
	require.NoError(t, err)
	assert.Equal(t, [][]string{{"単体作品"}}, p.calls)
}

func TestTranslateTexts_RetriesTransientFailures(t *testing.T) {
	for _, tt := range []struct {
		status    int
		wantCalls int32
	}{{503, 3}, {429, 3}, {401, 1}} {
		var calls atomic.Int32
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			calls.Add(1)
			w.WriteHeader(tt.status)
		}))
		cfg := Config{Provider: "openai-compatible", OpenAICompatible: openAICompatibleConfig{BaseURL: server.URL, Model: "m"}}
		_, err := New(cfg, NewOpenAICompatibleProvider(cfg, server.Client())).translateTexts(t.Context(), "ja", "en", []string{"題名"})
		require.Error(t, err)
		assert.Equal(t, tt.wantCalls, calls.Load(), "status %d", tt.status)
		server.Close()
	}
}
