// Copyright (c) 2026 Bruno Gelb
// SPDX-License-Identifier: MPL-2.0

// Package turso is a small client for the Turso Platform API
// (https://docs.turso.tech/api-reference), covering only what the Terraform
// provider needs: databases, their configuration and tokens, groups and
// locations.
//
// It is written by hand rather than generated from Turso's OpenAPI spec
// (https://docs.turso.tech/api-reference/openapi.json): the provider uses
// eight of its ~50 endpoints, and a hand-written client stays short and easy
// to read. The spec is still the reference for every type in this package.
package turso

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// DefaultBaseURL is the address of Turso's Platform API.
const DefaultBaseURL = "https://api.turso.tech"

// Client talks to the Platform API on behalf of one organization.
//
// Create it with New. A Client is safe to use from several goroutines at
// once: Terraform calls resources in parallel, and they all share the
// provider's single Client.
type Client struct {
	baseURL      string
	token        string
	organization string
	userAgent    string
	httpClient   *http.Client

	// maxAttempts is how many times a request is tried before giving up.
	maxAttempts int
	// backoff is the wait before the first retry; it doubles on each retry.
	// Tests set it to almost nothing.
	backoff time.Duration
}

// Config holds everything New needs. Only Token and Organization are required.
type Config struct {
	// Token is a Turso platform API token (`turso auth api-tokens mint`).
	// It is sent as a Bearer token and never logged.
	Token string
	// Organization is the organization slug, as in `turso org list`.
	Organization string
	// BaseURL overrides DefaultBaseURL, e.g. to point at a fake server in tests.
	BaseURL string
	// UserAgent is sent with every request, so Turso can tell the provider's
	// traffic apart.
	UserAgent string
	// HTTPClient overrides the default HTTP client (60-second timeout).
	HTTPClient *http.Client
	// Backoff overrides the wait before the first retry (default one second).
	Backoff time.Duration
}

// New returns a Client for the given configuration.
func New(cfg Config) (*Client, error) {
	if cfg.Token == "" {
		return nil, errors.New("turso: an API token is required")
	}
	if cfg.Organization == "" {
		return nil, errors.New("turso: an organization slug is required")
	}

	c := &Client{
		baseURL:      strings.TrimRight(cfg.BaseURL, "/"),
		token:        cfg.Token,
		organization: cfg.Organization,
		userAgent:    cfg.UserAgent,
		httpClient:   cfg.HTTPClient,
		maxAttempts:  4,
		backoff:      cfg.Backoff,
	}
	if c.baseURL == "" {
		c.baseURL = DefaultBaseURL
	}
	if c.userAgent == "" {
		c.userAgent = "terraform-provider-turso"
	}
	if c.httpClient == nil {
		c.httpClient = &http.Client{Timeout: 60 * time.Second}
	}
	if c.backoff == 0 {
		c.backoff = time.Second
	}
	return c, nil
}

// Organization returns the organization slug the client works in.
func (c *Client) Organization() string {
	return c.organization
}

// APIError is an error response from the Platform API: any status of 400 or
// above. Message is the "error" field Turso puts in the JSON body.
type APIError struct {
	StatusCode int
	Message    string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("turso API: %d %s: %s", e.StatusCode, http.StatusText(e.StatusCode), e.Message)
}

// IsNotFound reports whether err is a 404 from the API: the database or
// group does not exist (any more).
func IsNotFound(err error) bool {
	var apiErr *APIError
	return errors.As(err, &apiErr) && apiErr.StatusCode == http.StatusNotFound
}

// IsForbidden reports whether err is a 403 from the API: the token isn't
// allowed to do this. Turso answers 403 when a group-scoped token calls an
// organization-level endpoint, and when deleting a delete-protected
// database.
func IsForbidden(err error) bool {
	var apiErr *APIError
	return errors.As(err, &apiErr) && apiErr.StatusCode == http.StatusForbidden
}

// orgPath builds a path under /v1/organizations/{organization}/, escaping
// every segment, so a name can never smuggle in a "/" or "?".
func (c *Client) orgPath(segments ...string) string {
	escaped := make([]string, 0, len(segments)+3)
	escaped = append(escaped, "v1", "organizations", url.PathEscape(c.organization))
	for _, s := range segments {
		escaped = append(escaped, url.PathEscape(s))
	}
	return "/" + strings.Join(escaped, "/")
}

