package custd

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

var traceTestStart = time.Unix(1_798_621_200, 0)

const traceTestKey = "site_tk_Az0_-9bYAz0_-9bYAz0_-9bYAz0_-9bYAz0_-9bYAz0_-9bY"

// traceStub is the clock, the chance and the server of one test. An answer of 0 means that nothing answers.
type traceStub struct {
	mu       sync.Mutex
	now      time.Time
	random   float64
	answer   int
	requests []traceStubRequest
}

type traceStubRequest struct {
	Method, URL string
	Header      http.Header
	Body        string
}

func newTraceStub() *traceStub { return &traceStub{now: traceTestStart, answer: http.StatusAccepted} }

func (s *traceStub) set(now time.Time, random float64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.now, s.random = now, random
}

func (s *traceStub) clock() time.Time {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.now
}

func (s *traceStub) RoundTrip(r *http.Request) (*http.Response, error) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.requests = append(s.requests, traceStubRequest{Method: r.Method, URL: r.URL.String(), Header: r.Header.Clone(), Body: string(body)})
	if s.answer == 0 {
		return nil, errors.New("no network")
	}
	return &http.Response{StatusCode: s.answer, Header: http.Header{"Location": {"https://other.example.test/"}}, Body: http.NoBody, Request: r}, nil
}

func (s *traceStub) tracer(t *testing.T, config TraceConfig) *Tracer {
	t.Helper()
	if config.Key == "" {
		config.Key = traceTestKey
	}
	if config.ServiceName == "" {
		config.ServiceName = "api"
	}
	config.HTTPClient = &http.Client{Transport: s}
	config.Now = s.clock
	tracer, err := NewTracer(config)
	if err != nil {
		t.Fatal(err)
	}
	tracer.random = func() float64 { s.mu.Lock(); defer s.mu.Unlock(); return s.random }
	t.Cleanup(func() { _ = tracer.Close(context.Background()) })
	return tracer
}

// sent waits for the background sender and returns every request that reached the server.
func (s *traceStub) sent(t *testing.T, tracer *Tracer) []traceStubRequest {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := tracer.Flush(ctx); err != nil {
		t.Fatal(err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]traceStubRequest(nil), s.requests...)
}

type sentSpan struct {
	TraceID, SpanID, ParentSpanID, Name string
	Kind                                int
	StartTimeUnixNano, EndTimeUnixNano  string
	Attributes                          []struct {
		Key   string
		Value map[string]any
	}
	Status *struct{ Code int }
}

func (s sentSpan) attribute(key string) any {
	for _, attribute := range s.Attributes {
		if attribute.Key == key {
			for _, value := range attribute.Value {
				return value
			}
		}
	}
	return nil
}

func spansOf(t *testing.T, request traceStubRequest) []sentSpan {
	t.Helper()
	var body struct {
		ResourceSpans []struct{ ScopeSpans []struct{ Spans []sentSpan } }
	}
	if err := json.Unmarshal([]byte(request.Body), &body); err != nil {
		t.Fatal(err)
	}
	return body.ResourceSpans[0].ScopeSpans[0].Spans
}

func readTraceFixture[T any](t *testing.T, name string) T {
	t.Helper()
	var fixture T
	if err := json.Unmarshal(readContractFixture(t, "trace-"+name+".json"), &fixture); err != nil {
		t.Fatal(err)
	}
	return fixture
}

func TestTraceQueryTextHasNoValues(t *testing.T) {
	fixture := readTraceFixture[struct {
		MaxInputBytes, MaxCharacters int
		Cases                        []struct{ Name, System, SQL, Expected string }
	}](t, "sql")
	if fixture.MaxInputBytes != maxSQLInputBytes || fixture.MaxCharacters != maxSQLCharacters {
		t.Fatal("limits differ from the contract")
	}
	for _, tc := range fixture.Cases {
		t.Run(tc.Name, func(t *testing.T) {
			if got := sqlWithoutValues(tc.System, tc.SQL); got != tc.Expected {
				t.Fatalf("got  %q\nwant %q", got, tc.Expected)
			}
		})
	}
}

