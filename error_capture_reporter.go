package custd

import (
	"context"
	"sync"
	"time"
)

// ErrorReporterStats reports delivery outcomes without exposing errors, Site keys or event content.
type ErrorReporterStats struct {
	Accepted    uint64 `json:"accepted"`
	Rejected    uint64 `json:"rejected"`
	Unavailable uint64 `json:"unavailable"`
	Limited     uint64 `json:"limited"`
	Inflight    int    `json:"inflight"`
	// Waiting counts the reports that wait for another try. They are in none of the counts above yet.
	Waiting int  `json:"waiting"`
	Closed  bool `json:"closed"`
}

// ErrorReporter owns four in-flight sends. A report that got no answer, 429 or 5xx is sent again in the background, at
// most three times, and ten can wait for that. Create one per process/Site, and Close at shutdown.
type ErrorReporter struct {
	config ErrorCaptureConfig
	mu     sync.Mutex
	stats  ErrorReporterStats
	wg     sync.WaitGroup
	ctx    context.Context
	cancel context.CancelFunc
	// closing gives the reports that wait their last try.
	closing chan struct{}
}

func NewErrorReporter(config ErrorCaptureConfig) (*ErrorReporter, error) {
	if _, err := NewErrorCaptureClient(config); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	return &ErrorReporter{config: config, ctx: ctx, cancel: cancel, closing: make(chan struct{})}, nil
}

// Report snapshots the calling stack immediately. True means admitted, not delivered; inspect Stats for delivery.
func (r *ErrorReporter) Report(ctx context.Context, request CaptureExceptionRequest) bool {
	return r.ReportEvent(ctx, r.config.snapshot(joinTrace(ctx, request)))
}

// ReportEvent copies and revalidates relay events. It never waits for network I/O.
func (r *ErrorReporter) ReportEvent(ctx context.Context, event ErrorCaptureEvent) bool {
	if outcome := r.admit(event); outcome != "" {
		return false
	}
	event.Frames = append([]ErrorCaptureFrame(nil), event.Frames...)
	// Request cancellation does not lose an admitted asynchronous report.
	go r.deliver(context.WithoutCancel(ctx), event)
	return true
}

// CaptureEvent returns confirmed collector acceptance for an optional relay request.
// It shares the four-send ceiling with Report and returns limited immediately when busy. WillResend says that this try
// failed and that the reporter goes on with the report, so the caller does not have to.
func (r *ErrorReporter) CaptureEvent(ctx context.Context, event ErrorCaptureEvent) ErrorCaptureResult {
	if outcome := r.admit(event); outcome != "" {
		return ErrorCaptureResult{Outcome: outcome}
	}
	return r.deliver(ctx, event)
}

func (r *ErrorReporter) admit(event ErrorCaptureEvent) ErrorCaptureOutcome {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.stats.Closed || r.stats.Inflight >= 4 {
		r.stats.Limited++
		return ErrorCaptureLimited
	}
	if !validErrorCaptureEvent(event) {
		r.stats.Rejected++
		return ErrorCaptureRejected
	}
	r.stats.Inflight++
	r.wg.Add(1)
	return ""
}

func (r *ErrorReporter) deliver(ctx context.Context, event ErrorCaptureEvent) ErrorCaptureResult {
	defer r.wg.Done()
	sendCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	stop := context.AfterFunc(r.ctx, cancel)
	defer stop()
	// Every try has the same ID and time, so Custd knows a report that it already has.
	eventID, err := newCaptureEventID(event.EventID)
	result := ErrorCaptureResult{Outcome: ErrorCaptureUnavailable}
	if err == nil {
		event.EventID, event.capturedAt = eventID, time.Now()
		result = r.send(sendCtx, event)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.stats.Inflight--
	result.WillResend = !r.stats.Closed && r.scheduleResend(event, result)
	if !result.WillResend {
		r.count(result.Outcome)
	}
	return result
}

// count adds how a report ended. The caller holds mu.
func (r *ErrorReporter) count(outcome ErrorCaptureOutcome) {
	switch outcome {
	case ErrorCaptureAccepted:
		r.stats.Accepted++
	case ErrorCaptureRejected:
		r.stats.Rejected++
	case ErrorCaptureLimited:
		r.stats.Limited++
	default:
		r.stats.Unavailable++
	}
}

func (r *ErrorReporter) Stats() ErrorReporterStats {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.stats
}

// Close refuses new work, waits for admitted sends, and cancels them if the caller's deadline expires. A report that
// waits for another try gets it now, once, unless the server asked for no request yet.
func (r *ErrorReporter) Close(ctx context.Context) error {
	r.mu.Lock()
	if !r.stats.Closed {
		close(r.closing)
	}
	r.stats.Closed = true
	r.mu.Unlock()
	done := make(chan struct{})
	go func() { r.wg.Wait(); close(done) }()
	select {
	case <-done:
		r.cancel()
		return nil
	case <-ctx.Done():
		r.cancel()
		return ctx.Err()
	}
}
