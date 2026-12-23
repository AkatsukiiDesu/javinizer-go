package translation

import (
	"strings"
	"unicode"

	"github.com/javinizer/javinizer-go/internal/models"
)

const machineSourcePrefix = "translation:"

// sourceResolver picks the text to translate for each field. A movie loaded from
// the database may already hold translated text in its primary fields, so the
// original has to come from its stored source-language record instead.
type sourceResolver struct {
	movie      *models.Movie
	sourceLang string
	target     *models.MovieTranslation // stored target-language record, if any
	original   *models.MovieTranslation // stored source-language record, if any
	translated bool                     // the movie went through this pipeline before
}

func isMachineTranslation(t *models.MovieTranslation) bool {
	return t.SettingsHash != "" || strings.HasPrefix(t.SourceName, machineSourcePrefix)
}

func newSourceResolver(movie *models.Movie, sourceLang, targetLang string) sourceResolver {
	r := sourceResolver{movie: movie, sourceLang: sourceLang}
	for i := range movie.Translations {
		t := &movie.Translations[i]
		lang := normalizeLanguage(t.Language)
		switch {
		case lang == targetLang:
			r.target = t
			r.translated = isMachineTranslation(t)
		case r.original == nil && !isMachineTranslation(t) && (lang == sourceLang || sourceLang == sourceLangAuto):
			r.original = t
		}
	}
	return r
}

// scalar returns the text to translate for a movie field, or "" when the field
// is already in the target language and no original text is available.
func (r sourceResolver) scalar(primary string, field func(*models.MovieTranslation) string) string {
	primary = strings.TrimSpace(primary)
	stored := ""
	if r.target != nil {
		stored = strings.TrimSpace(field(r.target))
	}
	// Scrapers put the original text in their target-language record when they have
	// no localized version, so a matching record alone doesn't prove the text is
	// already in the target language.
	if stored != "" && stored == primary && !strings.HasPrefix(r.target.SourceName, machineSourcePrefix) && !r.inSourceScript(primary) {
		return "" // the scraper supplied this text in the target language
	}
	if !r.translated {
		return primary
	}
	if r.original != nil {
		if text := strings.TrimSpace(field(r.original)); text != "" {
			return text
		}
	}
	if stored == primary {
		return ""
	}
	return primary
}

// title falls back to OriginalTitle, which scrapers fill with the source title.
func (r sourceResolver) title(originalTitleTranslated bool) string {
	text := r.scalar(r.movie.Title, func(t *models.MovieTranslation) string { return t.Title })
	if text == "" && r.translated && !originalTitleTranslated && r.inSourceScript(r.movie.OriginalTitle) {
		return r.movie.OriginalTitle
	}
	return text
}

// name returns a genre or actress name to translate. Those have no stored
// source-language record, so a translated one is recognized by its script.
func (r sourceResolver) name(primary string) string {
	if r.translated && !r.inSourceScript(primary) {
		return ""
	}
	return primary
}

// inSourceScript reports whether text can still be in the source language. Only
// Japanese, Chinese and Korean can be told apart from a translation this way;
// for any other source language it always reports true.
func (r sourceResolver) inSourceScript(text string) bool {
	base, _, _ := strings.Cut(r.sourceLang, "-")
	switch base {
	case "ja", "zh", "ko":
		return strings.ContainsFunc(text, func(c rune) bool {
			return unicode.In(c, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul)
		})
	default:
		return true
	}
}