func TestTraceSettings(t *testing.T) {
	type setting[T any] struct {
		Value    *string
		Expected T
	}
	fixture := readTraceFixture[struct {
		InvalidWarning string
		Keys           []struct {
			Value *string
			Valid bool
		}
		Sample []setting[float64]
		SlowMs []setting[int]
	}](t, "settings")
	// An empty variable and an unset one read the same, so null is set to empty here.
	fromEnv := func(t *testing.T, key, sample, slowMs *string) (*Tracer, error) {
		for name, value := range map[string]*string{"CUSTD_TRACE_KEY": key, "CUSTD_TRACE_SAMPLE": sample, "CUSTD_TRACE_SLOW_MS": slowMs, "CUSTD_API_URL": nil} {
			if value == nil {
				value = new("")
			}
			t.Setenv(name, *value)
		}
		tracer, err := NewTracerFromEnv(TraceConfig{ServiceName: "api"})
		t.Cleanup(func() { _ = tracer.Close(context.Background()) })
		return tracer, err
	}
	for _, tc := range fixture.Keys {
		tracer, err := fromEnv(t, tc.Value, nil, nil)
		if (tracer != nil) != tc.Valid {
			t.Errorf("key %v: tracer %v, error %v", tc.Value, tracer != nil, err)
		}
		if isOff := tc.Value == nil || *tc.Value == ""; !tc.Valid && (err == nil) != isOff {
			t.Errorf("key %v: error %v", tc.Value, err)
		}
		if err != nil && err.Error() != fixture.InvalidWarning {
			t.Errorf("key %v: error %v", tc.Value, err)
		}
		if tc.Valid && tracer.url != "https://custd.com/v1/traces" {
			t.Error(tracer.url)
		}
	}
	for _, tc := range fixture.Sample {
		if tracer, err := fromEnv(t, new(traceTestKey), tc.Value, nil); err != nil || tracer.sample != tc.Expected {
			t.Errorf("sample %v: %v, %v", tc.Value, tracer, err)
		}
	}
	for _, tc := range fixture.SlowMs {
		if tracer, err := fromEnv(t, new(traceTestKey), nil, tc.Value); err != nil || tracer.slow != time.Duration(tc.Expected)*time.Millisecond {
			t.Errorf("slowMs %v: %v, %v", tc.Value, tracer, err)
		}
	}
}

func TestTraceConfigInCode(t *testing.T) {
	t.Setenv("CUSTD_TRACE_KEY", traceTestKey)
	t.Setenv("CUSTD_TRACE_SAMPLE", "0.5")
	t.Setenv("CUSTD_API_URL", "http://localhost:8120")
	tracer, err := NewTracerFromEnv(TraceConfig{ServiceName: "api", Sample: new(0.0), Release: "not a release", Commit: "not a commit"})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tracer.Close(context.Background()) }()
	if tracer.url != "http://localhost:8120/v1/traces" || tracer.sample != 0 || tracer.config.Release != "" || tracer.config.Commit != "" {
		t.Errorf("%+v", tracer.config)
	}
	for name, config := range map[string]TraceConfig{
		"plain text":   {Key: traceTestKey, ServiceName: "api", BaseURL: "http://custd.example.test"},
		"no service":   {Key: traceTestKey},
		"sample":       {Key: traceTestKey, ServiceName: "api", Sample: new(1.5)},
		"slow":         {Key: traceTestKey, ServiceName: "api", SlowMs: -1},
		"no trace key": {ServiceName: "api"},
	} {
		if _, err := NewTracer(config); err == nil || strings.Contains(err.Error(), traceTestKey) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestWhichTracesAreSent(t *testing.T) {
	fixture := readTraceFixture[struct {
		Cases []struct {
			Name, Kind    string
			Sample        float64
			SlowMs        int
			Random        float64
			DurationMs    int
			StatusCode    int
			Failed        bool
			ErrorReported bool
			Expected      struct {
				Sent bool
				Kept *string
			}
		}
	}](t, "decisions")
	for _, tc := range fixture.Cases {
		t.Run(tc.Name, func(t *testing.T) {
			stub := newTraceStub()
			stub.random = tc.Random
			tracer := stub.tracer(t, TraceConfig{Sample: &tc.Sample, SlowMs: tc.SlowMs})
			work := func(ctx context.Context) {
				RecordQuery(ctx, "sqlite", "select 1", stub.clock())
				stub.set(traceTestStart.Add(time.Duration(tc.DurationMs)*time.Millisecond), tc.Random)
				if tc.ErrorReported {
					if _, isKept := ReportTraceError(ctx); !isKept {
						t.Error("an error that is reported has no trace")
					}
				}
			}
			hasFailed := tc.Failed || tc.StatusCode >= 500
			if tc.Kind == "job" {
				_ = tracer.Job(context.Background(), "SendInvoice", func(ctx context.Context) error {
					work(ctx)
					if tc.Failed {
						return errors.New("secret")
					}
					return nil
				})
			} else {
				tracer.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					work(r.Context())
					w.WriteHeader(tc.StatusCode)
				})).ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))
			}
			requests := stub.sent(t, tracer)
			if len(requests) == 1 != tc.Expected.Sent {
				t.Fatalf("sent %d", len(requests))
			}
			if !tc.Expected.Sent {
				return
			}
			spans := spansOf(t, requests[0])
			if len(spans) != 2 || (spans[0].Status != nil) != hasFailed {
				t.Errorf("%+v", spans)
			}
			for _, span := range spans {
				if kept := span.attribute("custd.trace.kept"); (tc.Expected.Kept == nil) != (kept == nil) || (kept != nil && kept != *tc.Expected.Kept) {
					t.Errorf("kept %v", kept)
				}
			}
		})
	}
}

