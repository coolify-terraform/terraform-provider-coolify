package client

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/hashicorp/go-retryablehttp"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

// maxResponseSize limits API response bodies to 10 MB to prevent OOM
// from a malicious or compromised server. One extra byte is read so a
// body that stops exactly on a JSON boundary is not decoded as a short
// document.
const maxResponseSize = 10 << 20

func readLimitedBody(r io.Reader) ([]byte, error) {
	return readLimitedBodyN(r, maxResponseSize)
}

func readLimitedBodyN(r io.Reader, limit int64) ([]byte, error) {
	body, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(body)) > limit {
		return nil, fmt.Errorf("API response exceeds %d bytes", limit)
	}
	return body, nil
}

// Client is the Coolify API client.
type Client struct {
	BaseURL    string
	apiToken   string // unexported: prevents %+v leaking the token
	HTTPClient *http.Client
	UserAgent  string
	// CoolifyVersion is the connected instance's version, read once during
	// provider Configure. Empty when unknown (unit tests, or a Configure that
	// never ran). Most gates treat empty as "assume the newest behaviour".
	// APIEnableRouteAvailable is the exception: empty still reports that
	// POST /api/v1/enable exists, so older unit mocks keep posting it.
	CoolifyVersion    string
	cfAccessClientID  string      // Cloudflare Access CF-Access-Client-Id header
	cfAccessClientSec string      // Cloudflare Access CF-Access-Client-Secret header
	extraHeaders      http.Header // user headers from the provider "headers" attribute
	listCache         listCache
	apiEnableRoute    apiEnableRouteCache
}

// apiEnableRouteCache stores one GET /api/v1/enable probe. Only the CI
// edge version string uses it. Honest versions never read it.
type apiEnableRouteCache struct {
	mu    sync.Mutex
	ready bool
	found bool
}

// listCache is a short-lived, thread-safe cache for GET list responses.
// It prevents redundant API calls when multiple resources with the same
// parent are read during a single plan/apply cycle.
type listCache struct {
	mu      sync.Mutex
	entries map[string]listCacheEntry
	gens    map[string]uint64
}

type listCacheEntry struct {
	data    []byte
	expires time.Time
}

const listCacheTTL = 5 * time.Second

// getCached returns cached response bytes for the given path, or nil if
// the cache is empty or expired.
func (lc *listCache) get(path string) []byte {
	lc.mu.Lock()
	defer lc.mu.Unlock()
	if lc.entries == nil {
		return nil
	}
	e, ok := lc.entries[path]
	if !ok || time.Now().After(e.expires) {
		delete(lc.entries, path)
		return nil
	}
	return e.data
}

// generation returns the current generation for path. set only stores
// when the observed generation still matches.
func (lc *listCache) generation(path string) uint64 {
	lc.mu.Lock()
	defer lc.mu.Unlock()
	if lc.gens == nil {
		return 0
	}
	return lc.gens[path]
}

// set stores response bytes in the cache with a TTL. If gen does not
// match the current generation, the write is ignored so a stale in-flight
// GET cannot refill the cache after invalidate.
func (lc *listCache) set(path string, data []byte, gen uint64) {
	lc.mu.Lock()
	defer lc.mu.Unlock()
	if lc.gens != nil && lc.gens[path] != gen {
		return
	}
	if lc.entries == nil {
		lc.entries = make(map[string]listCacheEntry)
	}
	lc.entries[path] = listCacheEntry{data: data, expires: time.Now().Add(listCacheTTL)}
}

// invalidate removes a cache entry (called after mutating operations)
// and bumps the path generation so in-flight GETs cannot set stale data.
func (lc *listCache) invalidate(path string) {
	lc.mu.Lock()
	defer lc.mu.Unlock()
	if lc.gens == nil {
		lc.gens = make(map[string]uint64)
	}
	lc.gens[path]++
	delete(lc.entries, path)
}

