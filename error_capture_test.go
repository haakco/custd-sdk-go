package custd

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"runtime/debug"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestErrorCaptureSanitizesAndValidatesRelay(t *testing.T) {
	var body string
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if r.URL.Path != "/api/v1/errors/api/1/envelope/" {
			t.Error(r.URL.Path)
		}
		data, err := io.ReadAll(r.Body)
		if err != nil {
			t.Error(err)
		}
		body = string(data)
		w.WriteHeader(http.StatusAccepted)
	}))
	defer server.Close()
	client, err := NewErrorCaptureClient(ErrorCaptureConfig{BaseURL: server.URL, WriteKey: "site_pk_" + strings.Repeat("Az_-", 12), Environment: "test", Release: "vorrent@1.0.0"})
	if err != nil {
		t.Fatal(err)
	}
	result := client.CaptureException(context.Background(), CaptureExceptionRequest{Error: errors.New("password=private"), Mode: ErrorCaptureHandled})
	if result.Outcome != ErrorCaptureAccepted {
		t.Fatalf("%+v", result)
	}
	for _, forbidden := range []string{"password", "private", "/home/", `"value"`, `"request"`} {
		if strings.Contains(body, forbidden) {
			t.Errorf("private field %q in envelope", forbidden)
		}
	}
	if !strings.Contains(body, "error_capture_test.go") || !strings.Contains(body, `"platform":"go"`) {
		t.Error("missing origin stack/platform")
	}
	fixture := readContractFixture(t, "error-capture-relay.json")
	var event ErrorCaptureEvent
	if err := json.Unmarshal(fixture, &event); err != nil {
		t.Fatal(err)
	}
	if result = client.CaptureEvent(context.Background(), event); result.Outcome != ErrorCaptureAccepted {
		t.Fatalf("%+v", result)
	}
	for _, location := range []string{`"+Page.tsx"`, `"[id].tsx"`, `"colno":6301494`} {
		if !strings.Contains(body, location) {
			t.Fatalf("relay dropped code location %q", location)
		}
	}
	for _, unsafe := range []string{"/private/user/screen.js", `private\screen.tsx`, "[id].tsx?token=secret", "user@host.tsx", "%5Bid%5D.tsx"} {
		event.Frames[0].Filename = unsafe
		if result = client.CaptureEvent(context.Background(), event); result.Outcome != ErrorCaptureRejected {
			t.Fatalf("unsafe relay: %+v", result)
		}
	}
	if requests.Load() != 2 {
		t.Fatal("unsafe relay reached collector")
	}
}

func TestErrorCaptureFrameBounds(t *testing.T) {
	event := ErrorCaptureEvent{Platform: ErrorPlatformJavaScript, ExceptionType: "Error", Mode: ErrorCaptureHandled, Environment: "test", Frames: []ErrorCaptureFrame{{Filename: "index.android.bundle", Lineno: 1, Colno: new(int64(2147483647))}}}
	if !validErrorCaptureEvent(event) {
		t.Fatal("maximum signed-32-bit column rejected")
	}
	event.Frames[0].Lineno = 1000001
	if validErrorCaptureEvent(event) {
		t.Fatal("line limit removed")
	}
	event.Frames[0].Lineno = 1
	outsideColumn := int64(2147483648)
	event.Frames[0].Colno = new(int64(int(outsideColumn)))
	if validErrorCaptureEvent(event) {
		t.Fatal("column beyond signed-32-bit bound accepted")
	}
}

func TestErrorCaptureBoundsAndRedirects(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		w.Header().Set("Location", "http://example.invalid/private")
		w.WriteHeader(http.StatusFound)
	}))
	defer server.Close()
	transport := &http.Client{}
	client, err := NewErrorCaptureClient(ErrorCaptureConfig{BaseURL: server.URL, WriteKey: "site_pk_" + strings.Repeat("b", 48), Environment: "test", HTTPClient: transport})
	if err != nil {
		t.Fatal(err)
	}
	for range 20 {
		if got := client.CaptureException(context.Background(), CaptureExceptionRequest{Error: errors.New("secret")}); got.Outcome != ErrorCaptureRejected || got.Status != 302 {
			t.Fatalf("%+v", got)
		}
	}
	if got := client.CaptureException(context.Background(), CaptureExceptionRequest{}); got.Outcome != ErrorCaptureLimited {
		t.Fatal(got)
	}
	if requests.Load() != 20 || transport.CheckRedirect != nil || transport.Timeout != 0 {
		t.Fatal("mutated caller transport or retried")
	}
	if _, err := NewErrorCaptureClient(ErrorCaptureConfig{BaseURL: "http://remote.invalid", WriteKey: "secret", Environment: "test"}); err == nil {
		t.Fatal("invalid config accepted")
	}
}