func TestOneProcessKeepsABoundedNumberOfTracesAMinute(t *testing.T) {
	fixture := readTraceFixture[struct {
		KeptPerMinute struct {
			Steps []struct {
				AtMs         int
				Random       float64
				Count        int
				ExpectedSent int
			}
		}
	}](t, "decisions")
	stub := newTraceStub()
	tracer := stub.tracer(t, TraceConfig{})
	before := 0
	for _, step := range fixture.KeptPerMinute.Steps {
		stub.set(traceTestStart.Add(time.Duration(step.AtMs)*time.Millisecond), step.Random)
		withIDs, after := 0, before
		for range step.Count {
			_ = tracer.Job(context.Background(), "job", func(ctx context.Context) error {
				if _, isKept := ReportTraceError(ctx); isKept {
					withIDs++
				}
				return errors.New("failed")
			})
			after = len(stub.sent(t, tracer))
		}
		if sent := after - before; sent != step.ExpectedSent || withIDs != sent {
			t.Errorf("%+v: sent %d, errors with a trace %d", step, sent, withIDs)
		}
		before = after
	}
}

func TestTheLongestQueriesStay(t *testing.T) {
	fixture := readTraceFixture[struct {
		MaxSpans         int
		QueryDurationsMs []int
		Expected         struct {
			KeptQueryIndexes []int
			QueryCount       int
			QueryDurationMs  float64
		}
	}](t, "span-limit")
	stub := newTraceStub()
	tracer := stub.tracer(t, TraceConfig{})
	_ = tracer.Job(context.Background(), "job", func(ctx context.Context) error {
		for index, durationMs := range fixture.QueryDurationsMs {
			// The place of a query is in its name, which stays in the text.
			RecordQuery(ctx, "sqlite", fmt.Sprintf("select q%d", index), stub.clock().Add(-time.Duration(durationMs)*time.Millisecond))
		}
		return nil
	})
	spans := spansOf(t, stub.sent(t, tracer)[0])
	if len(spans) != fixture.MaxSpans || spans[0].attribute("db.query.count") != strconv.Itoa(fixture.Expected.QueryCount) || spans[0].attribute("db.duration_ms") != fixture.Expected.QueryDurationMs {
		t.Fatalf("%d spans, %+v", len(spans), spans[0])
	}
	for i, index := range fixture.Expected.KeptQueryIndexes {
		if got := spans[i+1].attribute("db.query.text"); got != fmt.Sprintf("select q%d", index) {
			t.Fatalf("span %d: %v, want q%d", i+1, got, index)
		}
	}
}

