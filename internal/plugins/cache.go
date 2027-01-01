package plugins

import (
	"sync"
	"time"
)

type cacheKey struct {
	pluginID   string
	helperName string
	rawArgs    string
}

type cacheEntry struct {
	result    HelperResult
	expiresAt time.Time
}

// secretCache is an in-memory TTL cache for plugin helper results.
// Entries are never persisted to disk and are wiped on workspace lock.
type secretCache struct {
	mu      sync.Mutex
	entries map[cacheKey]cacheEntry
	now     func() time.Time
}

func newSecretCache() *secretCache {
	return &secretCache{
		entries: make(map[cacheKey]cacheEntry),
		now:     time.Now,
	}
}

func (c *secretCache) get(pluginID, helperName, rawArgs string) (HelperResult, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	k := cacheKey{pluginID: pluginID, helperName: helperName, rawArgs: rawArgs}
	e, ok := c.entries[k]
	if !ok {
		return HelperResult{}, false
	}
	if !c.now().Before(e.expiresAt) {
		delete(c.entries, k)
		return HelperResult{}, false
	}
	return e.result, true
}

func (c *secretCache) set(pluginID, helperName, rawArgs string, res HelperResult, ttl time.Duration) {
	if ttl <= 0 {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	k := cacheKey{pluginID: pluginID, helperName: helperName, rawArgs: rawArgs}
	c.entries[k] = cacheEntry{
		result:    res,
		expiresAt: c.now().Add(ttl),
	}
}

func (c *secretCache) clearPlugin(pluginID string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for k := range c.entries {
		if k.pluginID == pluginID {
			delete(c.entries, k)
		}
	}
}

func (c *secretCache) clearAll() {
	c.mu.Lock()
	defer c.mu.Unlock()
	clear(c.entries)
}

func (c *secretCache) countPlugin(pluginID string) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := c.now()
	n := 0
	for k, e := range c.entries {
		if !now.Before(e.expiresAt) {
			delete(c.entries, k)
			continue
		}
		if k.pluginID == pluginID {
			n++
		}
	}
	return n
}
