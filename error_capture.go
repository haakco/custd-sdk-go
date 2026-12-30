package custd

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

const (
	ErrorPlatformGo ErrorPlatform = "go"
)

type ErrorCaptureOutcome string

const (
	ErrorCaptureAccepted    ErrorCaptureOutcome = "accepted"
	ErrorCaptureRejected    ErrorCaptureOutcome = "rejected"
	ErrorCaptureUnavailable ErrorCaptureOutcome = "unavailable"
	ErrorCaptureLimited     ErrorCaptureOutcome = "limited"
)

// CaptureMessageRequest sends an exception-less diagnostic message matching Custd's error-occurred schema.
type CaptureMessageRequest struct {
	Message       string
	Level         string
	CorrelationID string
	UserKeyHash   string
	TraceID       string
	SpanID        string
	Commit        string
	Tags          map[string]string
	Contexts      map[string]map[string]any
	Breadcrumbs   []map[string]any
	Extra         map[string]any
}

// ErrorCaptureEvent is the allowlisted mobile-relay contract. Decode with unknown fields refused at the HTTP boundary.
type ErrorCaptureEvent struct {
	EventID       string              `json:"eventId,omitempty"`
	Platform      ErrorPlatform       `json:"platform"`
	ExceptionType string              `json:"exceptionType"`
	Frames        []ErrorCaptureFrame `json:"frames"`
	Mode          ErrorCaptureMode    `json:"mode"`
	Environment   string              `json:"environment"`
	Release       string              `json:"release,omitempty"`
	CorrelationID string              `json:"correlationId,omitempty"`
	UserKeyHash   string              `json:"userKeyHash,omitempty"`
	// TraceID and SpanID name the W3C trace the error happened in, so Custd can show the request that failed.
	TraceID string `json:"traceId,omitempty"`
	SpanID  string `json:"spanId,omitempty"`
	// Message is an optional scrubbed error message of at most 1024 characters. The relay scrubs it
	// again and drops it unless ErrorCaptureConfig.IncludeErrorMessage is true.
	Message string `json:"message,omitempty"`
	// commit is set only for an error raised in this process, so a relay never adds its own to another build's event.
	commit string
}

// CaptureExceptionRequest reads Error's message only when ErrorCaptureConfig.IncludeErrorMessage is true.
type CaptureExceptionRequest struct {
	Error         any
	Mode          ErrorCaptureMode
	CorrelationID string
	UserKeyHash   string
	// TraceID and SpanID name the W3C trace the error happened in. A malformed value is ignored.
	TraceID string
	SpanID  string
}
type ErrorCaptureResult struct {
	Outcome ErrorCaptureOutcome `json:"outcome"`
	Status  int                 `json:"status,omitempty"`
}
type ErrorCaptureConfig struct {
	BaseURL     string
	WriteKey    string
	Environment string
	Release     string
	// Commit is the 7 to 40 hex character commit this process was built from. It is sent with errors raised in this
	// process, never with relayed events. A malformed value is ignored.
	Commit string
	// RepoRoot is the local folder that code file names are made relative to. Files outside it keep their base name.
	RepoRoot string
	// RepoPath is where RepoRoot lies in the repository, such as "services/api", when it is not the repository's own
	// root. A malformed value is ignored.
	RepoPath            string
	RefillPerMinute     int
	IncludeErrorMessage bool
	Now                 func() time.Time
	HTTPClient          *http.Client
}

var (
	captureCommitPattern      = regexp.MustCompile(`^[0-9a-fA-F]{7,40}$`)
	captureRepoPathPattern    = regexp.MustCompile(`^(?:[A-Za-z0-9_.+\[\]-]+/)*[A-Za-z0-9_.+\[\]-]+$`)
	captureKeyPattern         = regexp.MustCompile(`^site_pk_[A-Za-z0-9_-]{32,128}$`)
	captureEnvironmentPattern = regexp.MustCompile(`^[a-zA-Z0-9._-]{1,64}$`)
	captureReleasePattern     = regexp.MustCompile(`^[a-zA-Z0-9@._+-]{1,200}$`)
	captureTypePattern        = regexp.MustCompile(`^[A-Za-z_$][A-Za-z0-9_$.]{0,127}$`)
	captureFilenamePattern    = regexp.MustCompile(`^(?:[A-Za-z0-9_.+\[\]-]+/)*[A-Za-z0-9_.+\[\]-]{1,128}\.(go|[cm]?js|jsx|tsx?|bundle)$`)
	captureFunctionPattern    = regexp.MustCompile(`^[A-Za-z0-9_.$*/#<>(){}\[\]-]{1,200}$`)
	captureIDPattern          = regexp.MustCompile(`^[a-f0-9]{32}$`)
	captureSpanIDPattern      = regexp.MustCompile(`^[a-f0-9]{16}$`)
	captureUserKeyHashPattern = regexp.MustCompile(`^[a-f0-9]{64}$`)
	captureCorrelationPattern = regexp.MustCompile(`^[0-7][0-9A-HJKMNP-TV-Z]{25}$`)
)