func TestHealthChecksAreNotTraced(t *testing.T) {
	fixture := readTraceFixture[struct{ Skipped, Traced []string }](t, "health-paths")
	stub := newTraceStub()
	tracer := stub.tracer(t, TraceConfig{})
	handler := tracer.Middleware(http.NotFoundHandler())
	for _, path := range fixture.Skipped {
		handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, path, nil))
	}
	if sent := stub.sent(t, tracer); len(sent) != 0 {
		t.Errorf("health checks sent %d traces", len(sent))
	}
	for i, path := range fixture.Traced {
		handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, path, nil))
		if sent := stub.sent(t, tracer); len(sent) != i+1 {
			t.Fatalf("%s is not traced", path)
		}
	}
}

func TestTheCallersTraceGoesOn(t *testing.T) {
	fixture := readTraceFixture[struct {
		Cases []struct {
			Name     string
			Header   *string
			Expected *struct{ TraceID, ParentSpanID string }
		}
	}](t, "parent")
	for _, tc := range fixture.Cases {
		t.Run(tc.Name, func(t *testing.T) {
			stub := newTraceStub()
			tracer := stub.tracer(t, TraceConfig{})
			request := httptest.NewRequest(http.MethodGet, "/", nil)
			if tc.Header != nil {
				request.Header.Set("traceparent", *tc.Header)
			}
			tracer.Middleware(http.NotFoundHandler()).ServeHTTP(httptest.NewRecorder(), request)
			root := spansOf(t, stub.sent(t, tracer)[0])[0]
			if !captureIDPattern.MatchString(root.TraceID) || !captureSpanIDPattern.MatchString(root.SpanID) {
				t.Fatalf("%+v", root)
			}
			if tc.Expected == nil {
				if root.ParentSpanID != "" || (tc.Header != nil && strings.Contains(*tc.Header, root.TraceID)) {
					t.Fatalf("%+v", root)
				}
				return
			}
			if root.TraceID != tc.Expected.TraceID || root.ParentSpanID != tc.Expected.ParentSpanID {
				t.Fatalf("%+v", root)
			}
		})
	}
}

type traceRequestCase struct {
	Name   string
	Config struct {
		BaseURL, Key, ServiceName, Environment, Release, Commit string
		Sample                                                  float64
		SlowMs                                                  int
	}
	Random                             float64
	Traceparent                        string
	NewIDs                             []string
	StartTimeUnixNano, EndTimeUnixNano string
	Queries                            []struct{ System, SQL, StartTimeUnixNano, EndTimeUnixNano string }
	Request                            struct {
		Method, Route, ErrorType string
		StatusCode               int
	}
	Job *struct {
		Name, ErrorType string
		Failed          bool
	}
	MustNotContain []string
	Expected       struct {
		Method, URL string
		Headers     map[string]string
		Body        json.RawMessage
	}
}