// do sends one API request and decodes the JSON response into out (unless
// out is nil).
//
// It retries when retrying is safe:
//   - 429 Too Many Requests, for any method: Turso refused the request
//     without doing it;
//   - 5xx and network errors, for every method except POST: GET, PATCH and
//     DELETE give the same result when repeated, while repeating a POST that
//     the server may have done already could, say, create a database twice.
func (c *Client) do(ctx context.Context, method, path string, query url.Values, body, out any) error {
	var payload []byte
	if body != nil {
		var err error
		if payload, err = json.Marshal(body); err != nil {
			return fmt.Errorf("turso: encoding request body: %w", err)
		}
	}

	target := c.baseURL + path
	if len(query) > 0 {
		target += "?" + query.Encode()
	}

	wait := c.backoff
	for attempt := 1; ; attempt++ {
		retryAfter, err := c.doOnce(ctx, method, target, payload, out)
		if err == nil {
			return nil
		}

		retryable := retryAfter >= 0 && (isTooManyRequests(err) || method != http.MethodPost)
		if !retryable || attempt == c.maxAttempts {
			return err
		}

		// Honor the server's Retry-After when it sends one.
		delay := wait
		if retryAfter > 0 {
			delay = retryAfter
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(delay):
		}
		wait *= 2
	}
}

// doOnce makes a single attempt. Besides the error it returns how long to
// wait before retrying: a negative duration means "don't retry", zero means
// "use the usual backoff", and a positive one comes from Retry-After.
func (c *Client) doOnce(ctx context.Context, method, target string, payload []byte, out any) (time.Duration, error) {
	var bodyReader io.Reader
	if payload != nil {
		bodyReader = bytes.NewReader(payload)
	}

	req, err := http.NewRequestWithContext(ctx, method, target, bodyReader)
	if err != nil {
		return -1, fmt.Errorf("turso: building request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", c.userAgent)
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return -1, ctx.Err()
		}
		// A network error: the request may or may not have reached Turso.
		return 0, fmt.Errorf("turso: %s %s: %w", method, req.URL.Path, err)
	}
	defer resp.Body.Close()

	// Read at most 10 MiB: no answer we expect is anywhere near that.
	respBody, err := io.ReadAll(io.LimitReader(resp.Body, 10<<20))
	if err != nil {
		return 0, fmt.Errorf("turso: reading response: %w", err)
	}

	if resp.StatusCode >= 400 {
		apiErr := &APIError{StatusCode: resp.StatusCode, Message: errorMessage(respBody)}
		switch {
		case resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500:
			return retryAfterHeader(resp.Header.Get("Retry-After")), apiErr
		default:
			return -1, apiErr
		}
	}

	if out != nil {
		if err := json.Unmarshal(respBody, out); err != nil {
			return -1, fmt.Errorf("turso: decoding response to %s %s: %w", method, req.URL.Path, err)
		}
	}
	return 0, nil
}

func isTooManyRequests(err error) bool {
	var apiErr *APIError
	return errors.As(err, &apiErr) && apiErr.StatusCode == http.StatusTooManyRequests
}

// errorMessage pulls the "error" field out of an error body, falling back to
// the raw body when it isn't the JSON Turso usually sends.
func errorMessage(body []byte) string {
	var parsed struct {
		Error string `json:"error"`
	}
	if json.Unmarshal(body, &parsed) == nil && parsed.Error != "" {
		return parsed.Error
	}
	msg := strings.TrimSpace(string(body))
	if len(msg) > 500 {
		msg = msg[:500] + "..."
	}
	if msg == "" {
		msg = "(empty response body)"
	}
	return msg
}

// retryAfterHeader reads a Retry-After header given in seconds. Anything
// else (absent, an HTTP date) means "use the usual backoff". Waits are
// capped at a minute, so a confused server can't stall Terraform for long.
func retryAfterHeader(value string) time.Duration {
	seconds, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil || seconds <= 0 {
		return 0
	}
	return min(time.Duration(seconds)*time.Second, time.Minute)
}
