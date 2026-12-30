package custd

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	mathrand "math/rand/v2"
	"net"
	"net/http"
	"sync"
	"time"
)

const (
	// maxKeptTracesPerMinute bounds what one process adds to its sample when everything fails at once.
	maxKeptTracesPerMinute = 120
	// traceQueueSize is how many finished traces wait for the one sender. More are dropped.
	traceQueueSize = 32
	// tracePause is how long nothing is sent after a failed send.
	tracePause          = 30 * time.Second
	traceConnectTimeout = time.Second
	jobSlowFactor       = 10
)

// Tracer collects one trace for each request or job, and sends a sample of them and every one that failed, reported an
// error or was slow. Create one per process, and Close it at shutdown. A nil Tracer is tracing that is off.
//
// Sending happens in the background, once and without a retry. A trace that cannot be sent is lost, and the application
// does not notice.
type Tracer struct {
	config     TraceConfig
	url        string
	sample     float64
	slow       time.Duration
	httpClient *http.Client
	random     func() float64
	newID      func(size int) string

	mu     sync.Mutex
	closed bool
	minute int64
	kept   int

	queue  chan traceWork
	ctx    context.Context
	cancel context.CancelFunc
	done   chan struct{}
	// failedAt is only for the sender.
	failedAt time.Time
}

// traceWork is a trace to send, or a caller of Flush who waits for everything before it.
type traceWork struct {
	trace   *finishedTrace
	flushed chan<- struct{}
}

// NewTracer starts a tracer with the settings in config alone. NewTracerFromEnv also reads the environment.
func NewTracer(config TraceConfig) (*Tracer, error) {
	config, isValid := config.withDefaults()
	if !isValid {
		return nil, fmt.Errorf("custd: invalid trace configuration")
	}
	client := config.HTTPClient
	if client == nil {
		client = &http.Client{Transport: newTraceTransport()}
	}
	ctx, cancel := context.WithCancel(context.Background())
	tracer := &Tracer{
		config:     config,
		url:        config.BaseURL + "/v1/traces",
		sample:     *config.Sample,
		slow:       time.Duration(config.SlowMs) * time.Millisecond,
		httpClient: singleAttemptClient(client),
		random:     mathrand.Float64,
		newID:      newTraceID,
		queue:      make(chan traceWork, traceQueueSize),
		ctx:        ctx,
		cancel:     cancel,
		done:       make(chan struct{}),
	}
	go tracer.sendQueued()
	return tracer, nil
}

func newTraceTransport() *http.Transport {
	return &http.Transport{
		Proxy:               http.ProxyFromEnvironment,
		DialContext:         (&net.Dialer{Timeout: traceConnectTimeout}).DialContext,
		TLSHandshakeTimeout: traceConnectTimeout,
		ForceAttemptHTTP2:   true,
		MaxIdleConns:        1,
		IdleConnTimeout:     30 * time.Second,
	}
}

func newTraceID(size int) string {
	id := make([]byte, size)
	_, _ = rand.Read(id) // It never fails: Go ends the process when the system has no randomness.
	return hex.EncodeToString(id)
}

// Job runs one queued job as a trace of its own, and returns what run returns. Inside a request or another job that is
// still running, it is a part of that one. The name is the kind of job, and never text that can hold a value.
func (t *Tracer) Job(ctx context.Context, name string, run func(context.Context) error) error {
	if t == nil || runningTrace(ctx) != nil {
		return run(ctx)
	}
	job := t.start("")
	hasReturned := false
	var err error
	defer func() {
		if hasReturned {
			job.finish(jobOutcome(name, isJobFailure(ctx, err), errorTypeOf(err)), t.config.Now())
			return
		}
		problem := recover()
		job.finish(jobOutcome(name, true, errorTypeOf(problem)), t.config.Now())
		if problem != nil {
			panic(problem)
		}
	}()
	err = run(withTrace(ctx, job))
	hasReturned = true
	return err
}