func unixNano(t *testing.T, text string) time.Time {
	t.Helper()
	value, err := strconv.ParseInt(text, 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	return time.Unix(0, value)
}

func TestTheWholeTraceRequest(t *testing.T) {
	fixture := readTraceFixture[struct{ Cases []traceRequestCase }](t, "request")
	for _, tc := range fixture.Cases {
		t.Run(tc.Name, func(t *testing.T) {
			stub := newTraceStub()
			tracer := stub.tracer(t, TraceConfig{
				BaseURL: tc.Config.BaseURL, Key: tc.Config.Key, ServiceName: tc.Config.ServiceName, Environment: tc.Config.Environment,
				Release: tc.Config.Release, Commit: tc.Config.Commit, Sample: &tc.Config.Sample, SlowMs: tc.Config.SlowMs,
			})
			ids := tc.NewIDs
			tracer.newID = func(size int) string {
				id := ids[0]
				ids = ids[1:]
				if len(id) != size*2 {
					t.Errorf("%d bytes asked for %s", size, id)
				}
				return id
			}
			stub.set(unixNano(t, tc.StartTimeUnixNano), tc.Random)
			running := tracer.start(tc.Traceparent)
			for _, query := range tc.Queries {
				stub.set(unixNano(t, query.EndTimeUnixNano), tc.Random)
				RecordQuery(withTrace(context.Background(), running), query.System, query.SQL, unixNano(t, query.StartTimeUnixNano))
			}
			stub.set(unixNano(t, tc.EndTimeUnixNano), tc.Random)
			outcome := requestOutcome(tc.Request.Method, tc.Request.Route, tc.Request.StatusCode, tc.Request.ErrorType)
			if tc.Job != nil {
				outcome = jobOutcome(tc.Job.Name, tc.Job.Failed, tc.Job.ErrorType)
			}
			running.finish(outcome, stub.clock())
			requests := stub.sent(t, tracer)
			if len(requests) != 1 || len(ids) != 0 {
				t.Fatalf("%d requests, %d ids left", len(requests), len(ids))
			}
			got := requests[0]
			if got.Method != tc.Expected.Method || got.URL != tc.Expected.URL || !sameJSON(got.Body, string(tc.Expected.Body)) {
				t.Errorf("got  %+v\nwant %s", got, tc.Expected.Body)
			}
			headers := map[string]string{}
			for name := range got.Header {
				headers[name] = got.Header.Get(name)
			}
			if !maps.Equal(headers, tc.Expected.Headers) {
				t.Errorf("headers %v", headers)
			}
			for _, text := range tc.MustNotContain {
				if strings.Contains(got.Body, text) {
					t.Errorf("%q is in the body", text)
				}
			}
		})
	}
}

func TestNothingIsSentForAWhileAfterAFailedSend(t *testing.T) {
	fixture := readTraceFixture[struct {
		Steps []struct {
			AtMs              int
			Answer            int
			ExpectedAttempted bool
		}
	}](t, "send-pause")
	stub := newTraceStub()
	tracer := stub.tracer(t, TraceConfig{Sample: new(1.0)})
	before := 0
	for _, step := range fixture.Steps {
		stub.set(traceTestStart.Add(time.Duration(step.AtMs)*time.Millisecond), 0)
		stub.mu.Lock()
		stub.answer = step.Answer
		stub.mu.Unlock()
		_ = tracer.Job(context.Background(), "job", func(context.Context) error { return nil })
		after := len(stub.sent(t, tracer))
		if (after - before) != map[bool]int{true: 1}[step.ExpectedAttempted] {
			t.Fatalf("%+v: %d attempts", step, after-before)
		}
		before = after
	}
}

func TestAClockThatIsSetBackAndBrokenTextStillGiveAValidTrace(t *testing.T) {
	stub := newTraceStub()
	tracer := stub.tracer(t, TraceConfig{Sample: new(1.0)})
	_ = tracer.Job(context.Background(), "job", func(ctx context.Context) error {
		RecordQuery(ctx, "sqlite", "select \xC3\x28", stub.clock().Add(time.Second))
		stub.set(traceTestStart.Add(-5*time.Second), 0)
		return nil
	})
	spans := spansOf(t, stub.sent(t, tracer)[0])
	for _, span := range spans {
		if span.StartTimeUnixNano != span.EndTimeUnixNano {
			t.Errorf("%+v", span)
		}
	}
	if got := spans[1].attribute("db.query.text"); got != "select \uFFFD(" {
		t.Errorf("%q", got)
	}
}

// JobSnoozeError has the name of the error that River uses to run a job later.
type JobSnoozeError struct{}

func (*JobSnoozeError) Error() string { return "snooze" }

func TestAJobThatWasStoppedOrRunsLaterHasNotFailed(t *testing.T) {
	stopped, stop := context.WithCancel(context.Background())
	stop()
	for name, tc := range map[string]struct {
		ctx       context.Context
		err       error
		hasFailed bool
	}{
		"stopped":               {stopped, fmt.Errorf("query: %w", context.Canceled), false},
		"wrong while stopping":  {stopped, io.ErrUnexpectedEOF, true},
		"cancelled by itself":   {context.Background(), context.Canceled, true},
		"runs later with River": {context.Background(), &JobSnoozeError{}, false},
	} {
		t.Run(name, func(t *testing.T) {
			stub := newTraceStub()
			tracer := stub.tracer(t, TraceConfig{Sample: new(0.0)})
			if err := tracer.Job(tc.ctx, "job", func(context.Context) error { return tc.err }); !errors.Is(err, tc.err) {
				t.Fatal(err)
			}
			if got := len(stub.sent(t, tracer)) == 1; got != tc.hasFailed {
				t.Errorf("kept as a failure: %t", got)
			}
		})
	}
}

func TestJobFailuresReachTheCaller(t *testing.T) {
	stub := newTraceStub()
	tracer := stub.tracer(t, TraceConfig{})
	failure := fmt.Errorf("secret %w", io.ErrUnexpectedEOF)
	if err := tracer.Job(context.Background(), "job", func(context.Context) error { return failure }); !errors.Is(err, failure) {
		t.Fatal(err)
	}
	func() {
		defer func() {
			if got := recover(); got != "secret panic" {
				t.Errorf("the panic became %v", got)
			}
		}()
		_ = tracer.Job(context.Background(), "job", func(context.Context) error { panic("secret panic") })
	}()
	requests := stub.sent(t, tracer)
	if len(requests) != 2 {
		t.Fatalf("%d traces", len(requests))
	}
	for i, errorType := range []string{"wrapError", "string"} {
		root := spansOf(t, requests[i])[0]
		if root.Status == nil || root.attribute("error.type") != errorType || strings.Contains(requests[i].Body, "secret") {
			t.Errorf("%s", requests[i].Body)
		}
	}
}

func TestAJobInsideATraceIsAPartOfIt(t *testing.T) {
	stub := newTraceStub()
	tracer := stub.tracer(t, TraceConfig{Sample: new(1.0)})
	var background context.Context
	inner := func(ctx context.Context) error {
		RecordQuery(ctx, "sqlite", "select 1", stub.clock())
		return nil
	}
	_ = tracer.Job(context.Background(), "outer", func(ctx context.Context) error {
		background = ctx
		return tracer.Job(ctx, "inner", inner)
	})
	// Work that goes on after the trace has ended is a trace of its own.
	_ = tracer.Job(background, "later", inner)
	requests := stub.sent(t, tracer)
	if len(requests) != 2 {
		t.Fatalf("%d traces", len(requests))
	}
	for i, name := range []string{"outer", "later"} {
		if root := spansOf(t, requests[i])[0]; root.Name != name || root.attribute("db.query.count") != "1" {
			t.Errorf("%+v", root)
		}
	}
}

func TestConcurrentRequestsNeverMix(t *testing.T) {
	stub := newTraceStub()
	tracer := stub.tracer(t, TraceConfig{Sample: new(1.0)})
	handler := tracer.Middleware(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		name := r.URL.Query().Get("name")
		SetTraceRoute(r.Context(), name)
		var queries sync.WaitGroup
		for range 5 {
			queries.Go(func() { RecordQuery(r.Context(), "sqlite", "select "+name, stub.clock()) })
		}
		queries.Wait()
	}))
	var requests sync.WaitGroup
	for i := range traceQueueSize {
		requests.Go(func() {
			handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, fmt.Sprintf("/?name=r%d", i), nil))
		})
	}
	requests.Wait()
	for _, request := range stub.sent(t, tracer) {
		spans := spansOf(t, request)
		if len(spans) != 6 {
			t.Fatalf("%d spans", len(spans))
		}
		for _, span := range spans[1:] {
			if span.attribute("db.query.text") != "select "+strings.TrimPrefix(spans[0].Name, "GET ") {
				t.Fatalf("%s has %v", spans[0].Name, span.attribute("db.query.text"))
			}
		}
	}
}

