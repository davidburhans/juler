package jules

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestIsQuotaExceeded(t *testing.T) {
	tests := []struct {
		name     string
		err      error
		expected bool
	}{
		{
			name:     "Nil error",
			err:      nil,
			expected: false,
		},
		{
			name:     "Generic error",
			err:      fmt.Errorf("some network error"),
			expected: false,
		},
		{
			name: "API Error 500",
			err: &APIError{
				StatusCode: 500,
				Message:    "Internal Server Error",
			},
			expected: false,
		},
		{
			name: "API Error 400 - Bad Request",
			err: &APIError{
				StatusCode: 400,
				Message:    "Bad Request",
			},
			expected: false,
		},
		{
			name: "API Error 400 - Precondition Failed",
			err: &APIError{
				StatusCode: 400,
				Message:    `{"error": {"code": 400, "message": "Precondition check failed.", "status": "FAILED_PRECONDITION"}}`,
			},
			expected: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := IsQuotaExceeded(tt.err); got != tt.expected {
				t.Errorf("IsQuotaExceeded() = %v, want %v", got, tt.expected)
			}
		})
	}
}

func TestClient_QuotaErrorIntegration(t *testing.T) {
	// Mock server that returns the specific 400 error
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		w.Write([]byte(`{"error": {"code": 400, "message": "Precondition check failed.", "status": "FAILED_PRECONDITION"}}`))
	}))
	defer server.Close()

	client := NewClient("test-key", "")
	client.BaseURL = server.URL

	// Try to create a session - should return an error that IsQuotaExceeded identifies
	_, err := client.CreateSession(&CreateSessionRequest{Prompt: "test"})
	
	if err == nil {
		t.Fatal("Expected error, got nil")
	}

	if !IsQuotaExceeded(err) {
		t.Errorf("Expected quota error, got: %v", err)
	}
}
