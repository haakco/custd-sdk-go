package custd

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"fmt"
	"log"
	mrand "math/rand/v2"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"golang.org/x/oauth2/clientcredentials"
)

const (
	ingestBatchEndpoint = "/api/v1/events/batch"
)

// defaultHTTPTimeout is the timeout applied to the built-in HTTP client
// when no custom HTTPClient is provided.
const defaultHTTPTimeout = 10 * time.Second

// CustdClient sends analytics events to the ingest API.
// custd-structure: allow-methods public SDK facade; ingestion, flush, and admin helpers share client config/lifecycle
// custd-structure: allow-fields public SDK facade; fields keep queue, retry, HTTP, and lifecycle state together
type CustdClient struct {
	Accounting       *AccountingClient
	Admin            *AdminClient
	Alerts           *AlertsClient
	Analytics        *AnalyticsEventClient
	App              *AppClient
	AppHosting       *AppHostingClient
	AppNotifications *AppNotificationsClient
	Dashboards       *DashboardsClient
	Files            *FilesClient
	Measurement      *MeasurementClient
	Parsers          *ParserClient
	ProjectSecrets   *ProjectSecretsClient
	Provisioning     *ProvisioningClient
	Reporting        *ReportingClient
	Reviews          *ReviewsClient
	Schemas          *SchemaRegistryClient
	Storefronts      *StorefrontClient
	Support          *SupportClient
	Workflows        *WorkflowsClient
	config           ClientConfig
	q                *queue
	retrySet         map[int]bool
	mu               sync.Mutex
	ticker           *time.Ticker
	done             chan struct{}
	wg               sync.WaitGroup
	closeOnce        sync.Once
	httpClient       HTTPDoer
	streamClient     HTTPDoer
	streamStall      time.Duration
	rng              *mrand.Rand
	rngMu            sync.Mutex
}

// NewClient creates a new CustdClient with the given configuration.
// Missing fields are filled from DefaultClientConfig.
func NewClient(config *ClientConfig) *CustdClient {
	cfg := applyDefaults(config)
	c := &CustdClient{
		config:       cfg,
		q:            newQueue(cfg.MaxQueueSize),
		retrySet:     retryableStatusSet(cfg.Retry.RetryOnStatuses),
		done:         make(chan struct{}),
		httpClient:   buildTransport(&cfg),
		streamClient: buildStreamTransport(&cfg),
		streamStall:  streamStallTimeout,
		rng:          newSecureRand(),
	}
	c.Accounting = &AccountingClient{client: c}
	c.Admin = newAdminClient(c)
	c.Alerts = &AlertsClient{client: c}
	c.Analytics = newAnalyticsEventClient(c)
	c.AppHosting = &AppHostingClient{client: c}
	c.AppNotifications = &AppNotificationsClient{client: c}
	c.Dashboards = &DashboardsClient{client: c}
	c.Files = &FilesClient{client: c}
	c.Measurement = newMeasurementClient(c)
	c.Parsers = newParserClient(c)
	c.ProjectSecrets = &ProjectSecretsClient{client: c}
	c.Provisioning = newProvisioningClient(c)
	c.Reporting = newReportingClient(c)
	c.Schemas = newSchemaRegistryClient(c)
	c.Storefronts = &StorefrontClient{client: c}
	c.Support = &SupportClient{client: c}
	c.Reviews = &ReviewsClient{client: c}
	c.Workflows = &WorkflowsClient{client: c}
	c.App = newAppClient(c)
	c.startFlusher()
	return c
}

// Track validates and enqueues an event. Triggers a flush when the batch is full.
func (c *CustdClient) Track(ctx context.Context, event *EventEnvelope) error {
	fillEnvelopeDefaults(event)
	if err := ValidateEvent(event); err != nil {
		return err
	}
	applyEnvironmentLabel(event, c.config.Environment)
	queueLen := c.q.enqueue(event)
	if queueLen >= c.config.BatchSize {
		return c.Flush(ctx)
	}
	return nil
}