// RetryConfig holds user-configurable retry and TLS settings.
type RetryConfig struct {
	Attempts          int
	MinWait           time.Duration
	MaxWait           time.Duration
	RequestTimeout    time.Duration // per attempt; zero uses defaultAttemptTimeout
	CACert            string        // PEM-encoded CA certificate to trust
	Insecure          bool          // Skip TLS certificate verification
	ClientCert        string        // PEM client certificate for mutual TLS
	ClientKey         string        // PEM private key for ClientCert
	TLSServerName     string        // certificate name and SNI, when it differs from the URL host
	Proxy             func(*http.Request) (*url.URL, error)
	CFAccessClientID  string // Cloudflare Access client ID header
	CFAccessClientSec string // Cloudflare Access client secret header
	// Headers are added to every request, before the headers the provider
	// sets itself. Check them with ValidateHeaders first.
	Headers map[string]string
}

// New creates a new Coolify API client.
func New(baseURL, apiToken string, opts ...RetryConfig) *Client {
	var cfg RetryConfig
	if len(opts) > 0 {
		cfg = opts[0]
	}
	rc := retryablehttp.NewClient()
	rc.RetryMax = 3
	if cfg.Attempts > 0 {
		rc.RetryMax = cfg.Attempts
	}
	if cfg.MinWait > 0 {
		rc.RetryWaitMin = cfg.MinWait
	}
	if cfg.MaxWait > 0 {
		rc.RetryWaitMax = cfg.MaxWait
	}
	rc.CheckRetry = shouldRetry
	rc.ErrorHandler = retriesExhaustedHandler
	rc.Logger = retryablehttp.LeveledLogger(&retryLogger{})

	// Configure the transport before StandardClient() so the retry transport
	// wraps it. Setting httpClient.Transport after StandardClient() would
	// overwrite the retry layer. newTransport keeps the environment proxy
	// and HTTP/2 on every path, including ca_cert and insecure.
	transport, err := newTransport(cfg)
	if err != nil {
		transport = failureTransport{err: err}
	}
	rc.HTTPClient.Transport = transport

	// Set timeout on the inner HTTP client so it applies per-attempt, not
	// across the entire retry chain. The outer operation-level context
	// (e.g., resource Create timeouts) provides the overall ceiling.
	rc.HTTPClient.Timeout = attemptTimeout(cfg)
	httpClient := rc.StandardClient()

	c := &Client{
		BaseURL:           baseURL,
		apiToken:          apiToken,
		HTTPClient:        httpClient,
		UserAgent:         "terraform-provider-coolify",
		cfAccessClientID:  cfg.CFAccessClientID,
		cfAccessClientSec: cfg.CFAccessClientSec,
		extraHeaders:      extraHeaders(cfg.Headers),
	}
	// retryablehttp follows redirects on its inner client. The outer
	// client sees a redirect only when that inner client returns one.
	rc.HTTPClient.CheckRedirect = c.checkRedirect
	httpClient.CheckRedirect = c.checkRedirect
	return c
}

// extraHeaders copies the user headers into an http.Header. It returns nil
// when there are none, so a client without headers behaves as before.
func extraHeaders(headers map[string]string) http.Header {
	if len(headers) == 0 {
		return nil
	}
	h := make(http.Header, len(headers))
	for name, value := range headers {
		h.Set(name, value)
	}
	return h
}

// setCommonHeaders sets the user headers, then Authorization, User-Agent,
// and optional Cloudflare Access headers. The provider's own headers are
// set last, so a user header can never replace them.
func (c *Client) setCommonHeaders(req *http.Request) {
	for name, values := range c.extraHeaders {
		req.Header[name] = append([]string(nil), values...)
	}
	req.Header.Set("Authorization", "Bearer "+c.apiToken)
	req.Header.Set("User-Agent", c.UserAgent)
	if c.cfAccessClientID != "" {
		req.Header.Set("CF-Access-Client-Id", c.cfAccessClientID)
	}
	if c.cfAccessClientSec != "" {
		req.Header.Set("CF-Access-Client-Secret", c.cfAccessClientSec)
	}
}