func TestErrorReporterBoundedOriginAndClose(t *testing.T) {
	arrived := make(chan struct{}, 4)
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { arrived <- struct{}{}; <-release; w.WriteHeader(202) }))
	defer server.Close()
	reporter, err := NewErrorReporter(ErrorCaptureConfig{BaseURL: server.URL, WriteKey: "site_pk_" + strings.Repeat("c", 48), Environment: "test"})
	if err != nil {
		t.Fatal(err)
	}
	for range 4 {
		if !reporter.Report(context.Background(), CaptureExceptionRequest{Error: errors.New("secret")}) {
			t.Fatal("not admitted")
		}
	}
	for range 4 {
		<-arrived
	}
	if reporter.Report(context.Background(), CaptureExceptionRequest{}) {
		t.Fatal("unbounded admission")
	}
	event := ErrorCaptureEvent{Platform: ErrorPlatformJavaScript, ExceptionType: "Error", Frames: []ErrorCaptureFrame{}, Mode: ErrorCaptureHandled, Environment: "test"}
	if result := reporter.CaptureEvent(context.Background(), event); result.Outcome != ErrorCaptureLimited {
		t.Fatal(result)
	}
	stats := reporter.Stats()
	if stats.Inflight != 4 || stats.Limited != 2 {
		t.Fatal(stats)
	}
	close(release)
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := reporter.Close(ctx); err != nil {
		t.Fatal(err)
	}
	stats = reporter.Stats()
	if stats.Accepted != 4 || stats.Inflight != 0 {
		t.Fatal(stats)
	}
	if reporter.Report(context.Background(), CaptureExceptionRequest{}) {
		t.Fatal("closed reporter admitted")
	}
}

func TestErrorReporterSurvivesTwentyActionsAndCancelsClose(t *testing.T) {
	var requests atomic.Int32
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if requests.Add(1) > 20 {
			select {
			case <-r.Context().Done():
			case <-release:
			}
			return
		}
		w.WriteHeader(202)
	}))
	defer server.Close()
	defer close(release)
	reporter, err := NewErrorReporter(ErrorCaptureConfig{BaseURL: server.URL, WriteKey: "site_pk_" + strings.Repeat("d", 48), Environment: "test"})
	if err != nil {
		t.Fatal(err)
	}
	for i := uint64(1); i <= 20; i++ {
		if !reporter.Report(context.Background(), CaptureExceptionRequest{}) {
			t.Fatal("not admitted")
		}
		deadline := time.Now().Add(time.Second)
		for reporter.Stats().Accepted < i {
			if time.Now().After(deadline) {
				t.Fatal("delivery did not finish")
			}
			time.Sleep(time.Millisecond)
		}
	}
	if !reporter.Report(context.Background(), CaptureExceptionRequest{}) {
		t.Fatal("per-process lifetime cutoff")
	}
	deadline := time.Now().Add(time.Second)
	for requests.Load() < 21 {
		if time.Now().After(deadline) {
			t.Fatal("send did not start")
		}
		time.Sleep(time.Millisecond)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := reporter.Close(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("close: %v", err)
	}
	deadline = time.Now().Add(time.Second)
	for reporter.Stats().Inflight != 0 {
		if time.Now().After(deadline) {
			t.Fatal("send not canceled")
		}
		time.Sleep(time.Millisecond)
	}
	if reporter.Stats().Unavailable != 1 {
		t.Fatal(reporter.Stats())
	}
}