// Flush sends all queued events to the ingest API.
// The mutex serializes flush operations. The lock is released before network
// I/O so that Track can continue to enqueue events during sends.
func (c *CustdClient) Flush(ctx context.Context) error {
	c.mu.Lock()
	batch := c.q.dequeue(c.config.BatchSize)
	c.mu.Unlock()

	if len(batch) == 0 {
		return nil
	}
	if err := c.sendBatchWithRetry(ctx, batch); err != nil {
		c.q.requeue(batch)
		return err
	}
	return nil
}

// Close flushes remaining events and shuts down the background flusher.
func (c *CustdClient) Close(ctx context.Context) error {
	var flushErr error
	c.closeOnce.Do(func() {
		close(c.done)
		c.wg.Wait()
		if c.ticker != nil {
			c.ticker.Stop()
		}
		flushErr = c.Flush(ctx)
	})
	return flushErr
}

func (c *CustdClient) sendBatchWithRetry(ctx context.Context, events []EventEnvelope) error {
	if err := c.validateTransport(); err != nil {
		return err
	}
	return withRetry(ctx, c.config.Retry, c.rng, &c.rngMu, func() error {
		return c.sendBatch(ctx, events)
	})
}

func (c *CustdClient) validateTransport() error {
	if !isSecureOrLocalHTTP(c.config.BaseURL) {
		return fmt.Errorf("custd: base URL must use https unless it targets localhost")
	}
	if c.config.TokenURL != "" && !isSecureOrLocalHTTP(c.config.TokenURL) {
		return fmt.Errorf("custd: token URL must use https unless it targets localhost")
	}
	return nil
}

func (c *CustdClient) sendBatch(ctx context.Context, events []EventEnvelope) error {
	body, err := json.Marshal(eventBatchRequest{Events: events})
	if err != nil {
		return fmt.Errorf("custd: marshal event batch: %w", err)
	}
	body, gzipped, err := c.maybeCompress(body)
	if err != nil {
		return err
	}
	response, err := c.sendBatchRequest(ctx, body, gzipped)
	if err != nil {
		return err
	}
	return c.checkBatchResponse(response.StatusCode, response.Body, len(events))
}

// maybeCompress gzip-compresses the body when compression is enabled and the
// body meets the configured threshold. It returns the body to send and whether
// it was compressed.
func (c *CustdClient) maybeCompress(body []byte) ([]byte, bool, error) {
	enabled := c.config.CompressionEnabled != nil && *c.config.CompressionEnabled
	if !enabled || len(body) < c.config.CompressionThreshold {
		return body, false, nil
	}
	var buf bytes.Buffer
	w := gzip.NewWriter(&buf)
	if _, err := w.Write(body); err != nil {
		return nil, false, fmt.Errorf("custd: gzip batch body: %w", err)
	}
	if err := w.Close(); err != nil {
		return nil, false, fmt.Errorf("custd: gzip batch body: %w", err)
	}
	return buf.Bytes(), true, nil
}

// sendBatchRequest is the one authenticated batch transport for queued and confirmed sends.
func (c *CustdClient) sendBatchRequest(ctx context.Context, body []byte, gzipped bool) (*bufferedResponse, error) {
	req, err := newHTTPRequest(ctx, &bufferedRequest{
		Method: http.MethodPost, URL: c.batchEndpoint(), Headers: c.headers(gzipped), Body: body,
	})
	if err != nil {
		return nil, err
	}
	response, err := c.httpClient.Do(req)
	if err != nil {
		return nil, newRetryableTransportError(err)
	}
	responseBody, err := readResponseBody(response.Body)
	if err != nil {
		return nil, fmt.Errorf("custd: read batch response: %w", err)
	}
	return &bufferedResponse{StatusCode: response.StatusCode, Body: responseBody, Header: response.Header}, nil
}

// bufferedRequest is one SDK request whose body is already encoded.
type bufferedRequest struct {
	Method  string
	URL     string
	Headers map[string]string
	Body    []byte
}

// bufferedResponse is an answer read whole into memory: every SDK answer except a download.
type bufferedResponse struct {
	StatusCode int
	Body       []byte
	Header     http.Header
}