// GetVersion returns the Coolify instance version string.
func (c *Client) GetVersion(ctx context.Context) (string, error) {
	return c.doText(ctx, "/api/v1/version")
}

// GetHealth returns the Coolify instance health status string.
func (c *Client) GetHealth(ctx context.Context) (string, error) {
	return c.doText(ctx, "/api/v1/health")
}

// bodyLooksLikeHTML reports whether a 2xx text body is an HTML page.
// Trimmed text that starts with "<" is HTML. Content-Type is ignored
// because /api/v1/version may be text/html with a plain version string.
func bodyLooksLikeHTML(text string) bool {
	return strings.HasPrefix(strings.TrimSpace(text), "<")
}

// doText performs a GET request and returns the response body as a trimmed
// string. Handles both plain text and JSON-encoded string responses.
// An empty body is an unknown value (unit tests, and a version the server
// did not report). HTML is an error, and that error does not include the body.
func (c *Client) doText(ctx context.Context, path string) (string, error) {
	ctx = withRequestMethod(ctx, http.MethodGet)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.BaseURL+path, nil)
	if err != nil {
		return "", fmt.Errorf("creating request for %s: %w", path, err)
	}
	c.setCommonHeaders(req)
	tflog.Trace(ctx, "API request", map[string]interface{}{
		"method": http.MethodGet, "path": path,
	})

	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("executing request for %s: %w", path, err)
	}
	defer func() { _ = resp.Body.Close() }()

	body, err := readLimitedBody(resp.Body)
	if err != nil {
		return "", fmt.Errorf("reading response for %s: %w", path, err)
	}
	tflog.Trace(ctx, "API response", map[string]interface{}{
		"path": path, "status": resp.StatusCode,
	})
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("api error for %s (status %d): %s", path, resp.StatusCode, extractAPIMessage(body))
	}

	text := strings.TrimSpace(string(body))
	var unquoted string
	if json.Unmarshal(body, &unquoted) == nil {
		text = strings.TrimSpace(unquoted)
	}
	if bodyLooksLikeHTML(text) {
		return "", fmt.Errorf("api error for %s (status %d): HTML response", path, resp.StatusCode)
	}
	return text, nil
}

// EnableAPI enables the Coolify API. Coolify 4.5.0 removed this route.
// Call APIEnableRouteAvailable first.
func (c *Client) EnableAPI(ctx context.Context) error {
	if err := c.do(ctx, http.MethodPost, "/api/v1/enable", nil, nil); err != nil {
		return fmt.Errorf("enabling API: %w", err)
	}
	return nil
}

// APIEnableRouteAvailable reports whether POST /api/v1/enable exists on
// the connected Coolify.
//
// Coolify 4.5.0 removed that route. An empty version still reports true
// and does not send a request. Honest versions at or above 4.5.0 report
// false and do not send a request. The CI edge string "4.3.0" is probed
// with one GET /api/v1/enable: 405, 403, and any 2xx mean the route
// exists; 404 means it is gone. That result is cached. Transport errors
// and any other status, including 5xx, are returned and not cached.
func (c *Client) APIEnableRouteAvailable(ctx context.Context) (bool, error) {
	if c == nil {
		return true, nil
	}
	available, needsProbe := apiEnableRouteWithoutProbe(c.CoolifyVersion)
	if !needsProbe {
		return available, nil
	}
	return c.probeAPIEnableRoute(ctx)
}

func (c *Client) probeAPIEnableRoute(ctx context.Context) (bool, error) {
	c.apiEnableRoute.mu.Lock()
	defer c.apiEnableRoute.mu.Unlock()
	if c.apiEnableRoute.ready {
		return c.apiEnableRoute.found, nil
	}
	found, err := classifyAPIEnableProbe(c.do(ctx, http.MethodGet, "/api/v1/enable", nil, nil))
	if err != nil {
		return false, err
	}
	c.apiEnableRoute.ready = true
	c.apiEnableRoute.found = found
	return found, nil
}