func TestErrorReporterRelayReturnsConfirmedOutcome(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusUnauthorized) }))
	defer server.Close()
	reporter, err := NewErrorReporter(ErrorCaptureConfig{BaseURL: server.URL, WriteKey: "site_pk_" + strings.Repeat("e", 48), Environment: "test"})
	if err != nil {
		t.Fatal(err)
	}
	event := ErrorCaptureEvent{Platform: ErrorPlatformJavaScript, ExceptionType: "Error", Frames: []ErrorCaptureFrame{}, Mode: ErrorCaptureHandled, Environment: "test"}
	result := reporter.CaptureEvent(context.Background(), event)
	if result.Outcome != ErrorCaptureRejected || result.Status != http.StatusUnauthorized || reporter.Stats().Rejected != 1 {
		t.Fatal(result, reporter.Stats())
	}
	if err := reporter.Close(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func TestErrorCaptureRefillsBudgetAndSupportsMessageAndRepoFrames(t *testing.T) {
	now := time.Date(2026, 12, 21, 3, 0, 0, 0, time.UTC)
	var lastBody string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		lastBody = string(data)
		w.WriteHeader(http.StatusAccepted)
	}))
	defer server.Close()
	client, err := NewErrorCaptureClient(ErrorCaptureConfig{
		BaseURL:             server.URL,
		WriteKey:            "site_pk_" + strings.Repeat("f", 48),
		Environment:         "test",
		RepoRoot:            "/workspace/app",
		RefillPerMinute:     20,
		IncludeErrorMessage: true,
		Now:                 func() time.Time { return now },
	})
	if err != nil {
		t.Fatal(err)
	}
	for range 20 {
		if got := client.CaptureMessage(context.Background(), CaptureMessageRequest{Message: "ok"}); got.Outcome != ErrorCaptureAccepted {
			t.Fatalf("burst send failed: %+v", got)
		}
	}
	if got := client.CaptureMessage(context.Background(), CaptureMessageRequest{Message: "capped"}); got.Outcome != ErrorCaptureLimited {
		t.Fatalf("expected limited, got %+v", got)
	}
	now = now.Add(6 * time.Second)
	traceID := "0123456789abcdef0123456789abcdef"
	spanID := "0123456789abcdef"
	if got := client.CaptureMessage(context.Background(), CaptureMessageRequest{
		Message: "recovered", Level: "warning", TraceID: traceID, SpanID: spanID, Commit: "abcdef1234567",
	}); got.Outcome != ErrorCaptureAccepted {
		t.Fatalf("refill send failed: %+v", got)
	}
	if !strings.Contains(lastBody, `"message":"recovered"`) || !strings.Contains(lastBody, traceID) || !strings.Contains(lastBody, `"values":[]`) {
		t.Fatalf("unexpected message envelope: %s", lastBody)
	}
	if validFramePath("../secret.go") || validFramePath("/abs/secret.go") {
		t.Fatal("unsafe frame path accepted")
	}
}

func TestFramePathIsRelativeToTheRepository(t *testing.T) {
	tests := []struct{ name, root, repoPath, file, want string }{
		{"no root", "", "", "/workspace/app/main.go", "main.go"},
		{"no root ignores the repository path", "", "api", "/workspace/app/main.go", "main.go"},
		{"inside the root", "/workspace/app/", "", "/workspace/app/services/handler.go", "services/handler.go"},
		{"with a repository path", "/workspace/app", "apps/api/", "/workspace/app/services/handler.go", "apps/api/services/handler.go"},
		{"outside the root", "/workspace/app", "api", "/workspace/app-two/handler.go", "handler.go"},
		{"parent repository path is ignored", "/workspace/app", "../api", "/workspace/app/handler.go", "handler.go"},
		{"absolute repository path is ignored", "/workspace/app", "/api", "/workspace/app/handler.go", "handler.go"},
		{"unsafe folder keeps the base name", "/workspace/app", "api", "/workspace/app/my folder/handler.go", "handler.go"},
		{"long path keeps the base name", "/workspace/app", "api", "/workspace/app/" + strings.Repeat("a/", 130) + "handler.go", "handler.go"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := newFramePaths(test.root, test.repoPath).name(test.file); got != test.want {
				t.Fatalf("got %q, want %q", got, test.want)
			}
		})
	}
}

func TestFrameFunctionKeepsItsReceiverWithoutItsPackage(t *testing.T) {
	tests := []struct{ symbol, packagePath, function string }{
		{"github.com/acme/shop/internal/store.(*Store).Pay.func1", "github.com/acme/shop/internal/store", "(*Store).Pay.func1"},
		{"gopkg.in/yaml%2ev3.Marshal", "gopkg.in/yaml.v3", "Marshal"},
		{"main.(*Set[...]).Add", "main", "(*Set[...]).Add"},
		{"", "", ""},
	}
	for _, test := range tests {
		packagePath, function := splitFunction(test.symbol)
		if packagePath != test.packagePath || function != test.function {
			t.Errorf("%s = %q, %q", test.symbol, packagePath, function)
		}
	}
}