// HashUserKey returns the lowercase SHA-256 hex digest of a trimmed non-empty user key.
func HashUserKey(key string) (string, error) {
	trimmed := strings.TrimSpace(key)
	if trimmed == "" {
		return "", fmt.Errorf("custd: user key must not be empty")
	}
	sum := sha256.Sum256([]byte(trimmed))
	return hex.EncodeToString(sum[:]), nil
}

// NewErrorCaptureConfigFromEnv fills unset BaseURL, WriteKey, and Environment from server env vars.
func NewErrorCaptureConfigFromEnv(overrides ErrorCaptureConfig) (ErrorCaptureConfig, error) {
	cfg := overrides
	if strings.TrimSpace(cfg.WriteKey) == "" {
		cfg.WriteKey = strings.TrimSpace(os.Getenv("CUSTD_ERROR_WRITE_KEY"))
	}
	if cfg.WriteKey == "" {
		return ErrorCaptureConfig{}, fmt.Errorf("custd: CUSTD_ERROR_WRITE_KEY is required")
	}
	if strings.TrimSpace(cfg.BaseURL) == "" {
		cfg.BaseURL = strings.TrimSpace(os.Getenv("CUSTD_API_URL"))
	}
	if strings.TrimSpace(cfg.Environment) == "" {
		cfg.Environment = "production"
	}
	return cfg, nil
}

// NewErrorCaptureClientFromEnv constructs a client from environment defaults with optional overrides.
func NewErrorCaptureClientFromEnv(overrides ErrorCaptureConfig) (*ErrorCaptureClient, error) {
	cfg, err := NewErrorCaptureConfigFromEnv(overrides)
	if err != nil {
		return nil, err
	}
	return NewErrorCaptureClient(cfg)
}

// ErrorCaptureClient is request-scoped with a refilling 20-capture burst bucket and four concurrent sends. It never retries.
type ErrorCaptureClient struct {
	config      ErrorCaptureConfig
	httpClient  *http.Client
	now         func() time.Time
	refillPerNs float64
	mu          sync.Mutex
	tokens      float64
	lastRefill  time.Time
	concurrent  int
}

func NewErrorCaptureClient(config ErrorCaptureConfig) (*ErrorCaptureClient, error) {
	parsed, err := url.Parse(config.BaseURL)
	if err != nil || parsed == nil {
		return nil, fmt.Errorf("custd: invalid error capture configuration")
	}
	local := parsed.Hostname() == "localhost" || parsed.Hostname() == "127.0.0.1" || parsed.Hostname() == "::1" || parsed.Hostname() == "host.docker.internal"
	secureOrLocal := parsed.Scheme == "https" || (parsed.Scheme == "http" && local)
	if parsed.Host == "" || !secureOrLocal || parsed.User != nil || parsed.RawQuery != "" || parsed.ForceQuery || parsed.Fragment != "" || (parsed.Path != "" && parsed.Path != "/") || !captureKeyPattern.MatchString(config.WriteKey) || !captureEnvironmentPattern.MatchString(config.Environment) || (config.Release != "" && !captureReleasePattern.MatchString(config.Release)) {
		return nil, fmt.Errorf("custd: invalid error capture configuration")
	}
	config.BaseURL = parsed.Scheme + "://" + parsed.Host
	transport := http.Client{Timeout: 2 * time.Second}
	if config.HTTPClient != nil {
		transport = *config.HTTPClient
	}
	transport.Jar = nil
	transport.CheckRedirect = func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }
	if transport.Timeout <= 0 || transport.Timeout > 2*time.Second {
		transport.Timeout = 2 * time.Second
	}
	now := config.Now
	if now == nil {
		now = time.Now
	}
	rate := config.RefillPerMinute
	if rate <= 0 {
		rate = 20
	}
	return &ErrorCaptureClient{
		config:      config,
		httpClient:  &transport,
		now:         now,
		refillPerNs: float64(rate) / float64(time.Minute),
		tokens:      20,
		lastRefill:  now(),
	}, nil
}

