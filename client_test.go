package mailgoat

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestSendSuccess(t *testing.T) {
	t.Parallel()

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/messages/send" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"message_id":"msg_123"}`))
	}))
	defer ts.Close()

	client := NewClient(ts.URL, "test-key")
	out, err := client.Send(context.Background(), &Message{To: []string{"a@example.com"}, Subject: "S", Body: "B"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if out.MessageID != "msg_123" {
		t.Fatalf("unexpected message id: %s", out.MessageID)
	}
}

func TestReadSuccess(t *testing.T) {
	t.Parallel()
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"msg_1","subject":"hello","to":["a@example.com"]}`))
	}))
	defer ts.Close()

	client := NewClient(ts.URL, "test")
	msg, err := client.Read(context.Background(), "msg_1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if msg.ID != "msg_1" || msg.Subject != "hello" {
		t.Fatalf("unexpected message payload: %+v", msg)
	}
}

func TestAuthError(t *testing.T) {
	t.Parallel()
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":"invalid key"}`))
	}))
	defer ts.Close()

	client := NewClient(ts.URL, "bad")
	_, err := client.Send(context.Background(), &Message{To: []string{"a@example.com"}, Subject: "S", Body: "B"})
	var authErr *AuthError
	if !errors.As(err, &authErr) {
		t.Fatalf("expected AuthError, got %v", err)
	}
}

func TestRateLimitRetryAfter(t *testing.T) {
	t.Parallel()
	attempts := 0
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts++
		if attempts == 1 {
			w.Header().Set("Retry-After", "0")
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = w.Write([]byte(`{"error":"rate"}`))
			return
		}
		_, _ = w.Write([]byte(`{"message_id":"ok"}`))
	}))
	defer ts.Close()

	client := NewClient(ts.URL, "k", WithRetry(1, 5*time.Millisecond))
	res, err := client.Send(context.Background(), &Message{To: []string{"a@example.com"}, Subject: "S", Body: "B"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.MessageID != "ok" || attempts != 2 {
		t.Fatalf("unexpected result=%+v attempts=%d", res, attempts)
	}
}

func TestServer5xxRetry(t *testing.T) {
	t.Parallel()
	attempts := 0
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts++
		if attempts == 1 {
			w.WriteHeader(http.StatusBadGateway)
			_, _ = w.Write([]byte(`{"error":"upstream"}`))
			return
		}
		_, _ = w.Write([]byte(`{"message_id":"ok2"}`))
	}))
	defer ts.Close()

	client := NewClient(ts.URL, "k", WithRetry(1, 5*time.Millisecond))
	res, err := client.Send(context.Background(), &Message{To: []string{"a@example.com"}, Subject: "S", Body: "B"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.MessageID != "ok2" || attempts != 2 {
		t.Fatalf("unexpected result=%+v attempts=%d", res, attempts)
	}
}

func TestBatchSendPartialFailure(t *testing.T) {
	t.Parallel()
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var msg Message
		_ = json.NewDecoder(r.Body).Decode(&msg)
		if len(msg.To) > 0 && msg.To[0] == "bad@example.com" {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":"bad recipient"}`))
			return
		}
		_, _ = w.Write([]byte(`{"message_id":"ok"}`))
	}))
	defer ts.Close()

	client := NewClient(ts.URL, "key")
	result, err := client.BatchSend(context.Background(), []*Message{
		{To: []string{"good@example.com"}, Subject: "S1", Body: "B1"},
		{To: []string{"bad@example.com"}, Subject: "S2", Body: "B2"},
	})
	if err == nil {
		t.Fatal("expected batch error")
	}
	if result.Successful != 1 || result.Failed != 1 {
		t.Fatalf("unexpected summary: %+v", result)
	}
}