// isJobFailure is false for a job that was cancelled from outside, such as when the process stops, and for one that
// asks River to run it later. River's error is known by its name, because the SDK does not depend on River.
func isJobFailure(ctx context.Context, err error) bool {
	if err == nil || errorTypeName(err) == "JobSnoozeError" {
		return false
	}
	return !errors.Is(err, context.Canceled) || !errors.Is(ctx.Err(), context.Canceled)
}

func errorTypeOf(problem any) string {
	if problem == nil {
		return ""
	}
	return errorTypeName(problem)
}

// Flush waits until every trace that ended before this call is sent or dropped, or until ctx ends.
func (t *Tracer) Flush(ctx context.Context) error {
	if t == nil {
		return nil
	}
	flushed := make(chan struct{})
	select {
	case t.queue <- traceWork{flushed: flushed}:
	case <-t.done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
	select {
	case <-flushed:
		return nil
	case <-t.done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Close takes no more traces, sends the ones that wait, and stops. When ctx ends first, the rest is dropped.
func (t *Tracer) Close(ctx context.Context) error {
	if t == nil {
		return nil
	}
	t.mu.Lock()
	t.closed = true
	t.mu.Unlock()
	defer t.cancel()
	return t.Flush(ctx)
}

// start begins a trace. The sampled flag of the caller's traceparent is ignored: callers do not decide what is sent.
func (t *Tracer) start(traceparent string) *trace {
	caller, hasCaller := parseTraceparent(traceparent)
	if !hasCaller {
		caller.TraceID = t.newID(16)
	}
	return &trace{
		tracer:       t,
		ids:          TraceIDs{TraceID: caller.TraceID, SpanID: t.newID(8)},
		parentSpanID: caller.SpanID,
		isSampled:    t.random() < t.sample,
		startedAt:    t.config.Now(),
	}
}

// reserve takes one of this minute's places for a trace outside the sample.
func (t *Tracer) reserve() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	if minute := t.config.Now().Unix() / 60; minute != t.minute {
		t.minute, t.kept = minute, 0
	}
	if t.kept >= maxKeptTracesPerMinute {
		return false
	}
	t.kept++
	return true
}

func (t *Tracer) enqueue(finished *finishedTrace) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.closed {
		return false
	}
	select {
	case t.queue <- traceWork{trace: finished}:
		return true
	default:
		return false
	}
}

func (t *Tracer) sendQueued() {
	defer close(t.done)
	for t.ctx.Err() == nil {
		select {
		case work := <-t.queue:
			if work.trace != nil {
				t.send(work.trace)
			}
			if work.flushed != nil {
				close(work.flushed)
			}
		case <-t.ctx.Done():
		}
	}
}

// send tries once, and not at all for a while after a failure.
func (t *Tracer) send(finished *finishedTrace) {
	// A panic here would end the application.
	defer func() { _ = recover() }()
	now := t.config.Now()
	if sinceFailure := now.Sub(t.failedAt); sinceFailure >= 0 && sinceFailure < tracePause {
		return
	}
	body, err := finished.encode(&t.config, t.newID)
	if err == nil && !t.post(body) {
		t.failedAt = now
	}
}

func (t *Tracer) post(body []byte) bool {
	request, err := http.NewRequestWithContext(t.ctx, http.MethodPost, t.url, bytes.NewReader(body))
	if err != nil {
		return false
	}
	request.Header.Set("Authorization", "Bearer "+t.config.Key)
	request.Header.Set("Content-Type", "application/json")
	response, err := t.httpClient.Do(request)
	if err != nil {
		return false
	}
	defer func() { _ = response.Body.Close() }()
	_, _ = io.CopyN(io.Discard, response.Body, 4096) // A body that is read lets the next trace use the same connection.
	return response.StatusCode >= 200 && response.StatusCode < 300
}
