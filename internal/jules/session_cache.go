package jules

import (
	"encoding/json"
	"os"
	"sync"
	"time"
)

// SessionCache caches ListSessions results to avoid excessive API calls
type SessionCache struct {
	activeSessions    []Session
	completedSessions []Session
	
	activeCachedAt    time.Time
	completedCachedAt time.Time
	
	activeTTL    time.Duration
	completedTTL time.Duration
	
	mu sync.RWMutex
}

// NewSessionCache creates a new session cache
func NewSessionCache(activeTTL, completedTTL time.Duration) *SessionCache {
	return &SessionCache{
		activeTTL:    activeTTL,
		completedTTL: completedTTL,
	}
}

// GetActive returns cached active sessions if still valid
func (c *SessionCache) GetActive() ([]Session, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()

	if c.activeSessions == nil || time.Since(c.activeCachedAt) > c.activeTTL {
		return nil, false
	}
	return c.activeSessions, true
}

// GetCompleted returns cached completed sessions if still valid
func (c *SessionCache) GetCompleted() ([]Session, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()

	if c.completedSessions == nil || time.Since(c.completedCachedAt) > c.completedTTL {
		return nil, false
	}
	return c.completedSessions, true
}

// SetActive updates the cache with new active sessions
func (c *SessionCache) SetActive(sessions []Session) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.activeSessions = sessions
	c.activeCachedAt = time.Now()
}

// SetCompleted updates the cache with new completed sessions
func (c *SessionCache) SetCompleted(sessions []Session) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.completedSessions = sessions
	c.completedCachedAt = time.Now()
}

// Invalidate clears the active cache (completed cache is long-lived)
func (c *SessionCache) Invalidate() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.activeSessions = nil
	// We intentionally do NOT invalidate completed sessions as they don't change often
	// and we want to keep them cached for a long time (90 days)
}

// sessionCacheData is the JSON structure for persistence
type sessionCacheData struct {
	ActiveSessions    []Session     `json:"activeSessions"`
	CompletedSessions []Session     `json:"completedSessions"`
	ActiveCachedAt    time.Time     `json:"activeCachedAt"`
	CompletedCachedAt time.Time     `json:"completedCachedAt"`
}

// Load loads the cache from disk
func (c *SessionCache) Load(path string) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}

	var cacheData sessionCacheData
	if err := json.Unmarshal(data, &cacheData); err != nil {
		return err
	}

	c.activeSessions = cacheData.ActiveSessions
	c.completedSessions = cacheData.CompletedSessions
	c.activeCachedAt = cacheData.ActiveCachedAt
	c.completedCachedAt = cacheData.CompletedCachedAt

	return nil
}

// Save persists the cache to disk
func (c *SessionCache) Save(path string) error {
	c.mu.RLock()
	defer c.mu.RUnlock()

	cacheData := sessionCacheData{
		ActiveSessions:    c.activeSessions,
		CompletedSessions: c.completedSessions,
		ActiveCachedAt:    c.activeCachedAt,
		CompletedCachedAt: c.completedCachedAt,
	}

	data, err := json.MarshalIndent(cacheData, "", "  ")
	if err != nil {
		return err
	}

	return os.WriteFile(path, data, 0644)
}