func TestOwnCodeIsToldFromDependenciesAndTheStandardLibrary(t *testing.T) {
	build := newBuildModules(&debug.BuildInfo{Main: debug.Module{Path: "shop/api"}, Deps: []*debug.Module{
		{Path: "github.com/dep/released", Version: "v1.2.3"},
		{Path: "github.com/dep/fork", Version: "v1.0.0", Replace: &debug.Module{Path: "github.com/acme/fork", Version: "v1.0.1"}},
		{Path: "github.com/acme/libs", Version: "v0.0.0", Replace: &debug.Module{Path: "../libs"}},
		{Path: "shop/workspace", Version: "(devel)"},
	}})
	tests := []struct {
		packagePath  string
		inRepository bool
		want         *bool
	}{
		{"main", false, new(true)},
		{"shop/api/internal/store", false, new(true)},
		{"github.com/dep/released/sub", true, new(false)},
		{"github.com/dep/fork", false, new(false)},
		{"github.com/acme/libs/db", true, new(true)},
		{"github.com/acme/libs/db", false, nil},
		{"shop/workspace", true, new(true)},
		{"net/http", false, new(false)},
		{"runtime", true, new(false)},
		{"github.com/unknown/module", true, nil},
	}
	for _, test := range tests {
		if got := build.ownsCode(test.packagePath, test.inRepository); !reflect.DeepEqual(got, test.want) {
			t.Errorf("%s in the repository %t: got %v", test.packagePath, test.inRepository, got)
		}
	}
	if got := buildModules(nil).ownsCode("main", true); got != nil {
		t.Errorf("a program without build information: got %v", *got)
	}
}

func TestRelayedFrameKeepsItsFunctionAndOwnCode(t *testing.T) {
	event := ErrorCaptureEvent{Platform: ErrorPlatformJavaScript, ExceptionType: "Error", Mode: ErrorCaptureHandled, Environment: "test"}
	event.Frames = []ErrorCaptureFrame{{Filename: "src/cases.ts", Lineno: 1, Function: "Object.<anonymous>", InApp: new(true)}, {Filename: "a.js", Lineno: 1, Function: "Case.#close"}}
	if !validErrorCaptureEvent(event) {
		t.Fatal("valid relayed frames refused")
	}
	frames, err := json.Marshal(newErrorEnvelopeEvent("id", event).Exception.Values[0].Stacktrace.Frames)
	if err != nil {
		t.Fatal(err)
	}
	if want := `"in_app":true},{"filename":"a.js","lineno":1,"function":"Case.#close"}]`; !strings.HasSuffix(string(frames), want) {
		t.Fatalf("frames = %s", frames)
	}
}

// captureOwnError sends one error raised here through CaptureException or Report and returns the envelope event.
func captureOwnError(t *testing.T, config ErrorCaptureConfig, useReporter bool) string {
	t.Helper()
	bodies := make(chan string, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		bodies <- strings.Split(string(data), "\n")[2]
		w.WriteHeader(http.StatusAccepted)
	}))
	defer server.Close()
	config.BaseURL, config.WriteKey, config.Environment = server.URL, "site_pk_"+strings.Repeat("c", 48), "test"
	request := CaptureExceptionRequest{Error: errors.New("boom")}
	if !useReporter {
		client, err := NewErrorCaptureClient(config)
		if err != nil {
			t.Fatal(err)
		}
		if got := client.CaptureException(context.Background(), request); got.Outcome != ErrorCaptureAccepted {
			t.Fatalf("%+v", got)
		}
		return <-bodies
	}
	reporter, err := NewErrorReporter(config)
	if err != nil {
		t.Fatal(err)
	}
	if !reporter.Report(context.Background(), request) {
		t.Fatal("report was not admitted")
	}
	if err := reporter.Close(context.Background()); err != nil {
		t.Fatal(err)
	}
	return <-bodies
}

func TestOwnErrorsCarryTheCommitAndRepositoryPath(t *testing.T) {
	root, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	commit := strings.Repeat("0a1b", 10)
	for name, useReporter := range map[string]bool{"CaptureException": false, "Report": true} {
		t.Run(name, func(t *testing.T) {
			event := captureOwnError(t, ErrorCaptureConfig{RepoRoot: root, RepoPath: "sdk-go", Commit: commit}, useReporter)
			if !strings.Contains(event, `"filename":"sdk-go/error_capture_test.go"`) || !strings.Contains(event, `"tags":{"commit":"`+commit+`"}`) {
				t.Fatalf("missing repository path or commit: %s", event)
			}
			if strings.Contains(event, root) || strings.Contains(event, "github.com/") {
				t.Fatalf("local or package path sent: %s", event)
			}
			for _, want := range []string{`"function":"captureOwnError","in_app":true`, `"function":"tRunner","in_app":false`} {
				if !strings.Contains(event, want) {
					t.Fatalf("missing %s: %s", want, event)
				}
			}
			event = captureOwnError(t, ErrorCaptureConfig{Commit: "main"}, useReporter)
			if strings.Contains(event, `"tags"`) {
				t.Fatalf("malformed commit sent: %s", event)
			}
		})
	}
}

