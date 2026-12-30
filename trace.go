package custd

import (
	"context"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

// maxQuerySpans leaves room for the request itself, one of the 64 spans.
const maxQuerySpans = 63

// TraceIDs is a place in a trace, as W3C traceparent names it: 32 and 16 lower-case hexadecimal characters.
type TraceIDs struct {
	TraceID string
	SpanID  string
}

var (
	traceparentPattern = regexp.MustCompile(`^([0-9a-f]{2})-([0-9a-f]{32})-([0-9a-f]{16})-[0-9a-f]{2}(-.*)?$`)
	// healthPathPattern matches paths that are asked often and say nothing about how an application runs.
	healthPathPattern = regexp.MustCompile(`^/(?:up/?|metrics/?|(?:health|ready|live)(?:z|/.*)?)$`)
)

func parseTraceparent(header string) (TraceIDs, bool) {
	part := traceparentPattern.FindStringSubmatch(header)
	if part == nil || part[1] == "ff" || (part[1] == "00" && part[4] != "") || strings.Trim(part[2], "0") == "" || strings.Trim(part[3], "0") == "" {
		return TraceIDs{}, false
	}
	return TraceIDs{TraceID: part[2], SpanID: part[3]}, true
}

// trace is one running request or job. It counts every query and holds the longest ones.
type trace struct {
	tracer       *Tracer
	ids          TraceIDs
	parentSpanID string
	isSampled    bool
	startedAt    time.Time

	mu            sync.Mutex
	route         string
	queries       []traceQuery // In the order they ended.
	queryCount    int
	queryTime     time.Duration
	errorReported bool
	isReserved    bool
	hasEnded      bool
	isSent        bool
}

// traceQuery still holds values: only sqlWithoutValues may turn its text into something to send.
type traceQuery struct {
	system, sql string
	startedAt   time.Time
	duration    time.Duration
}

type finishedTrace struct {
	*trace
	outcome traceOutcome
	endedAt time.Time
	kept    string
}

type traceContextKey struct{}

func withTrace(ctx context.Context, running *trace) context.Context {
	return context.WithValue(ctx, traceContextKey{}, running)
}

func traceOf(ctx context.Context) *trace {
	found, _ := ctx.Value(traceContextKey{}).(*trace)
	return found
}

// runningTrace is nil when the trace of ctx has ended, as it has for work that outlives its request.
func runningTrace(ctx context.Context) *trace {
	found := traceOf(ctx)
	if found == nil {
		return nil
	}
	found.mu.Lock()
	defer found.mu.Unlock()
	if found.hasEnded {
		return nil
	}
	return found
}

// RecordQuery adds a query that just ended to the request or job of ctx. Without one it does nothing. System is the
// OpenTelemetry db.system.name, such as postgresql. The values are taken out of query before anything is sent.
//
//	defer custd.RecordQuery(ctx, "postgresql", query, time.Now())
func RecordQuery(ctx context.Context, system, query string, startedAt time.Time) {
	if found := traceOf(ctx); found != nil {
		found.addQuery(system, query, startedAt)
	}
}

// SetTraceRoute names the route of the request of ctx, for a router that sets neither http.Request.Pattern nor anything
// that TraceConfig.RouteFunc can read. Give the template, such as /users/{user}, and never the address.
func SetTraceRoute(ctx context.Context, template string) {
	if found := traceOf(ctx); found != nil {
		found.mu.Lock()
		defer found.mu.Unlock()
		found.route = template
	}
}

// ReportTraceError keeps the trace of ctx because an error was reported in it, also when the request ends well. It
// returns the place of the error in the trace, or false when there is no trace or this minute has no room for it.
// ErrorReporter.Report and ErrorCaptureClient.CaptureException call it for you.
func ReportTraceError(ctx context.Context) (TraceIDs, bool) {
	found := traceOf(ctx)
	if found == nil {
		return TraceIDs{}, false
	}
	return found.reportError()
}

// joinTrace links a captured error to the trace that it happened in.
func joinTrace(ctx context.Context, request CaptureExceptionRequest) CaptureExceptionRequest {
	ids, isKept := ReportTraceError(ctx)
	if isKept && request.TraceID == "" {
		request.TraceID, request.SpanID = ids.TraceID, ids.SpanID
	}
	return request
}

func (t *trace) addQuery(system, sql string, startedAt time.Time) {
	duration := max(t.tracer.config.Now().Sub(startedAt), 0)
	if len(sql) > maxSQLInputBytes {
		sql = strings.Clone(sql[:maxSQLInputBytes]) // So that a large insert does not stay in memory.
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.hasEnded {
		return
	}
	t.queryCount++
	t.queryTime += duration
	if len(t.queries) == maxQuerySpans {
		shortest := 0
		for i := range t.queries {
			if t.queries[i].duration < t.queries[shortest].duration {
				shortest = i
			}
		}
		if duration <= t.queries[shortest].duration {
			return
		}
		t.queries = slices.Delete(t.queries, shortest, shortest+1)
	}
	t.queries = append(t.queries, traceQuery{system: system, sql: sql, startedAt: startedAt, duration: duration})
}

func (t *trace) reportError() (TraceIDs, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.hasEnded {
		return t.ids, t.isSent
	}
	t.errorReported = true
	return t.ids, t.hasRoom()
}

// hasRoom also reserves the place, so that an error never names a trace that another one then takes the place of.
func (t *trace) hasRoom() bool {
	if !t.isSampled && !t.isReserved {
		t.isReserved = t.tracer.reserve()
	}
	return t.isSampled || t.isReserved
}

func (t *trace) finish(outcome traceOutcome, endedAt time.Time) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.hasEnded {
		return
	}
	t.hasEnded = true
	kept := ""
	if !t.isSampled {
		kept = t.reasonToKeep(&outcome, endedAt)
		if kept == "" || !t.hasRoom() {
			return
		}
	}
	t.isSent = t.tracer.enqueue(&finishedTrace{trace: t, outcome: outcome, endedAt: endedAt, kept: kept})
}

// reasonToKeep says why a trace is sent that chance did not pick. Custd leaves these out of rates.
func (t *trace) reasonToKeep(outcome *traceOutcome, endedAt time.Time) string {
	slow := t.tracer.slow
	if outcome.kind == spanKindConsumer {
		slow *= jobSlowFactor
	}
	switch {
	case outcome.hasFailed || t.errorReported:
		return "error"
	case endedAt.Sub(t.startedAt) >= slow:
		return "slow"
	default:
		return ""
	}
}