func classifyAPIEnableProbe(err error) (bool, error) {
	if err == nil {
		return true, nil
	}
	if IsNotFound(err) {
		return false, nil
	}
	var status *APIStatusError
	if errors.As(err, &status) {
		switch status.Status {
		case http.StatusMethodNotAllowed, http.StatusForbidden:
			return true, nil
		}
	}
	return false, fmt.Errorf("probing whether POST /api/v1/enable exists: %w", err)
}

// DisableAPI disables the Coolify API.
func (c *Client) DisableAPI(ctx context.Context) error {
	if err := c.do(ctx, http.MethodPost, "/api/v1/disable", nil, nil); err != nil {
		return fmt.Errorf("disabling API: %w", err)
	}
	return nil
}

// EnableMCP enables the Coolify MCP server. Requires a root team (team 0) token.
func (c *Client) EnableMCP(ctx context.Context) error {
	if err := c.do(ctx, http.MethodPost, "/api/v1/mcp/enable", nil, nil); err != nil {
		return fmt.Errorf("enabling MCP server: %w", err)
	}
	return nil
}

// DisableMCP disables the Coolify MCP server. Requires a root team (team 0) token.
func (c *Client) DisableMCP(ctx context.Context) error {
	if err := c.do(ctx, http.MethodPost, "/api/v1/mcp/disable", nil, nil); err != nil {
		return fmt.Errorf("disabling MCP server: %w", err)
	}
	return nil
}

// requestMethodKey stores the HTTP method on the request context so
// CheckRetry can classify transport errors when resp is nil (timeouts).
type requestMethodKey struct{}

// responseHeaderKey lets one caller read response headers without
// changing do's signature. Coolify 4.8 puts the vulnerability total in
// X-Total-Count instead of a pagination object.
type responseHeaderKey struct{}

func withResponseHeaders(ctx context.Context) (context.Context, *http.Header) {
	box := &http.Header{}
	return context.WithValue(ctx, responseHeaderKey{}, box), box
}

func withRequestMethod(ctx context.Context, method string) context.Context {
	return context.WithValue(ctx, requestMethodKey{}, method)
}

func requestMethodFromContext(ctx context.Context, resp *http.Response) string {
	if m, ok := ctx.Value(requestMethodKey{}).(string); ok && m != "" {
		return m
	}
	if resp != nil && resp.Request != nil {
		return resp.Request.Method
	}
	return ""
}

// shouldRetry is the retryablehttp CheckRetry policy.
// 429 retries every method. Transport errors and 5xx retry GET and PATCH
// only; POST/PUT/DELETE must not retry on timeout (duplicate creates).
func shouldRetry(ctx context.Context, resp *http.Response, err error) (bool, error) {
	if err != nil {
		switch requestMethodFromContext(ctx, resp) {
		case http.MethodGet, http.MethodPatch:
			return retryablehttp.DefaultRetryPolicy(ctx, resp, err)
		default:
			return false, nil
		}
	}
	if resp.StatusCode == http.StatusTooManyRequests {
		return true, nil
	}
	if resp.StatusCode >= 500 {
		switch resp.Request.Method {
		case http.MethodGet, http.MethodPatch:
			return true, nil
		default:
			return false, nil
		}
	}
	return false, nil
}

// NotFoundError is returned when the API responds with 404.
type NotFoundError struct {
	Message string
}

func (e *NotFoundError) Error() string { return e.Message }

// IsNotFound reports whether err is a NotFoundError.
func IsNotFound(err error) bool {
	var nf *NotFoundError
	return errors.As(err, &nf)
}

// APIStatusError is returned when the API responds with a non-2xx status
// other than 404 (which uses NotFoundError).
type APIStatusError struct {
	Status  int
	Message string
}

func (e *APIStatusError) Error() string {
	if e == nil {
		return "api status error"
	}
	if e.Message != "" {
		return fmt.Sprintf("status %d: %s", e.Status, e.Message)
	}
	return fmt.Sprintf("status %d", e.Status)
}