func TestRelayedEventNeverCarriesTheRelaysCommit(t *testing.T) {
	var body string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		body = string(data)
		w.WriteHeader(http.StatusAccepted)
	}))
	defer server.Close()
	client, err := NewErrorCaptureClient(ErrorCaptureConfig{BaseURL: server.URL, WriteKey: "site_pk_" + strings.Repeat("c", 48), Environment: "test", RepoPath: "api", Commit: strings.Repeat("a", 40)})
	if err != nil {
		t.Fatal(err)
	}
	event := ErrorCaptureEvent{Platform: ErrorPlatformJavaScript, ExceptionType: "Error", Frames: []ErrorCaptureFrame{{Filename: "app.js", Lineno: 1}}, Mode: ErrorCaptureHandled, Environment: "test"}
	if got := client.CaptureEvent(context.Background(), event); got.Outcome != ErrorCaptureAccepted {
		t.Fatalf("%+v", got)
	}
	if strings.Contains(body, "commit") || !strings.Contains(body, `"filename":"app.js"`) {
		t.Fatalf("relay changed the build of a relayed event: %s", body)
	}
}

func TestCaptureMessageSendsOnlyAWellFormedCommit(t *testing.T) {
	bodies := make(chan string, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		bodies <- string(data)
		w.WriteHeader(http.StatusAccepted)
	}))
	defer server.Close()
	client, err := NewErrorCaptureClient(ErrorCaptureConfig{BaseURL: server.URL, WriteKey: "site_pk_" + strings.Repeat("c", 48), Environment: "test", IncludeErrorMessage: true})
	if err != nil {
		t.Fatal(err)
	}
	for commit, isSent := range map[string]bool{"abcdef1": true, "main": false, "ada@example.test": false} {
		if got := client.CaptureMessage(context.Background(), CaptureMessageRequest{Message: "recovered", Commit: commit}); got.Outcome != ErrorCaptureAccepted {
			t.Fatalf("%+v", got)
		}
		if body := <-bodies; strings.Contains(body, commit) != isSent {
			t.Fatalf("commit %q sent = %v: %s", commit, !isSent, body)
		}
	}
}

func TestErrorCaptureFromEnv(t *testing.T) {
	key := "site_pk_" + strings.Repeat("k", 48)
	t.Setenv("CUSTD_ERROR_WRITE_KEY", "")
	t.Setenv("CUSTD_API_URL", "")
	if _, err := NewErrorCaptureClientFromEnv(ErrorCaptureConfig{}); err == nil || !strings.Contains(err.Error(), "CUSTD_ERROR_WRITE_KEY") {
		t.Fatalf("expected missing write key error, got %v", err)
	}
	t.Setenv("CUSTD_ERROR_WRITE_KEY", key)
	t.Setenv("CUSTD_API_URL", "https://api.example.test")
	client, err := NewErrorCaptureClientFromEnv(ErrorCaptureConfig{})
	if err != nil {
		t.Fatalf("NewErrorCaptureClientFromEnv failed: %v", err)
	}
	if client.config.Environment != "production" || client.config.BaseURL != "https://api.example.test" || client.config.WriteKey != key {
		t.Fatalf("unexpected env config: %+v", client.config)
	}
	override, err := NewErrorCaptureClientFromEnv(ErrorCaptureConfig{Environment: "staging", BaseURL: "https://override.example.test"})
	if err != nil {
		t.Fatalf("override failed: %v", err)
	}
	if override.config.Environment != "staging" || override.config.BaseURL != "https://override.example.test" {
		t.Fatalf("override ignored: %+v", override.config)
	}
}

