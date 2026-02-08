package jules

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

const (
	baseURL    = "https://jules.googleapis.com/v1alpha"
	apiTimeout = 30 * time.Second

	// Rate limiting: Very conservative to avoid 429s
	// Google's limit is "All requests per minute per user" - likely ~60/min
	// We'll be much more conservative: ~20/min max
	// Rate limiting: Increased to allow better throughput
	// Google's limit is typically ~60-100/min per user
	// We'll allow burst of 10 and sustained 2/sec (120/min) to clear queues
	rateLimitTokens    = 10   // moderate burst capacity
	rateLimitPerSecond = 2.0  // 2 requests per second sustained

	// Cache TTL for ListSessions (avoid repeated calls during same tick)
	sessionCacheTTL      = 5 * time.Minute // increased to 5m to reduce "fetch all" frequency
	completedSessionTTL  = 90 * 24 * time.Hour // 90 days

	// Backoff settings - start higher to let quota recover
	// Backoff settings - start higher to let quota recover
	maxRetries     = 5
	initialBackoff = 10 * time.Second // Start with 10s to let quota recover
	maxBackoff     = 120 * time.Second

	// Concurrency limiting
	maxConcurrentRequests = 3
)

// Client is a client for the Jules API
type Client struct {
	BaseURL      string // Added for testing
	apiKey       string
	httpClient   *http.Client
	rateLimiter  *RateLimiter
	sessionCache *SessionCache
	cachePath    string        // Path to persist session cache
	sem          chan struct{} // Semaphore to limit concurrent requests
}

// NewClient creates a new Jules API client
func NewClient(apiKey string, cachePath string) *Client {
	c := &Client{
		BaseURL: baseURL,
		apiKey:  apiKey,
		httpClient: &http.Client{
			Timeout: apiTimeout,
		},
		rateLimiter:  NewRateLimiter(rateLimitTokens, rateLimitPerSecond),
		sessionCache: NewSessionCache(sessionCacheTTL, completedSessionTTL),
		cachePath:    cachePath,
		sem:          make(chan struct{}, maxConcurrentRequests),
	}
	
	// Load cache if path is provided
	if cachePath != "" {
		if err := c.sessionCache.Load(cachePath); err != nil && !os.IsNotExist(err) {
			fmt.Printf("Warning: Failed to load session cache: %v\n", err)
		}
	}
	
	return c
}

// SetAPIKey updates the API key
func (c *Client) SetAPIKey(apiKey string) {
	c.apiKey = apiKey
}

// SetOnRateLimitWait sets a callback for when the rate limiter is waiting
// This can be used to update the UI with status information
func (c *Client) SetOnRateLimitWait(callback WaitCallback) {
	c.rateLimiter.SetOnWait(callback)
}

// GetRequestQueueSize returns the number of requests currently waiting in the rate limiter
func (c *Client) GetRequestQueueSize() int {
	return c.rateLimiter.GetWaitingCount()
}

func (c *Client) doRequest(method, endpoint string, body interface{}, reason string) ([]byte, error) {
	// Acquire semaphore to limit concurrent in-flight requests
	c.sem <- struct{}{}
	defer func() { <-c.sem }()

	// Wait for rate limiter before making request
	c.rateLimiter.Wait(reason)

	return c.doRequestWithRetry(method, endpoint, body, 0, reason)
}

func (c *Client) doRequestWithRetry(method, endpoint string, body interface{}, attempt int, reason string) ([]byte, error) {
	var reqBody io.Reader
	if body != nil {
		jsonBody, err := json.Marshal(body)
		if err != nil {
			return nil, fmt.Errorf("failed to marshal request body: %w", err)
		}
		reqBody = bytes.NewReader(jsonBody)
	}

	reqURL := fmt.Sprintf("%s%s", c.BaseURL, endpoint)
	req, err := http.NewRequest(method, reqURL, reqBody)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Goog-Api-Key", c.apiKey)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response: %w", err)
	}

	// Handle rate limiting with exponential backoff
	if resp.StatusCode == 429 {
		// Calculate backoff time
		backoff := initialBackoff * time.Duration(1<<attempt) // exponential: 10s, 20s, 40s...
		if backoff > maxBackoff {
			backoff = maxBackoff
		}

		// Trigger global cooldown to pause ALL requests, not just this one
		// This prevents other concurrent requests from also hitting 429
		c.rateLimiter.TriggerCooldown(backoff)

		if attempt >= maxRetries {
			return nil, fmt.Errorf("API error (status %d): rate limit exceeded after %d retries", resp.StatusCode, maxRetries)
		}

		// Wait for rate limiter again before retry (will wait for cooldown)
		c.rateLimiter.Wait(reason)
		return c.doRequestWithRetry(method, endpoint, body, attempt+1, reason)
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		apiErr := &APIError{
			StatusCode: resp.StatusCode,
			Message:    string(respBody),
		}
		if resp.StatusCode == 400 {
			fmt.Printf("API 400 Error for %s %s: %s\n", method, reqURL, string(respBody))
		}
		return nil, apiErr
	}

	return respBody, nil
}