// IsBadRequest reports whether err is an APIStatusError with HTTP 400.
func IsBadRequest(err error) bool {
	var apiErr *APIStatusError
	return errors.As(err, &apiErr) && apiErr.Status == http.StatusBadRequest
}

// IsConflict reports whether err is an APIStatusError with HTTP 409.
func IsConflict(err error) bool {
	var apiErr *APIStatusError
	return errors.As(err, &apiErr) && apiErr.Status == http.StatusConflict
}

// IsServerError reports whether err is an APIStatusError with HTTP 500.
func IsServerError(err error) bool {
	var apiErr *APIStatusError
	return errors.As(err, &apiErr) && apiErr.Status == http.StatusInternalServerError
}

// APIMessageContains reports whether err is an APIStatusError whose Message
// contains substr. It does not inspect outer wrap text.
func APIMessageContains(err error, substr string) bool {
	var apiErr *APIStatusError
	if !errors.As(err, &apiErr) {
		return false
	}
	return strings.Contains(apiErr.Message, substr)
}

// ErrRetriesExhausted is wrapped when the retryable HTTP client gives up.
var ErrRetriesExhausted = errors.New("giving up after retries")

// retriesExhaustedHandler marks transport-level retry exhaustion with
// ErrRetriesExhausted so callers can use errors.Is without reading
// err.Error(). When the last attempt produced an HTTP response (typically
// 5xx), that response is returned so doWithStatus can classify it by status.
func retriesExhaustedHandler(resp *http.Response, err error, numTries int) (*http.Response, error) {
	if err != nil {
		if resp != nil && resp.Body != nil {
			_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
			_ = resp.Body.Close()
		}
		return nil, fmt.Errorf("%w: %w", ErrRetriesExhausted, err)
	}
	if resp != nil {
		return resp, nil
	}
	return nil, fmt.Errorf("%w after %d attempts", ErrRetriesExhausted, numTries)
}

func wrapHTTPDoError(method, path string, err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("executing request for %s %s: %w", method, path, err)
}

// do executes an API request, accepting any 2xx status.
func (c *Client) do(ctx context.Context, method, path string, body interface{}, result interface{}) error {
	return c.doWithStatus(ctx, method, path, body, result, 0)
}

// doCachedList performs a GET request with short-lived caching. Repeated
// calls with the same path within the TTL window return cached data
// without hitting the API. Use for List endpoints where multiple
// Terraform resources share the same parent.
func (c *Client) doCachedList(ctx context.Context, path string, result interface{}) error {
	if cached := c.listCache.get(path); cached != nil {
		tflog.Trace(ctx, "API cache hit", map[string]interface{}{"path": path})
		if err := json.Unmarshal(cached, result); err == nil {
			return nil
		}
		// Evict corrupted or type-mismatched entry and fall through to fresh fetch.
		c.listCache.invalidate(path)
	}
	// Snapshot generation after the miss (and any corrupt-entry invalidate)
	// so a later Create/Update invalidate makes this GET's set a no-op.
	gen := c.listCache.generation(path)
	// Make the real API call and capture raw bytes.
	tflog.Trace(ctx, "API request", map[string]interface{}{"method": "GET", "path": path})
	ctx = withRequestMethod(ctx, http.MethodGet)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.BaseURL+path, nil)
	if err != nil {
		return fmt.Errorf("creating request for GET %s: %w", path, err)
	}
	c.setCommonHeaders(req)
	req.Header.Set("Accept", "application/json")

	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return wrapHTTPDoError(http.MethodGet, path, err)
	}
	defer func() { _ = resp.Body.Close() }()

	respBody, err := readLimitedBody(resp.Body)
	if err != nil {
		return fmt.Errorf("reading response body: %w", err)
	}

	tflog.Trace(ctx, "API response", map[string]interface{}{
		"path": path, "status": resp.StatusCode,
		"body": redactJSON(respBody),
	})

	if resp.StatusCode == http.StatusNotFound {
		return &NotFoundError{Message: fmt.Sprintf("resource not found (GET %s): %s", path, extractAPIMessage(respBody))}
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("API returned status %d for GET %s: %w", resp.StatusCode, path, &APIStatusError{
			Status:  resp.StatusCode,
			Message: extractAPIMessage(respBody),
		})
	}

	// Cache only after successful unmarshal to avoid storing malformed data.
	if result != nil {
		if err := json.Unmarshal(respBody, result); err != nil {
			return fmt.Errorf("decoding response: %w", err)
		}
	}
	c.listCache.set(path, respBody, gen)
	return nil
}