func TestErrorCaptureOptInMessageScrubbing(t *testing.T) {
	var body string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		body = string(data)
		w.WriteHeader(http.StatusAccepted)
	}))
	defer server.Close()
	raw := "failed for alice@example.test with Bearer eyJhbGciOiJIUzI1NiJ9.abc and site_pk_" + strings.Repeat("x", 32) + " password=supersecret order 123456789012"
	defaultClient, err := NewErrorCaptureClient(ErrorCaptureConfig{BaseURL: server.URL, WriteKey: "site_pk_" + strings.Repeat("m", 48), Environment: "test"})
	if err != nil {
		t.Fatal(err)
	}
	if got := defaultClient.CaptureException(context.Background(), CaptureExceptionRequest{Error: errors.New(raw)}); got.Outcome != ErrorCaptureAccepted {
		t.Fatalf("%+v", got)
	}
	if strings.Contains(body, `"value"`) || strings.Contains(body, `"message"`) || strings.Contains(body, "alice@example.test") {
		t.Fatalf("default config leaked error message: %s", body)
	}
	optInClient, err := NewErrorCaptureClient(ErrorCaptureConfig{BaseURL: server.URL, WriteKey: "site_pk_" + strings.Repeat("m", 48), Environment: "test", IncludeErrorMessage: true})
	if err != nil {
		t.Fatal(err)
	}
	if got := optInClient.CaptureException(context.Background(), CaptureExceptionRequest{Error: errors.New(raw)}); got.Outcome != ErrorCaptureAccepted {
		t.Fatalf("%+v", got)
	}
	lines := strings.Split(body, "\n")
	var event struct {
		Message   string `json:"message"`
		Exception struct {
			Values []struct {
				Value string `json:"value"`
			} `json:"values"`
		} `json:"exception"`
	}
	if err := json.Unmarshal([]byte(lines[2]), &event); err != nil {
		t.Fatal(err)
	}
	scrubbed := event.Exception.Values[0].Value
	if scrubbed == "" || event.Message != scrubbed {
		t.Fatalf("expected matching value/message, got value=%q message=%q", scrubbed, event.Message)
	}
	for _, forbidden := range []string{"alice@example.test", "eyJhbGciOiJIUzI1NiJ9", "site_pk_", "supersecret", "123456789012"} {
		if strings.Contains(scrubbed, forbidden) {
			t.Fatalf("scrubbed message leaked %q: %s", forbidden, scrubbed)
		}
	}
	for _, marker := range []string{"[email]", "[redacted]", "[number]"} {
		if !strings.Contains(scrubbed, marker) {
			t.Fatalf("scrubbed message missing %q: %s", marker, scrubbed)
		}
	}
	longErr := errors.New(strings.Repeat("a", 1500))
	if got := optInClient.CaptureException(context.Background(), CaptureExceptionRequest{Error: longErr}); got.Outcome != ErrorCaptureAccepted {
		t.Fatalf("%+v", got)
	}
	if err := json.Unmarshal([]byte(strings.Split(body, "\n")[2]), &event); err != nil {
		t.Fatal(err)
	}
	if len(event.Exception.Values[0].Value) != 1024 {
		t.Fatalf("expected bounded 1024-char message, got %d", len(event.Exception.Values[0].Value))
	}
}

func TestHashUserKeyAndEnvelopeField(t *testing.T) {
	h1, err := HashUserKey("  alice@example.test  ")
	if err != nil {
		t.Fatal(err)
	}
	h2, err := HashUserKey("alice@example.test")
	if err != nil {
		t.Fatal(err)
	}
	if h1 != h2 || len(h1) != 64 || h1 != strings.ToLower(h1) || strings.Contains(h1, "alice") {
		t.Fatalf("unexpected hash: %q %q", h1, h2)
	}
	abc, err := HashUserKey("abc")
	if err != nil || abc != "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad" {
		t.Fatalf("unexpected SHA-256 vector for abc: %q %v", abc, err)
	}
	if _, err := HashUserKey("   "); err == nil {
		t.Fatal("empty key accepted")
	}
	var body string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		body = string(data)
		w.WriteHeader(http.StatusAccepted)
	}))
	defer server.Close()
	client, err := NewErrorCaptureClient(ErrorCaptureConfig{BaseURL: server.URL, WriteKey: "site_pk_" + strings.Repeat("u", 48), Environment: "test", IncludeErrorMessage: true})
	if err != nil {
		t.Fatal(err)
	}
	if got := client.CaptureException(context.Background(), CaptureExceptionRequest{Error: errors.New("boom"), UserKeyHash: "alice@example.test"}); got.Outcome != ErrorCaptureRejected {
		t.Fatalf("expected non-hex userKeyHash rejected, got %+v", got)
	}
	if got := client.CaptureMessage(context.Background(), CaptureMessageRequest{Message: "hi", UserKeyHash: "NOTHEX"}); got.Outcome != ErrorCaptureRejected {
		t.Fatalf("expected non-hex message userKeyHash rejected, got %+v", got)
	}
	if got := client.CaptureException(context.Background(), CaptureExceptionRequest{Error: errors.New("boom"), UserKeyHash: h1}); got.Outcome != ErrorCaptureAccepted {
		t.Fatalf("%+v", got)
	}
	if !strings.Contains(body, `"user":{"id":"`+h1+`"}`) || strings.Contains(body, "alice@example.test") {
		t.Fatalf("unexpected user envelope: %s", body)
	}
	if got := client.CaptureMessage(context.Background(), CaptureMessageRequest{Message: "hi", UserKeyHash: h1}); got.Outcome != ErrorCaptureAccepted {
		t.Fatalf("%+v", got)
	}
	if !strings.Contains(body, `"user":{"id":"`+h1+`"}`) {
		t.Fatalf("missing user envelope on message: %s", body)
	}
}