// blockedTransport never answers, as a server that hangs.
type blockedTransport struct{ arrived chan struct{} }

func (b blockedTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	b.arrived <- struct{}{}
	<-r.Context().Done()
	return nil, r.Context().Err()
}

func TestAServerThatHangsHoldsNothingUp(t *testing.T) {
	transport := blockedTransport{arrived: make(chan struct{}, 1)}
	tracer, err := NewTracer(TraceConfig{Key: traceTestKey, ServiceName: "api", Sample: new(1.0), HTTPClient: &http.Client{Transport: transport}})
	if err != nil {
		t.Fatal(err)
	}
	run := func() { _ = tracer.Job(context.Background(), "job", func(context.Context) error { return nil }) }
	run()
	<-transport.arrived
	for range traceQueueSize * 2 {
		run()
	}
	if len(tracer.queue) != traceQueueSize {
		t.Errorf("%d traces wait", len(tracer.queue))
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if err := tracer.Flush(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("flush: %v", err)
	}
	if err := tracer.Close(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("close: %v", err)
	}
	select {
	case <-tracer.done:
	case <-time.After(time.Second):
		t.Fatal("the sender did not stop")
	}
	run()
	if err := errors.Join(tracer.Flush(context.Background()), tracer.Close(context.Background())); err != nil {
		t.Error(err)
	}
}

func TestATraceIsPostedOnceAndARedirectIsNotFollowed(t *testing.T) {
	paths := make(chan string, 10)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths <- r.Method + " " + r.URL.Path + " " + r.Header.Get("Authorization")
		http.Redirect(w, r, "/elsewhere", http.StatusTemporaryRedirect)
	}))
	defer server.Close()
	tracer, err := NewTracer(TraceConfig{Key: traceTestKey, ServiceName: "api", BaseURL: server.URL, Sample: new(1.0)})
	if err != nil {
		t.Fatal(err)
	}
	_ = tracer.Job(context.Background(), "job", func(context.Context) error { return nil })
	if err := tracer.Close(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(paths) != 1 || <-paths != "POST /v1/traces Bearer "+traceTestKey {
		t.Fatal("the trace was not posted exactly once")
	}
}