// doWithStatus executes an API request. When expectedStatus is non-zero only
// that exact status code is accepted; otherwise any 2xx is accepted.
func (c *Client) doWithStatus(ctx context.Context, method, path string, body interface{}, result interface{}, expectedStatus int) error {
	var reqBody io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return fmt.Errorf("marshaling request body: %w", err)
		}
		reqBody = bytes.NewReader(data)
		tflog.Trace(ctx, "API request", map[string]interface{}{
			"method": method, "path": path,
			"body": redactJSON(data),
		})
	} else {
		tflog.Trace(ctx, "API request", map[string]interface{}{
			"method": method, "path": path,
		})
	}

	ctx = withRequestMethod(ctx, method)
	req, err := http.NewRequestWithContext(ctx, method, c.BaseURL+path, reqBody)
	if err != nil {
		return fmt.Errorf("creating request for %s %s: %w", method, path, err)
	}
	c.setCommonHeaders(req)
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return wrapHTTPDoError(method, path, err)
	}
	defer func() { _ = resp.Body.Close() }()

	respBody, err := readLimitedBody(resp.Body)
	if err != nil {
		return fmt.Errorf("reading response: %w", err)
	}

	tflog.Trace(ctx, "API response", map[string]interface{}{
		"method": method, "path": path,
		"status":       resp.StatusCode,
		"body_excerpt": redactJSON(respBody),
	})

	// Check 404 first, regardless of expectedStatus.
	if resp.StatusCode == http.StatusNotFound {
		return &NotFoundError{Message: fmt.Sprintf("resource not found (%s %s): %s", method, path, extractAPIMessage(respBody))}
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		apiErr := &APIStatusError{Status: resp.StatusCode, Message: extractAPIMessage(respBody)}
		if expectedStatus != 0 && resp.StatusCode != expectedStatus {
			return fmt.Errorf("expected status %d, got %d for %s %s: %w", expectedStatus, resp.StatusCode, method, path, apiErr)
		}
		return fmt.Errorf("api error (status %d) for %s %s: %w", resp.StatusCode, method, path, apiErr)
	}
	if expectedStatus != 0 && resp.StatusCode != expectedStatus {
		return fmt.Errorf("expected status %d, got %d for %s %s: %s", expectedStatus, resp.StatusCode, method, path, extractAPIMessage(respBody))
	}
	if box, ok := ctx.Value(responseHeaderKey{}).(*http.Header); ok && box != nil {
		cloned := resp.Header.Clone()
		*box = cloned
	}

	return finishSuccessBody(method, path, resp.StatusCode, respBody, result)
}

// finishSuccessBody checks a 2xx body. A JSON result rejects an empty body
// and invalid JSON. A nil result accepts an empty body. HTML is an error
// in both cases, and that error does not include the page.
func finishSuccessBody(method, path string, status int, body []byte, result interface{}) error {
	if bodyLooksLikeHTML(string(body)) {
		return fmt.Errorf("api error (status %d) for %s %s: HTML response", status, method, path)
	}
	if result == nil {
		return nil
	}
	if len(body) == 0 {
		return fmt.Errorf("API returned status %d with empty body for %s %s (expected JSON)", status, method, path)
	}
	if err := json.Unmarshal(body, result); err != nil {
		return fmt.Errorf("decoding response: %w", err)
	}
	return nil
}