func (c *ErrorCaptureClient) tryAcquire() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	current := c.now()
	if elapsed := current.Sub(c.lastRefill); elapsed > 0 {
		c.tokens = math.Min(20, c.tokens+float64(elapsed)*c.refillPerNs)
		c.lastRefill = current
	}
	if c.tokens < 1 || c.concurrent >= 4 {
		return false
	}
	c.tokens--
	c.concurrent++
	return true
}

func (c *ErrorCaptureClient) release() {
	c.mu.Lock()
	c.concurrent--
	c.mu.Unlock()
}

func (c *ErrorCaptureClient) CaptureException(ctx context.Context, request CaptureExceptionRequest) ErrorCaptureResult {
	event := c.config.snapshot(request)
	if c.config.IncludeErrorMessage {
		event.Message = scrubErrorMessage(extractErrorMessage(request.Error))
	}
	return c.CaptureEvent(ctx, event)
}

// CaptureMessage sends an exception-less diagnostic message matching Custd's error-occurred schema.
// Messages are opt-in and rejected without sending unless ErrorCaptureConfig.IncludeErrorMessage is true.
func (c *ErrorCaptureClient) CaptureMessage(ctx context.Context, request CaptureMessageRequest) ErrorCaptureResult {
	if !c.config.IncludeErrorMessage || request.Message == "" || (request.UserKeyHash != "" && !captureUserKeyHashPattern.MatchString(request.UserKeyHash)) {
		return ErrorCaptureResult{Outcome: ErrorCaptureRejected}
	}
	scrubbedMessage := scrubErrorMessage(request.Message)
	if scrubbedMessage == "" {
		return ErrorCaptureResult{Outcome: ErrorCaptureRejected}
	}
	if !c.tryAcquire() {
		return ErrorCaptureResult{Outcome: ErrorCaptureLimited}
	}
	defer c.release()
	level := request.Level
	if level == "" {
		level = "info"
	}
	tags := map[string]string{}
	for k, v := range request.Tags {
		tags[k] = v
	}
	if request.CorrelationID != "" && captureCorrelationPattern.MatchString(request.CorrelationID) {
		tags["correlation_id"] = request.CorrelationID
	}
	if captureCommitPattern.MatchString(request.Commit) {
		tags["commit"] = request.Commit
	}
	contexts := map[string]map[string]any{}
	for k, v := range request.Contexts {
		contexts[k] = v
	}
	if captureIDPattern.MatchString(request.TraceID) {
		trace := map[string]any{"trace_id": request.TraceID}
		if captureSpanIDPattern.MatchString(request.SpanID) {
			trace["span_id"] = request.SpanID
		}
		contexts["trace"] = trace
	}
	id, err := newCaptureEventID("")
	if err != nil {
		return ErrorCaptureResult{Outcome: ErrorCaptureUnavailable}
	}
	payload := map[string]any{
		"event_id":    id,
		"timestamp":   c.now().UTC().Format(time.RFC3339Nano),
		"platform":    ErrorPlatformGo,
		"level":       level,
		"message":     scrubbedMessage,
		"environment": c.config.Environment,
		"sdk":         map[string]string{"name": "custd.go", "version": Version},
		"exception":   map[string]any{"values": []any{}},
	}
	if c.config.Release != "" {
		payload["release"] = c.config.Release
	}
	if request.UserKeyHash != "" {
		payload["user"] = map[string]string{"id": request.UserKeyHash}
	}
	if len(tags) > 0 {
		payload["tags"] = tags
	}
	if len(contexts) > 0 {
		payload["contexts"] = contexts
	}
	if len(request.Breadcrumbs) > 0 {
		payload["breadcrumbs"] = map[string]any{"values": request.Breadcrumbs}
	}
	if len(request.Extra) > 0 {
		payload["extra"] = request.Extra
	}
	body, err := c.marshalEnvelope(id, payload)
	if err != nil {
		return ErrorCaptureResult{Outcome: ErrorCaptureUnavailable}
	}
	return c.postEnvelope(ctx, body)
}

// CaptureEvent revalidates relay metadata and builds the collector envelope with this client's private Site key.
func (c *ErrorCaptureClient) CaptureEvent(ctx context.Context, event ErrorCaptureEvent) ErrorCaptureResult {
	if !validErrorCaptureEvent(event) {
		return ErrorCaptureResult{Outcome: ErrorCaptureRejected}
	}
	if !c.tryAcquire() {
		return ErrorCaptureResult{Outcome: ErrorCaptureLimited}
	}
	defer c.release()
	if c.config.IncludeErrorMessage {
		event.Message = scrubErrorMessage(event.Message)
	} else {
		event.Message = ""
	}
	body, err := c.envelope(event)
	if err != nil {
		return ErrorCaptureResult{Outcome: ErrorCaptureUnavailable}
	}
	return c.postEnvelope(ctx, body)
}