func newHTTPRequest(ctx context.Context, request *bufferedRequest) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, request.Method, request.URL, bytes.NewReader(request.Body))
	if err != nil {
		return nil, fmt.Errorf("custd: create request: %w", err)
	}
	for key, value := range request.Headers {
		req.Header.Set(key, value)
	}
	return req, nil
}

// send issues one request through transport and returns the unread answer, so a download streams.
func send(ctx context.Context, transport HTTPDoer, request *bufferedRequest) (*http.Response, error) {
	req, err := newHTTPRequest(ctx, request)
	if err != nil {
		return nil, err
	}
	return transport.Do(req)
}

// exchange issues one request through transport and reads the whole answer.
func exchange(ctx context.Context, transport HTTPDoer, request *bufferedRequest) (*bufferedResponse, error) {
	response, err := send(ctx, transport, request)
	if err != nil {
		return nil, err
	}
	body, err := readResponseBody(response.Body)
	if err != nil {
		return nil, fmt.Errorf("read response: %w", err)
	}
	return &bufferedResponse{StatusCode: response.StatusCode, Body: body, Header: response.Header}, nil
}

// exchange issues one request through the client's transport and reads the whole answer.
func (c *CustdClient) exchange(ctx context.Context, request *bufferedRequest) (*bufferedResponse, error) {
	return exchange(ctx, c.httpClient, request)
}

// exchangeChecked is exchange plus the shared answer handling: it records the request id and
// turns a refusal into the server's problem. label names the call in a transport error.
func (c *CustdClient) exchangeChecked(
	ctx context.Context, label string, request *bufferedRequest,
) (ResponseMetadata, []byte, error) {
	response, err := c.exchange(ctx, request)
	if err != nil {
		return ResponseMetadata{}, nil, fmt.Errorf("custd: %s failed: %w", label, err)
	}
	metadata := ResponseMetadata{RequestID: response.Header.Get(requestIDHeader)}
	recordMetadata(ctx, metadata.RequestID)
	if err := c.checkStatus(response.StatusCode, response.Body); err != nil {
		return metadata, nil, err
	}
	return metadata, response.Body, nil
}

// withCredentials is the client's credential headers plus extra, which wins on a clash.
func (c *CustdClient) withCredentials(extra map[string]string) map[string]string {
	headers := c.headers(false)
	for key, value := range extra {
		headers[key] = value
	}
	return headers
}

// checkStatus returns a retryable or non-retryable error for non-2xx status
// codes. It decodes the RFC 9457 problem+json body when present so the
// surfaced error carries the server's type, title, detail, code, and fields.
func (c *CustdClient) checkStatus(statusCode int, body []byte) error {
	if statusCode >= 200 && statusCode < 300 {
		return nil
	}
	retryable := isRetryableStatus(statusCode, c.retrySet)
	if problem := parseProblem(body); problem != nil {
		return newProblemError(statusCode, retryable, problem)
	}
	if retryable {
		return newRetryableError(statusCode)
	}
	return newNonRetryableError(statusCode)
}

