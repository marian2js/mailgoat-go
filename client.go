package mailgoat

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const defaultUserAgent = "mailgoat-go/1.0.0"

// Client is a MailGoat API client.
type Client struct {
	serverURL   string
	apiKey      string
	httpClient  *http.Client
	maxRetries  int
	baseBackoff time.Duration
}

// Option configures Client.
type Option func(*Client)

// WithHTTPClient injects a custom HTTP client.
func WithHTTPClient(httpClient *http.Client) Option {
	return func(c *Client) {
		if httpClient != nil {
			c.httpClient = httpClient
		}
	}
}

// WithRetry configures retry behavior.
func WithRetry(maxRetries int, baseBackoff time.Duration) Option {
	return func(c *Client) {
		if maxRetries >= 0 {
			c.maxRetries = maxRetries
		}
		if baseBackoff > 0 {
			c.baseBackoff = baseBackoff
		}
	}
}

// NewClient creates a new MailGoat client.
func NewClient(serverURL, apiKey string, opts ...Option) *Client {
	c := &Client{
		serverURL:   strings.TrimRight(serverURL, "/"),
		apiKey:      apiKey,
		httpClient:  &http.Client{Timeout: 15 * time.Second},
		maxRetries:  3,
		baseBackoff: 250 * time.Millisecond,
	}
	for _, opt := range opts {
		opt(c)
	}
	return c
}

// Send sends one email message.
func (c *Client) Send(ctx context.Context, msg *Message) (*SendResult, error) {
	if msg == nil {
		return nil, errors.New("message is required")
	}
	if len(msg.To) == 0 {
		return nil, errors.New("message.To must contain at least one recipient")
	}

	payload, err := json.Marshal(msg)
	if err != nil {
		return nil, err
	}

	respBytes, _, err := c.do(ctx, http.MethodPost, "/api/v1/messages/send", payload)
	if err != nil {
		return nil, err
	}

	var out map[string]any
	if err := json.Unmarshal(respBytes, &out); err != nil {
		return nil, err
	}

	id, _ := out["message_id"].(string)
	if id == "" {
		id, _ = out["id"].(string)
	}
	if id == "" {
		return nil, errors.New("missing message_id in response")
	}
	return &SendResult{MessageID: id}, nil
}

// Read fetches one message by ID.
func (c *Client) Read(ctx context.Context, messageID string) (*Message, error) {
	if strings.TrimSpace(messageID) == "" {
		return nil, errors.New("messageID is required")
	}
	respBytes, _, err := c.do(ctx, http.MethodGet, "/api/v1/messages/"+messageID, nil)
	if err != nil {
		return nil, err
	}
	var msg Message
	if err := json.Unmarshal(respBytes, &msg); err != nil {
		return nil, err
	}
	if msg.ID == "" {
		msg.ID = msg.MessageID
	}
	return &msg, nil
}

// BatchSend sends a set of messages and returns summary details.
func (c *Client) BatchSend(ctx context.Context, messages []*Message) (*BatchResult, error) {
	result := &BatchResult{
		Total:    len(messages),
		Results:  make([]SendResult, 0, len(messages)),
		Errors:   make([]error, 0),
		FailedTo: make(map[int]string),
	}

	for i, msg := range messages {
		res, err := c.Send(ctx, msg)
		if err != nil {
			result.Failed++
			result.Errors = append(result.Errors, err)
			if msg != nil && len(msg.To) > 0 {
				result.FailedTo[i] = msg.To[0]
			} else {
				result.FailedTo[i] = ""
			}
			continue
		}
		result.Successful++
		result.Results = append(result.Results, *res)
	}

	if result.Failed > 0 {
		return result, fmt.Errorf("batch completed with %d failures", result.Failed)
	}
	return result, nil
}

func (c *Client) do(ctx context.Context, method, path string, body []byte) ([]byte, string, error) {
	var lastErr error
	for attempt := 0; attempt <= c.maxRetries; attempt++ {
		req, err := http.NewRequestWithContext(ctx, method, c.serverURL+path, bytes.NewReader(body))
		if err != nil {
			return nil, "", err
		}
		req.Header.Set("Authorization", "Bearer "+c.apiKey)
		req.Header.Set("Accept", "application/json")
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("User-Agent", defaultUserAgent)

		resp, err := c.httpClient.Do(req)
		if err != nil {
			lastErr = &NetworkError{Err: err}
			if attempt == c.maxRetries || !sleepRetry(ctx, c.backoff(attempt)) {
				return nil, "", lastErr
			}
			continue
		}

		requestID := resp.Header.Get("X-Request-ID")
		respBody, readErr := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if readErr != nil {
			return nil, requestID, readErr
		}

		if resp.StatusCode >= 200 && resp.StatusCode < 300 {
			return respBody, requestID, nil
		}

		msg := parseErrorMessage(respBody)
		apiErr := &APIError{StatusCode: resp.StatusCode, RequestID: requestID, Message: msg}
		switch resp.StatusCode {
		case http.StatusUnauthorized, http.StatusForbidden:
			return nil, requestID, &AuthError{APIError: apiErr}
		case http.StatusTooManyRequests:
			retryAfter := parseRetryAfter(resp.Header.Get("Retry-After"))
			lastErr = &RateLimitError{APIError: apiErr, RetryAfterSeconds: retryAfter}
			if attempt == c.maxRetries || !sleepRetry(ctx, retryAfterDuration(retryAfter, c.backoff(attempt))) {
				return nil, requestID, lastErr
			}
			continue
		default:
			if resp.StatusCode >= 500 {
				lastErr = apiErr
				if attempt == c.maxRetries || !sleepRetry(ctx, c.backoff(attempt)) {
					return nil, requestID, apiErr
				}
				continue
			}
			return nil, requestID, apiErr
		}
	}

	if lastErr != nil {
		return nil, "", lastErr
	}
	return nil, "", errors.New("request failed")
}

func (c *Client) backoff(attempt int) time.Duration {
	if attempt <= 0 {
		return c.baseBackoff
	}
	return c.baseBackoff * time.Duration(1<<attempt)
}

func retryAfterDuration(seconds int, fallback time.Duration) time.Duration {
	if seconds <= 0 {
		return fallback
	}
	return time.Duration(seconds) * time.Second
}

func parseRetryAfter(value string) int {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0
	}
	n, err := strconv.Atoi(value)
	if err != nil || n < 0 {
		return 0
	}
	return n
}

func parseErrorMessage(body []byte) string {
	if len(body) == 0 {
		return ""
	}
	var payload map[string]any
	if err := json.Unmarshal(body, &payload); err != nil {
		return strings.TrimSpace(string(body))
	}
	if msg, ok := payload["error"].(string); ok && msg != "" {
		return msg
	}
	if msg, ok := payload["message"].(string); ok && msg != "" {
		return msg
	}
	return strings.TrimSpace(string(body))
}

func sleepRetry(ctx context.Context, delay time.Duration) bool {
	if delay <= 0 {
		return true
	}
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}