// APIError represents an error from the Jules API
type APIError struct {
	StatusCode int
	Message    string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("API error (status %d): %s", e.StatusCode, e.Message)
}

// IsQuotaExceeded checks if an error indicates that the session quota has been exceeded
func IsQuotaExceeded(err error) bool {
	if apiErr, ok := err.(*APIError); ok {
		// Google APIs often return 400 FAILED_PRECONDITION for quota/state limits
		// preventing resource creation (like "Session limit reached")
		if apiErr.StatusCode == 400 && strings.Contains(apiErr.Message, "FAILED_PRECONDITION") {
			return true
		}
	}
	return false
}

// ListSources retrieves all available sources (repositories)
func (c *Client) ListSources() ([]Source, error) {
	var allSources []Source
	pageToken := ""

	for {
		endpoint := "/sources"
		if pageToken != "" {
			endpoint += "?pageToken=" + url.QueryEscape(pageToken)
		}

		respBody, err := c.doRequest(http.MethodGet, endpoint, nil, "Listing sources")
		if err != nil {
			return nil, err
		}

		var resp ListSourcesResponse
		if err := json.Unmarshal(respBody, &resp); err != nil {
			return nil, fmt.Errorf("failed to parse response: %w", err)
		}

		allSources = append(allSources, resp.Sources...)

		if resp.NextPageToken == "" {
			break
		}
		pageToken = resp.NextPageToken
	}

	return allSources, nil
}

// ListSessions retrieves all sessions (with caching to reduce API calls)
// It now accepts an optional reasonContext for the rate limiter UI
func (c *Client) ListSessions(reasonContext ...string) ([]Session, error) {
	// Construct base reason string
	reason := "Listing sessions"
	if len(reasonContext) > 0 && reasonContext[0] != "" {
		reason += " " + reasonContext[0]
	}
	
	// Check if we have valid active sessions
	c.sessionCache.mu.RLock()
	activeValid := c.sessionCache.activeSessions != nil && time.Since(c.sessionCache.activeCachedAt) <= c.sessionCache.activeTTL
	// Check if completed sessions are valid (they have a long TTL)
	completedValid := c.sessionCache.completedSessions != nil && time.Since(c.sessionCache.completedCachedAt) <= c.sessionCache.completedTTL
	c.sessionCache.mu.RUnlock()
	
	// If both are valid, return merged result
	if activeValid && completedValid {
		c.sessionCache.mu.RLock()
		defer c.sessionCache.mu.RUnlock()
		all := make([]Session, 0, len(c.sessionCache.activeSessions)+len(c.sessionCache.completedSessions))
		all = append(all, c.sessionCache.activeSessions...)
		all = append(all, c.sessionCache.completedSessions...)
		return all, nil
	}

	// Double-check locking for fetch to prevent thundering herd (UI + Engine)
	c.sessionCache.mu.Lock()
	// check again inside lock
	if c.sessionCache.activeSessions != nil && time.Since(c.sessionCache.activeCachedAt) <= c.sessionCache.activeTTL &&
	   c.sessionCache.completedSessions != nil && time.Since(c.sessionCache.completedCachedAt) <= c.sessionCache.completedTTL {
		defer c.sessionCache.mu.Unlock()
		all := make([]Session, 0, len(c.sessionCache.activeSessions)+len(c.sessionCache.completedSessions))
		all = append(all, c.sessionCache.activeSessions...)
		all = append(all, c.sessionCache.completedSessions...)
		return all, nil
	}
	// We hold the lock while fetching? NO, that would block readers.
	// But we want to block other fetchers. 
	// Ideally we use singleflight, but for simplicity let's just hold the lock 
	// for the *decision* to fetch, and maybe use a separate "refreshing" mutex?
	// For now, let's keep it simple: Release lock, fetch, update.
	// But to avoid duplicate work, we can check a "fetching" flag?
	// Let's rely on the rate limiter increase first.
	c.sessionCache.mu.Unlock()

	// Ideally we would fetch only what's missing, but since the API filter failed,
	// we must fallback to fetching ALL sessions and filtering client-side.
	
	pageToken := ""
	var allFetched []Session

	for {
		endpoint := "/sessions"
		if pageToken != "" {
			endpoint += "?pageToken=" + url.QueryEscape(pageToken)
		}

		respBody, err := c.doRequest(http.MethodGet, endpoint, nil, reason)
		if err != nil {
			return nil, err
		}

		var resp ListSessionsResponse
		if err := json.Unmarshal(respBody, &resp); err != nil {
			return nil, fmt.Errorf("failed to parse response: %w", err)
		}

		allFetched = append(allFetched, resp.Sessions...)

		if resp.NextPageToken == "" {
			break
		}
		pageToken = resp.NextPageToken
	}
	
	// Now split into active and completed for caching
	var active, completed []Session
	for _, s := range allFetched {
		if s.State == StateCompleted || s.State == StateFailed {
			completed = append(completed, s)
		} else {
			active = append(active, s)
		}
	}
	
	// Update caches with new TTLs
	c.sessionCache.mu.Lock()
	c.sessionCache.activeSessions = active
	c.sessionCache.activeCachedAt = time.Now()
	// Only update completed cache if we actually fetched everything
	c.sessionCache.completedSessions = completed
	c.sessionCache.completedCachedAt = time.Now()
	c.sessionCache.mu.Unlock()
	
	// Persist cache if path is set
	if c.cachePath != "" {
		if err := c.sessionCache.Save(c.cachePath); err != nil {
			fmt.Printf("Warning: Failed to save session cache: %v\n", err)
		}
	}

	return allFetched, nil
}