func (c *CustdClient) checkBatchResponse(statusCode int, body []byte, sentEventCount int) error {
	if err := c.checkStatus(statusCode, body); err != nil {
		return err
	}
	var response eventBatchResponse
	if len(body) == 0 {
		return nil
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(body, &raw); err != nil {
		return fmt.Errorf("custd: decode batch response: %w", err)
	}
	rawResults, resultsPresent := raw["results"]
	resultsMustMatch := resultsPresent && !bytes.Equal(bytes.TrimSpace(rawResults), []byte("null"))
	if err := json.Unmarshal(body, &response); err != nil {
		return fmt.Errorf("custd: decode batch response: %w", err)
	}
	if resultsMustMatch && len(response.Results) != sentEventCount {
		return &sendError{
			StatusCode: statusCode,
			Message: fmt.Sprintf(
				"custd: batch response result count %d does not match sent event count %d",
				len(response.Results), sentEventCount,
			),
			Retryable: false,
		}
	}
	for i, result := range response.Results {
		if result.EventUUID == "" {
			return &sendError{
				StatusCode: statusCode,
				Message:    fmt.Sprintf("custd: batch response result %d missing eventUuid", i),
				Retryable:  false,
			}
		}
	}
	if !response.Success || hasFailedBatchResult(response.Results) {
		return newBatchRejectionError(statusCode, response.Results)
	}
	return nil
}

func hasFailedBatchResult(results []eventResult) bool {
	for _, result := range results {
		if !result.Success {
			return true
		}
	}
	return false
}

// newBatchRejectionError builds a non-retryable error that names the rejected
// events (uuid, status, reason) so a partial batch failure is diagnosable
// without re-probing the API. The list is capped to keep the message bounded.
func newBatchRejectionError(statusCode int, results []eventResult) *sendError {
	failed := make([]eventResult, 0, len(results))
	for _, r := range results {
		if !r.Success {
			failed = append(failed, r)
		}
	}
	if len(failed) == 0 {
		return &sendError{
			StatusCode: statusCode,
			Message:    fmt.Sprintf("custd: batch request failed with status %d (no per-event results)", statusCode),
			Retryable:  false,
		}
	}
	const maxList = 10
	parts := make([]string, 0, maxList+1)
	for i, r := range failed {
		if i >= maxList {
			break
		}
		parts = append(parts, fmt.Sprintf("%s [status %d] %s", r.EventUUID, r.Status, eventResultDetail(r)))
	}
	if len(failed) > maxList {
		parts = append(parts, fmt.Sprintf("+%d more", len(failed)-maxList))
	}
	return &sendError{
		StatusCode: statusCode,
		Message: fmt.Sprintf("custd: batch rejected %d of %d event(s): %s",
			len(failed), len(results), strings.Join(parts, "; ")),
		Retryable: false,
	}
}

// eventResultDetail renders the problem detail for a rejected per-event result,
// falling back to the problem title or a placeholder when no message is present.
func eventResultDetail(r eventResult) string {
	if r.Error == nil {
		return "no error detail"
	}
	if r.Error.Detail != "" {
		return r.Error.Detail
	}
	if r.Error.Title != "" {
		return r.Error.Title
	}
	if r.Error.Code != "" {
		return "code " + r.Error.Code
	}
	return "no error detail"
}

func (c *CustdClient) batchEndpoint() string {
	return strings.TrimRight(c.config.BaseURL, "/") + ingestBatchEndpoint
}

// headers returns the default request headers. When gzipped is true it sets
// Content-Encoding: gzip to signal a compressed body to the ingest API.
// MetadataRecorder captures the server's request identifier for calls made with a
// context that carries it.
//
// It exists so a caller can keep its own one-document contract — quoting the request
// the server logged — without every SDK method having to return metadata.
type MetadataRecorder struct {
	RequestID string
}

type metadataRecorderKey struct{}

// WithMetadataRecorder returns a context that records the request identifier of every
// answer made under it. A nil recorder leaves the context unchanged.
func WithMetadataRecorder(ctx context.Context, recorder *MetadataRecorder) context.Context {
	if recorder == nil {
		return ctx
	}
	return context.WithValue(ctx, metadataRecorderKey{}, recorder)
}

// recordMetadata stores an answer's request identifier on the context's recorder.
func recordMetadata(ctx context.Context, requestID string) {
	if ctx == nil || requestID == "" {
		return
	}
	if recorder, ok := ctx.Value(metadataRecorderKey{}).(*MetadataRecorder); ok && recorder != nil {
		recorder.RequestID = requestID
	}
}

func (c *CustdClient) headers(gzipped bool) map[string]string {
	headers := map[string]string{
		"Content-Type": "application/json",
		"X-Custd-Sdk":  sdkIdentity,
	}
	if gzipped {
		headers["Content-Encoding"] = "gzip"
	}
	if c.config.APIKey != "" {
		headers["Authorization"] = "Bearer " + c.config.APIKey
	}
	// The audit labels belong to every request this client makes, not only the admin
	// ones: the server credits an operator action from whichever route it arrives on.
	if c.config.ClientLabel != "" {
		headers[clientLabelHeader] = c.config.ClientLabel
	}
	if c.config.CommandLabel != "" {
		headers[commandLabelHeader] = c.config.CommandLabel
	}
	return headers
}

// startFlusher launches a background goroutine that flushes on interval.
func (c *CustdClient) startFlusher() {
	if c.config.FlushInterval <= 0 {
		return
	}
	c.ticker = time.NewTicker(c.config.FlushInterval)
	c.wg.Add(1)
	go c.runFlusher()
}

// runFlusher is the background flush loop.
func (c *CustdClient) runFlusher() {
	defer c.wg.Done()
	for {
		select {
		case <-c.done:
			return
		case <-c.ticker.C:
			if err := c.Flush(context.Background()); err != nil {
				log.Printf("custd: periodic flush failed: %v", err)
			}
		}
	}
}

// applyDefaults fills in zero-value fields from DefaultClientConfig.
func applyDefaults(cfg *ClientConfig) ClientConfig {
	defaults := DefaultClientConfig()
	if cfg == nil {
		return defaults
	}
	if cfg.BatchSize <= 0 {
		cfg.BatchSize = defaults.BatchSize
	}
	if cfg.FlushInterval <= 0 {
		cfg.FlushInterval = defaults.FlushInterval
	}
	if cfg.MaxQueueSize <= 0 {
		cfg.MaxQueueSize = defaults.MaxQueueSize
	}
	if cfg.CompressionEnabled == nil {
		cfg.CompressionEnabled = defaults.CompressionEnabled
	}
	if cfg.CompressionThreshold <= 0 {
		cfg.CompressionThreshold = defaults.CompressionThreshold
	}
	cfg.Retry = applyRetryDefaults(&cfg.Retry, &defaults.Retry)
	return *cfg
}

// buildTransport is the caller's HTTPClient when one is configured, else the SDK's own client.
func buildTransport(cfg *ClientConfig) HTTPDoer {
	if cfg.HTTPClient != nil {
		return cfg.HTTPClient
	}
	return buildHTTPClient(cfg)
}

func buildHTTPClient(cfg *ClientConfig) *http.Client {
	return &http.Client{Timeout: defaultHTTPTimeout, Transport: buildRoundTripper(cfg, http.DefaultTransport)}
}

// buildRoundTripper is base, wrapped in the OAuth client-credentials transport when the config
// names a client.
func buildRoundTripper(cfg *ClientConfig, base http.RoundTripper) http.RoundTripper {
	if cfg.ClientID == "" && cfg.ClientSecret == "" && cfg.TokenURL == "" {
		return base
	}
	oauthCfg := clientcredentials.Config{
		ClientID:     cfg.ClientID,
		ClientSecret: cfg.ClientSecret,
		TokenURL:     cfg.TokenURL,
		Scopes:       cfg.Scopes,
	}
	if cfg.Audience != "" {
		oauthCfg.EndpointParams = url.Values{"audience": {cfg.Audience}}
	}
	return &clientCredentialsTransport{config: oauthCfg, base: base}
}

func isSecureOrLocalHTTP(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return false
	}
	if u.Scheme == "https" {
		return true
	}
	if u.Scheme != "http" {
		return false
	}
	host := u.Hostname()
	return host == "localhost" || host == "host.docker.internal" || net.ParseIP(host).IsLoopback()
}

// applyRetryDefaults fills in zero-value retry fields.
func applyRetryDefaults(cfg, defaults *RetryConfig) RetryConfig {
	if cfg.MaxAttempts <= 0 {
		cfg.MaxAttempts = defaults.MaxAttempts
	}
	if cfg.BaseDelay <= 0 {
		cfg.BaseDelay = defaults.BaseDelay
	}
	if cfg.MaxDelay <= 0 {
		cfg.MaxDelay = defaults.MaxDelay
	}
	if cfg.Jitter <= 0 {
		cfg.Jitter = defaults.Jitter
	}
	if len(cfg.RetryOnStatuses) == 0 {
		cfg.RetryOnStatuses = defaults.RetryOnStatuses
	}
	return *cfg
}