func TestTracingThatIsOffDoesNothing(t *testing.T) {
	var tracer *Tracer
	next := http.NotFoundHandler()
	if got := tracer.Middleware(next); reflect.ValueOf(got).Pointer() != reflect.ValueOf(next).Pointer() {
		t.Error("the handler is wrapped")
	}
	ran := false
	err := tracer.Job(context.Background(), "job", func(ctx context.Context) error {
		ran = true
		RecordQuery(ctx, "sqlite", "select 1", time.Now())
		SetTraceRoute(ctx, "/")
		if _, isKept := ReportTraceError(ctx); isKept {
			t.Error("a trace without a tracer")
		}
		return nil
	})
	if err != nil || !ran || tracer.Flush(context.Background()) != nil || tracer.Close(context.Background()) != nil {
		t.Error("tracing that is off changed the application")
	}
}

func TestACapturedErrorJoinsItsTrace(t *testing.T) {
	stub := newTraceStub()
	tracer := stub.tracer(t, TraceConfig{})
	bodies := make(chan string, 3)
	server := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		bodies <- string(body)
	}))
	defer server.Close()
	config := ErrorCaptureConfig{BaseURL: server.URL, WriteKey: "site_pk_" + strings.Repeat("a", 48), Environment: "test"}
	reporter, err := NewErrorReporter(config)
	if err != nil {
		t.Fatal(err)
	}
	client, err := NewErrorCaptureClient(config)
	if err != nil {
		t.Fatal(err)
	}
	ownID := strings.Repeat("a", 32)
	_ = tracer.Job(context.Background(), "job", func(ctx context.Context) error {
		client.CaptureException(ctx, CaptureExceptionRequest{Error: io.EOF})
		client.CaptureException(ctx, CaptureExceptionRequest{Error: io.EOF, TraceID: ownID})
		reporter.Report(ctx, CaptureExceptionRequest{Error: io.EOF})
		return reporter.Close(ctx)
	})
	requests := stub.sent(t, tracer)
	if len(requests) != 1 {
		t.Fatalf("%d traces", len(requests))
	}
	root := spansOf(t, requests[0])[0]
	joined := fmt.Sprintf(`{"trace_id":%q,"span_id":%q}`, root.TraceID, root.SpanID)
	for i, want := range []string{joined, fmt.Sprintf(`{"trace_id":%q}`, ownID), joined} {
		if body := <-bodies; !strings.Contains(body, want) {
			t.Errorf("error %d is not in its trace: %s", i, body)
		}
	}
}
