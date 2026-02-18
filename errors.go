package mailgoat

import "fmt"

// APIError includes response details for non-successful API responses.
type APIError struct {
	StatusCode int
	RequestID  string
	Message    string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("mailgoat api error: status=%d request_id=%s message=%s", e.StatusCode, e.RequestID, e.Message)
}

// AuthError is returned for authentication/authorization failures.
type AuthError struct{ *APIError }

// RateLimitError is returned when the API responds with a rate-limit status.
type RateLimitError struct {
	*APIError
	RetryAfterSeconds int
}

func (e *RateLimitError) Error() string {
	return fmt.Sprintf("mailgoat rate limit: status=%d retry_after=%ds message=%s", e.StatusCode, e.RetryAfterSeconds, e.Message)
}

// NetworkError wraps transport-level failures.
type NetworkError struct {
	Err error
}

func (e *NetworkError) Error() string {
	return fmt.Sprintf("mailgoat network error: %v", e.Err)
}

func (e *NetworkError) Unwrap() error { return e.Err }