func TestCaptureMessageOptInAndScrubbing(t *testing.T) {
	var requests atomic.Int32
	var lastBody string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		data, _ := io.ReadAll(r.Body)
		lastBody = string(data)
		w.WriteHeader(http.StatusAccepted)
	}))
	defer server.Close()

	raw := "failed for alice@example.test with Bearer eyJhbGciOiJIUzI1NiJ9.abc password=supersecret order 123456789012"
	defaultClient, err := NewErrorCaptureClient(ErrorCaptureConfig{
		BaseURL:     server.URL,
		WriteKey:    "site_pk_" + strings.Repeat("n", 48),
		Environment: "test",
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := defaultClient.CaptureMessage(context.Background(), CaptureMessageRequest{Message: raw}); got.Outcome != ErrorCaptureRejected {
		t.Fatalf("default CaptureMessage = %+v, want rejected", got)
	}
	if requests.Load() != 0 {
		t.Fatalf("default CaptureMessage sent %d HTTP requests, want 0", requests.Load())
	}

	optInClient, err := NewErrorCaptureClient(ErrorCaptureConfig{
		BaseURL:             server.URL,
		WriteKey:            "site_pk_" + strings.Repeat("n", 48),
		Environment:         "test",
		IncludeErrorMessage: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := optInClient.CaptureMessage(context.Background(), CaptureMessageRequest{Message: raw}); got.Outcome != ErrorCaptureAccepted {
		t.Fatalf("opt-in CaptureMessage = %+v, want accepted", got)
	}
	if requests.Load() != 1 {
		t.Fatalf("opt-in CaptureMessage sent %d HTTP requests, want 1", requests.Load())
	}
	var event struct {
		Message string `json:"message"`
	}
	if err := json.Unmarshal([]byte(strings.Split(lastBody, "\n")[2]), &event); err != nil {
		t.Fatal(err)
	}
	for _, forbidden := range []string{"alice@example.test", "eyJhbGciOiJIUzI1NiJ9", "supersecret", "123456789012"} {
		if strings.Contains(event.Message, forbidden) {
			t.Fatalf("CaptureMessage leaked %q in %q", forbidden, event.Message)
		}
	}
	for _, marker := range []string{"[email]", "[redacted]", "[number]"} {
		if !strings.Contains(event.Message, marker) {
			t.Fatalf("CaptureMessage missing %q in %q", marker, event.Message)
		}
	}
}

func TestErrorCaptureConcurrencyLimitAndRecovery(t *testing.T) {
	arrived := make(chan struct{}, 4)
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		arrived <- struct{}{}
		<-release
		w.WriteHeader(http.StatusAccepted)
	}))
	defer server.Close()

	client, err := NewErrorCaptureClient(ErrorCaptureConfig{
		BaseURL:             server.URL,
		WriteKey:            "site_pk_" + strings.Repeat("q", 48),
		Environment:         "test",
		IncludeErrorMessage: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	results := make(chan ErrorCaptureResult, 4)
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results <- client.CaptureMessage(context.Background(), CaptureMessageRequest{Message: "inflight"})
		}()
	}
	for range 4 {
		<-arrived
	}
	if got := client.CaptureMessage(context.Background(), CaptureMessageRequest{Message: "fifth"}); got.Outcome != ErrorCaptureLimited {
		t.Fatalf("5th concurrent send = %+v, want limited", got)
	}
	close(release)
	wg.Wait()
	close(results)
	for res := range results {
		if res.Outcome != ErrorCaptureAccepted {
			t.Fatalf("in-flight send = %+v, want accepted", res)
		}
	}
	if got := client.CaptureMessage(context.Background(), CaptureMessageRequest{Message: "recovered"}); got.Outcome != ErrorCaptureAccepted {
		t.Fatalf("post-recovery send = %+v, want accepted", got)
	}
}

func captureRelayedMessage(t *testing.T, include bool, message string) (ErrorCaptureResult, errorEnvelopeEvent) {
	t.Helper()
	var event ErrorCaptureEvent
	if err := json.Unmarshal(readContractFixture(t, "error-capture-relay.json"), &event); err != nil {
		t.Fatal(err)
	}
	event.Message = message
	var sent errorEnvelopeEvent
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		if err := json.Unmarshal([]byte(strings.Split(string(data), "\n")[2]), &sent); err != nil {
			t.Error(err)
		}
		w.WriteHeader(http.StatusAccepted)
	}))
	defer server.Close()
	reporter, err := NewErrorReporter(ErrorCaptureConfig{BaseURL: server.URL, WriteKey: "site_pk_" + strings.Repeat("m", 48), Environment: "test", IncludeErrorMessage: include})
	if err != nil {
		t.Fatal(err)
	}
	return reporter.CaptureEvent(context.Background(), event), sent
}