func TestSendContextCancelled(t *testing.T) {
	t.Parallel()
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(150 * time.Millisecond)
		_, _ = w.Write([]byte(`{"message_id":"late"}`))
	}))
	defer ts.Close()

	client := NewClient(ts.URL, "k", WithHTTPClient(&http.Client{Timeout: 2 * time.Second}), WithRetry(0, 1*time.Millisecond))
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()

	_, err := client.Send(ctx, &Message{To: []string{"a@example.com"}, Subject: "S", Body: "B"})
	if err == nil {
		t.Fatal("expected timeout error")
	}
	var netErr *NetworkError
	if !errors.As(err, &netErr) {
		t.Fatalf("expected NetworkError, got %T %v", err, err)
	}
}

func TestHelpers(t *testing.T) {
	t.Parallel()
	if parseRetryAfter("5") != 5 {
		t.Fatal("parseRetryAfter failed")
	}
	if parseRetryAfter("bogus") != 0 {
		t.Fatal("parseRetryAfter invalid should be 0")
	}
	if got := parseErrorMessage([]byte(`{"message":"oops"}`)); got != "oops" {
		t.Fatalf("unexpected parseErrorMessage: %q", got)
	}
}

func TestValidationAndErrorBranches(t *testing.T) {
	t.Parallel()

	client := NewClient("https://example.com", "k")
	if _, err := client.Send(context.Background(), nil); err == nil {
		t.Fatal("expected error for nil message")
	}
	if _, err := client.Send(context.Background(), &Message{}); err == nil {
		t.Fatal("expected error for empty recipients")
	}
	if _, err := client.Read(context.Background(), ""); err == nil {
		t.Fatal("expected error for empty message id")
	}
}

func TestResponseParsingEdgeCases(t *testing.T) {
	t.Parallel()

	t.Run("missing message id", func(t *testing.T) {
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(`{"ok":true}`))
		}))
		defer ts.Close()

		client := NewClient(ts.URL, "k")
		_, err := client.Send(context.Background(), &Message{To: []string{"a@example.com"}, Subject: "S", Body: "B"})
		if err == nil {
			t.Fatal("expected missing message id error")
		}
	})

	t.Run("non-json error body", func(t *testing.T) {
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte("plain failure"))
		}))
		defer ts.Close()

		client := NewClient(ts.URL, "k")
		_, err := client.Send(context.Background(), &Message{To: []string{"a@example.com"}, Subject: "S", Body: "B"})
		var apiErr *APIError
		if !errors.As(err, &apiErr) {
			t.Fatalf("expected APIError, got %v", err)
		}
		if apiErr.Message != "plain failure" {
			t.Fatalf("unexpected api message: %s", apiErr.Message)
		}
	})

	t.Run("retry after exhausted", func(t *testing.T) {
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Retry-After", "1")
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = w.Write([]byte(`{"error":"rate limited"}`))
		}))
		defer ts.Close()

		client := NewClient(ts.URL, "k", WithRetry(0, 1*time.Millisecond))
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
		defer cancel()
		_, err := client.Send(ctx, &Message{To: []string{"a@example.com"}, Subject: "S", Body: "B"})
		var rateErr *RateLimitError
		if !errors.As(err, &rateErr) {
			t.Fatalf("expected RateLimitError, got %v", err)
		}
	})
}

func TestErrorStringMethods(t *testing.T) {
	t.Parallel()
	apiErr := &APIError{StatusCode: 400, RequestID: "req_1", Message: "bad"}
	if apiErr.Error() == "" {
		t.Fatal("expected api error string")
	}
	authErr := &AuthError{APIError: apiErr}
	if authErr.Error() == "" {
		t.Fatal("expected auth error string")
	}
	rateErr := &RateLimitError{APIError: apiErr, RetryAfterSeconds: 2}
	if rateErr.Error() == "" {
		t.Fatal("expected rate limit error string")
	}
	netErr := &NetworkError{Err: fmt.Errorf("boom")}
	if netErr.Error() == "" || netErr.Unwrap() == nil {
		t.Fatal("expected network error details")
	}
}