// sensitiveKeys are JSON field names whose values are redacted in logs.
var sensitiveKeys = map[string]bool{
	"password": true, "private_key": true, "token": true,
	"secret": true, "client_secret": true, "webhook_secret": true,
	"redis_password": true, "postgres_password": true, "mysql_password": true,
	"mysql_root_password": true, "mariadb_password": true,
	"mariadb_root_password": true, "mongo_initdb_root_password": true,
	"clickhouse_admin_password": true, "influxdb_admin_password": true,
	"influxdb_admin_token": true, "dragonfly_password": true,
	"keydb_password": true, "http_basic_auth_password": true,
	"value":              true, // env var payloads use {"key":"DB_PASS","value":"secret"}
	"docker_compose_raw": true, "docker_compose": true,
	"cloud_init_script": true, "dockerfile": true,
	"script":                 true, // cloud-init YAML bodies
	"webhook_url":            true,
	"internal_db_url":        true,
	"logdrain_custom_config": true,
}

// redactJSON replaces sensitive field values with [REDACTED] in a JSON byte
// slice for safe logging. Handles objects, arrays, and nested structures.
// Returns the original string (truncated) if unmarshaling fails.
func redactJSON(data []byte) string {
	var raw interface{}
	if err := json.Unmarshal(data, &raw); err != nil {
		return "[non-JSON body omitted]"
	}
	redactValue(raw)
	out, err := json.Marshal(raw)
	if err != nil {
		return truncateString(string(data), 500)
	}
	return truncateString(string(out), 500)
}

func isSensitiveField(name string) bool {
	lower := strings.ToLower(name)
	if sensitiveKeys[lower] {
		return true
	}
	return strings.Contains(lower, "password") ||
		strings.Contains(lower, "secret") ||
		strings.Contains(lower, "private_key") ||
		strings.Contains(lower, "token") ||
		strings.Contains(lower, "api_key") ||
		strings.Contains(lower, "license_key") ||
		strings.Contains(lower, "user_key") ||
		strings.Contains(lower, "webhook_url") ||
		strings.HasSuffix(lower, "_db_url") ||
		lower == "gotify_url"
}

// mapHasKeyAndSecret reports whether m looks like an S3 credential object
// (both "key" and "secret", case-insensitive). Lone "key" fields are env-var
// names and must not be redacted.
func mapHasKeyAndSecret(m map[string]interface{}) bool {
	hasKey, hasSecret := false, false
	for k := range m {
		switch strings.ToLower(k) {
		case "key":
			hasKey = true
		case "secret":
			hasSecret = true
		}
	}
	return hasKey && hasSecret
}

func redactValue(v interface{}) {
	switch val := v.(type) {
	case map[string]interface{}:
		redactAccessKey := mapHasKeyAndSecret(val)
		for k, child := range val {
			if isSensitiveField(k) || (redactAccessKey && strings.EqualFold(k, "key")) {
				val[k] = "[REDACTED]"
			} else {
				redactValue(child)
			}
		}
	case []interface{}:
		for _, item := range val {
			redactValue(item)
		}
	}
}

// truncateString truncates s to maxLen runes, appending "..." if truncated.
func truncateString(s string, maxLen int) string {
	runes := []rune(s)
	if len(runes) <= maxLen {
		return s
	}
	return string(runes[:maxLen]) + "..."
}

// validParentTypes is the set of allowed parent resource types for compound
// API paths like /api/v1/{parentType}/{parentUUID}/scheduled-tasks.
var validParentTypes = map[string]bool{
	"applications": true,
	"services":     true,
	"databases":    true,
}

func validateParentType(pt string) error {
	if !validParentTypes[pt] {
		return fmt.Errorf("invalid parent type %q: must be one of applications, services, databases", pt)
	}
	return nil
}