func TestCaptureEventRelaysScrubbedMessageOnlyWhenOptedIn(t *testing.T) {
	tests := []struct {
		name, message, want string
		include             bool
		outcome             ErrorCaptureOutcome
	}{
		{"off by default", "no route to alice@example.test", "", false, ErrorCaptureAccepted},
		{"scrubbed again", "no route to alice@example.test", "no route to [email]", true, ErrorCaptureAccepted},
		{"no message", "", "", true, ErrorCaptureAccepted},
		{"1024 characters", strings.Repeat("é", 1024), strings.Repeat("é", 1024), true, ErrorCaptureAccepted},
		{"over 1024 characters", strings.Repeat("é", 1025), "", true, ErrorCaptureRejected},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, sent := captureRelayedMessage(t, tt.include, tt.message)
			if result.Outcome != tt.outcome || sent.Message != tt.want {
				t.Fatalf("result = %+v, message = %q", result, sent.Message)
			}
			if tt.outcome == ErrorCaptureAccepted && sent.Exception.Values[0].Value != tt.want {
				t.Fatalf("exception value = %q", sent.Exception.Values[0].Value)
			}
		})
	}
}

type redactionFixture struct {
	Redacted     []struct{ Input, Expected string }
	Secrets      []struct{ Input, Absent string }
	Unchanged    []string
	HostileSeeds []string
}

func readRedactionFixture(t *testing.T) redactionFixture {
	t.Helper()
	var fixture redactionFixture
	if err := json.Unmarshal(readContractFixture(t, "error-message-redaction.json"), &fixture); err != nil {
		t.Fatal(err)
	}
	return fixture
}

func TestScrubErrorMessageSharedExamples(t *testing.T) {
	fixture := readRedactionFixture(t)
	for _, example := range fixture.Redacted {
		for _, input := range []string{example.Input, example.Expected} {
			if got := scrubErrorMessage(input); got != example.Expected {
				t.Errorf("scrub(%q) = %q, want %q", input, got, example.Expected)
			}
		}
	}
	for _, example := range fixture.Secrets {
		if got := scrubErrorMessage(example.Input); strings.Contains(got, example.Absent) {
			t.Errorf("scrub(%q) leaked: %q", example.Input, got)
		}
	}
	for _, input := range fixture.Unchanged {
		if got := scrubErrorMessage(input); got != input {
			t.Errorf("scrub(%q) = %q, want it unchanged", input, got)
		}
	}
}

func TestScrubErrorMessageStaysFastOnHostileInput(t *testing.T) {
	started := time.Now()
	for _, seed := range readRedactionFixture(t).HostileSeeds {
		if got := scrubErrorMessage("start " + strings.Repeat(seed, 4096)); !strings.HasPrefix(got, "start") {
			t.Errorf("seed %q gave %q", seed, got)
		}
	}
	if elapsed := time.Since(started); elapsed > 10*time.Second {
		t.Errorf("scrubbing took %s", elapsed)
	}
}

func TestAnErrorCarriesTheTraceItHappenedIn(t *testing.T) {
	const traceID, spanID = "0123456789abcdef0123456789abcdef", "0123456789abcdef"
	tests := []struct{ name, trace, span, want string }{
		{"trace and span", traceID, spanID, `"contexts":{"trace":{"trace_id":"` + traceID + `","span_id":"` + spanID + `"}}`},
		{"trace alone", traceID, "", `"contexts":{"trace":{"trace_id":"` + traceID + `"}}`},
		{"malformed trace", "user@example.test", spanID, ""},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			event := (&ErrorCaptureConfig{Environment: "test"}).snapshot(CaptureExceptionRequest{Error: io.EOF, TraceID: test.trace, SpanID: test.span})
			body, err := json.Marshal(newErrorEnvelopeEvent("id", event))
			if err != nil || !strings.Contains(string(body), test.want) || strings.Contains(string(body), `"contexts"`) != (test.want != "") {
				t.Fatalf("envelope = %s, %v; want %s", body, err, test.want)
			}
		})
	}
	if _, sent := captureRelayedMessage(t, false, ""); sent.Contexts == nil || sent.Contexts.Trace.TraceID != traceID || sent.Contexts.Trace.SpanID != spanID {
		t.Fatalf("a relayed event lost its trace: %+v", sent.Contexts)
	}
}