// GetSource retrieves a specific source by name
func (c *Client) GetSource(name string) (*Source, error) {
	endpoint := "/" + name
	respBody, err := c.doRequest(http.MethodGet, endpoint, nil, "Getting source: "+name)
	if err != nil {
		return nil, err
	}

	var source Source
	if err := json.Unmarshal(respBody, &source); err != nil {
		return nil, fmt.Errorf("failed to parse response: %w", err)
	}

	return &source, nil
}

// CreateSession creates a new Jules session
func (c *Client) CreateSession(req *CreateSessionRequest) (*Session, error) {
	// Invalidate cache since session list will change
	c.sessionCache.Invalidate()

	respBody, err := c.doRequest(http.MethodPost, "/sessions", req, "Creating session for "+req.SourceContext.Source)
	if err != nil {
		return nil, err
	}

	var session Session
	if err := json.Unmarshal(respBody, &session); err != nil {
		return nil, fmt.Errorf("failed to parse response: %w", err)
	}

	return &session, nil
}

// GetSession retrieves a session by name
func (c *Client) GetSession(name string) (*Session, error) {
	endpoint := "/" + name
	respBody, err := c.doRequest(http.MethodGet, endpoint, nil, "Getting session: "+name)
	if err != nil {
		return nil, err
	}

	var session Session
	if err := json.Unmarshal(respBody, &session); err != nil {
		return nil, fmt.Errorf("failed to parse response: %w", err)
	}

	return &session, nil
}



// ApprovePlan approves a session's plan
func (c *Client) ApprovePlan(sessionName string) (*Session, error) {
	endpoint := fmt.Sprintf("/%s:approvePlan", sessionName)
	respBody, err := c.doRequest(http.MethodPost, endpoint, nil, "Approving plan: "+sessionName)
	if err != nil {
		return nil, err
	}

	var session Session
	if err := json.Unmarshal(respBody, &session); err != nil {
		return nil, fmt.Errorf("failed to parse response: %w", err)
	}

	return &session, nil
}

// DeleteSession deletes a session
func (c *Client) DeleteSession(sessionName string) error {
	endpoint := fmt.Sprintf("/%s", sessionName)
	_, err := c.doRequest(http.MethodDelete, endpoint, nil, "Deleting session: "+sessionName)
	return err
}

// SendMessage sends a message to a session
func (c *Client) SendMessage(sessionName, message string) (*Session, error) {
	endpoint := fmt.Sprintf("/%s:sendMessage", sessionName)
	body := map[string]string{"message": message}
	respBody, err := c.doRequest(http.MethodPost, endpoint, body, "Sending message to "+sessionName)
	if err != nil {
		return nil, err
	}

	var session Session
	if err := json.Unmarshal(respBody, &session); err != nil {
		return nil, fmt.Errorf("failed to parse response: %w", err)
	}

	return &session, nil
}

// HasActiveSessionForSource checks if there's an active session for a given source.
// This is used to detect scheduled jobs running to avoid merge conflicts.
func (c *Client) HasActiveSessionForSource(sourceID string) (bool, *Session, error) {
	sessions, err := c.ListSessions("checking for " + sourceID)
	if err != nil {
		return false, nil, err
	}

	for _, s := range sessions {
		// Check if session is for this source and is still active
		if s.SourceContext.Source == sourceID {
			switch s.State {
			case StateQueued, StatePlanning, StateAwaitingPlanApproval,
				StateAwaitingUserFeedback, StateInProgress, StatePaused:
				return true, &s, nil
			}
		}
	}

	return false, nil, nil
}

// ListSessionsForSource returns all sessions for a specific source, with full pagination.
// This is useful for tracking sessions created outside the app.
func (c *Client) ListSessionsForSource(sourceID string) ([]Session, error) {
	allSessions, err := c.ListSessions("for " + sourceID)
	if err != nil {
		return nil, err
	}

	var result []Session
	for _, s := range allSessions {
		// Relaxed matching to handle potential format differences
		if s.SourceContext.Source == sourceID ||
			(sourceID != "" && strings.HasSuffix(s.SourceContext.Source, sourceID)) ||
			(s.SourceContext.Source != "" && strings.HasSuffix(sourceID, s.SourceContext.Source)) {
			result = append(result, s)
		}
	}

	return result, nil
}