// extractAPIMessage attempts to parse a JSON error response from the Coolify
// API and return the human-readable "message" field. Raw response bodies are
// never appended (they may contain secrets or HTML). When an "errors" map is
// present, values for sensitive field names are redacted. 409 domain clashes
// also carry optional "warning" and "conflicts" fields with no errors map.
func extractAPIMessage(body []byte) string {
	var parsed struct {
		Message   string                     `json:"message"`
		Errors    map[string]json.RawMessage `json:"errors"`
		Warning   string                     `json:"warning"`
		Conflicts json.RawMessage            `json:"conflicts"`
	}
	if json.Unmarshal(body, &parsed) != nil || parsed.Message == "" {
		return "API error response omitted"
	}
	msg := parsed.Message
	if len(parsed.Errors) > 0 {
		parts := make([]string, 0, len(parsed.Errors))
		for field, detail := range parsed.Errors {
			if isSensitiveField(field) {
				parts = append(parts, field+": [REDACTED]")
			} else {
				parts = append(parts, field+": "+string(detail))
			}
		}
		msg += " " + strings.Join(parts, "; ")
	}
	if parsed.Warning != "" {
		msg += " " + parsed.Warning
	}
	if len(parsed.Conflicts) > 0 {
		msg += " conflicts: " + truncateString(string(parsed.Conflicts), 500)
	}
	return msg
}

// RetryDelete retries a delete operation with backoff when the error is
// retryable (e.g., resource still has dependents). It returns nil on
// success or NotFound, or the last error after exhausting retries.
func RetryDelete(ctx context.Context, attempts int, delay time.Duration, deleteFn func() error, isRetryable func(error) bool) error {
	for range attempts {
		err := deleteFn()
		if err == nil || IsNotFound(err) {
			return nil
		}
		if !isRetryable(err) {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(delay):
		}
	}
	finalErr := deleteFn()
	if finalErr == nil || IsNotFound(finalErr) {
		return nil
	}
	return finalErr
}

// retryLogger adapts retryablehttp's LeveledLogger to tflog at TRACE level.
// Since retryablehttp doesn't pass context, we log to the background context.
type retryLogger struct{}

func (l *retryLogger) Error(msg string, keysAndValues ...interface{}) {
	tflog.Trace(context.Background(), "[retry] "+msg, toMap(keysAndValues))
}
func (l *retryLogger) Warn(msg string, keysAndValues ...interface{}) {
	tflog.Trace(context.Background(), "[retry] "+msg, toMap(keysAndValues))
}
func (l *retryLogger) Info(msg string, keysAndValues ...interface{}) {
	tflog.Trace(context.Background(), "[retry] "+msg, toMap(keysAndValues))
}
func (l *retryLogger) Debug(msg string, keysAndValues ...interface{}) {
	tflog.Trace(context.Background(), "[retry] "+msg, toMap(keysAndValues))
}

func toMap(keysAndValues []interface{}) map[string]interface{} {
	m := make(map[string]interface{}, len(keysAndValues)/2)
	for i := 0; i+1 < len(keysAndValues); i += 2 {
		if k, ok := keysAndValues[i].(string); ok {
			m[k] = keysAndValues[i+1]
		}
	}
	return m
}

// PollUntilDeleted polls a get function with exponential backoff (500ms to 5s).
// It returns gone=true when the resource is confirmed NotFound. A poll-context
// deadline with the resource still present returns gone=false and that
// deadline error. The first GET runs immediately; later probes wait. getFn
// receives pollCtx so the deadline cancels in-flight GETs.
func PollUntilDeleted(ctx context.Context, getFn func(context.Context) error) (bool, error) {
	pollCtx := ctx
	if _, hasDeadline := ctx.Deadline(); !hasDeadline {
		var cancel context.CancelFunc
		pollCtx, cancel = context.WithTimeout(ctx, 2*time.Minute)
		defer cancel()
	}

	delay := 500 * time.Millisecond
	const maxDelay = 5 * time.Second
	for {
		err := getFn(pollCtx)
		if IsNotFound(err) {
			return true, nil
		}
		if err != nil {
			return false, err
		}
		select {
		case <-pollCtx.Done():
			return false, pollCtx.Err()
		case <-time.After(delay):
		}
		delay *= 2
		if delay > maxDelay {
			delay = maxDelay
		}
	}
}
