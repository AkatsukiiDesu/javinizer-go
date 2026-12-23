package translation

import "sync"

const nameCacheLimit = 20000

type nameCacheKey struct{ source, target, text string }

// nameCache remembers translated names (cast, genres, studios), which repeat
// across movies. Titles and descriptions are unique, so they are not kept.
// It lives as long as its Service, which is rebuilt when settings change.
type nameCache struct {
	mu      sync.Mutex
	entries map[nameCacheKey]string
}

func (c *nameCache) get(key nameCacheKey) (string, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	v, ok := c.entries[key]
	return v, ok
}

func (c *nameCache) put(key nameCacheKey, translated string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.entries == nil || len(c.entries) >= nameCacheLimit {
		c.entries = make(map[nameCacheKey]string)
	}
	c.entries[key] = translated
}

func isNameField(field string) bool {
	switch field {
	case "title", "original_title", "description":
		return false
	default:
		return true
	}
}
