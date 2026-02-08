package jules

import (
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestClient_ConcurrencyLimit(t *testing.T) {
	// Create a mock server that delays responses
	var activeRequests int32
	var maxObservedRequests int32
	
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		current := atomic.AddInt32(&activeRequests, 1)
		defer atomic.AddInt32(&activeRequests, -1)
		
		// Update max observed
		for {
			max := atomic.LoadInt32(&maxObservedRequests)
			if current <= max {
				break
			}
			if atomic.CompareAndSwapInt32(&maxObservedRequests, max, current) {
				break
			}
		}
		
		// Delay to allow other requests to stack up
		time.Sleep(100 * time.Millisecond)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()
	
	// Create client with the mock server URL
	client := NewClient("test-api-key", "")
	client.BaseURL = server.URL
	
	// Override rate limiter to be very fast so we only test concurrency limit
	// We want tokens to be available immediately
	client.rateLimiter = NewRateLimiter(100, 100) 

	// Launch multiple concurrent requests
	// We use maxConcurrentRequests + 2 to ensure we hit the limit
	const numRequests = 4 // maxConcurrentRequests is 2
	
	var wg sync.WaitGroup
	wg.Add(numRequests)
	
	for i := 0; i < numRequests; i++ {
		go func() {
			defer wg.Done()
			// We don't care about the response, just the concurrency on the server
			_, _ = client.ListSessions("testing") // This calls doRequest
		}()
	}
	
	wg.Wait()
	
	// Verify
	if maxObservedRequests > int32(maxConcurrentRequests) {
		t.Errorf("Max observed concurrent requests was %d, expected <= %d", maxObservedRequests, maxConcurrentRequests)
	}
	
	if maxObservedRequests == 0 {
		t.Errorf("Max observed requests was 0, something went wrong with the test")
	}
}