func (c *ErrorCaptureClient) postEnvelope(ctx context.Context, body []byte) ErrorCaptureResult {
	if len(body) > 16384 {
		return ErrorCaptureResult{Outcome: ErrorCaptureLimited}
	}
	bounded, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(bounded, http.MethodPost, c.config.BaseURL+"/api/v1/errors/api/1/envelope/", bytes.NewReader(body))
	if err != nil {
		return ErrorCaptureResult{Outcome: ErrorCaptureUnavailable}
	}
	req.Header.Set("Content-Type", "text/plain")
	response, err := c.httpClient.Do(req)
	if err != nil {
		return ErrorCaptureResult{Outcome: ErrorCaptureUnavailable}
	}
	defer func() { _ = response.Body.Close() }()
	outcome := ErrorCaptureRejected
	if response.StatusCode >= 200 && response.StatusCode < 300 {
		outcome = ErrorCaptureAccepted
	}
	return ErrorCaptureResult{Outcome: outcome, Status: response.StatusCode}
}

func validErrorCaptureEvent(event ErrorCaptureEvent) bool {
	if (event.Platform != ErrorPlatformGo && event.Platform != ErrorPlatformJavaScript) || !captureTypePattern.MatchString(event.ExceptionType) || (event.Mode != ErrorCaptureHandled && event.Mode != ErrorCaptureUnhandled) || !captureEnvironmentPattern.MatchString(event.Environment) || (event.Release != "" && !captureReleasePattern.MatchString(event.Release)) || (event.EventID != "" && !captureIDPattern.MatchString(event.EventID)) || (event.CorrelationID != "" && !captureCorrelationPattern.MatchString(event.CorrelationID)) || (event.UserKeyHash != "" && !captureUserKeyHashPattern.MatchString(event.UserKeyHash)) || (event.TraceID != "" && !captureIDPattern.MatchString(event.TraceID)) || (event.SpanID != "" && !captureSpanIDPattern.MatchString(event.SpanID)) || len(event.Frames) > 24 || utf8.RuneCountInString(event.Message) > maxErrorMessageRunes {
		return false
	}
	for _, frame := range event.Frames {
		if !validFramePath(frame.Filename) || (frame.Function != "" && !captureFunctionPattern.MatchString(frame.Function)) || frame.Lineno < 1 || frame.Lineno > 1000000 || (frame.Colno != nil && (*frame.Colno < 0 || *frame.Colno > math.MaxInt32)) {
			return false
		}
	}
	return true
}

func validFramePath(path string) bool {
	if path == "" || len(path) > maxFramePathBytes || path[0] == '/' || path[0] == '\\' {
		return false
	}
	for _, part := range splitSlash(path) {
		if part == ".." || part == "" {
			return false
		}
	}
	return captureFilenamePattern.MatchString(path)
}

func splitSlash(s string) []string {
	var parts []string
	start := 0
	for i := 0; i < len(s); i++ {
		if s[i] == '/' {
			parts = append(parts, s[start:i])
			start = i + 1
		}
	}
	return append(parts, s[start:])
}

func newCaptureEventID(eventID string) (string, error) {
	if eventID != "" {
		return eventID, nil
	}
	var random [16]byte
	if _, err := rand.Read(random[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(random[:]), nil
}

func (c *ErrorCaptureClient) envelope(event ErrorCaptureEvent) ([]byte, error) {
	id, err := newCaptureEventID(event.EventID)
	if err != nil {
		return nil, err
	}
	return c.marshalEnvelope(id, newErrorEnvelopeEvent(id, event))
}

func (c *ErrorCaptureClient) marshalEnvelope(id string, payload any) ([]byte, error) {
	origin, _ := url.Parse(c.config.BaseURL)
	origin.User = url.User(c.config.WriteKey)
	origin.Path = "/api/v1/errors/1"
	header, err := json.Marshal(struct {
		ID  string `json:"event_id"`
		DSN string `json:"dsn"`
	}{id, origin.String()})
	if err != nil {
		return nil, err
	}
	encoded, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	return bytes.Join([][]byte{header, []byte(`{"type":"event"}`), encoded}, []byte("\n")), nil
}
