package custd

import (
	"path/filepath"
	"reflect"
	"regexp"
	"runtime"
	"strings"
	"time"
)

// SnapshotError freezes safe code locations before an asynchronous handoff. Error messages are never read.
func SnapshotError(request CaptureExceptionRequest) ErrorCaptureEvent {
	return snapshotError(request, framePaths{})
}

// snapshot describes an error raised in this process, with this process's own build.
func (c *ErrorCaptureConfig) snapshot(request CaptureExceptionRequest) ErrorCaptureEvent {
	event := snapshotError(request, newFramePaths(c.RepoRoot, c.RepoPath))
	event.Environment = c.Environment
	event.Release = c.Release
	if captureIDPattern.MatchString(request.TraceID) {
		event.TraceID = request.TraceID
		if captureSpanIDPattern.MatchString(request.SpanID) {
			event.SpanID = request.SpanID
		}
	}
	if captureCommitPattern.MatchString(c.Commit) {
		event.commit = c.Commit
	}
	return event
}

func snapshotError(request CaptureExceptionRequest, paths framePaths) ErrorCaptureEvent {
	mode := request.Mode
	if mode == "" {
		mode = ErrorCaptureHandled
	}
	pcs := make([]uintptr, 24)
	count := runtime.Callers(3, pcs)
	iterator := runtime.CallersFrames(pcs[:count])
	frames := make([]ErrorCaptureFrame, 0, count)
	for {
		frame, more := iterator.Next()
		base := filepath.Base(frame.File)
		internal := strings.HasPrefix(frame.Function, "github.com/haakco/custd-sdk-go/v3.") && (base == "error_capture.go" || base == "error_capture_snapshot.go" || base == "error_capture_reporter.go")
		if !internal && validFramePath(paths.name(frame.File)) && frame.Line > 0 && frame.Line <= 1000000 {
			frames = append(frames, newErrorCaptureFrame(&frame, paths, readBuildModules()))
		}
		if !more {
			break
		}
	}
	// Collector frame order is oldest first, with the raising frame last.
	for left, right := 0, len(frames)-1; left < right; left, right = left+1, right-1 {
		frames[left], frames[right] = frames[right], frames[left]
	}
	return ErrorCaptureEvent{Platform: ErrorPlatformGo, ExceptionType: errorTypeName(request.Error), Frames: frames, Mode: mode, CorrelationID: request.CorrelationID, UserKeyHash: request.UserKeyHash}
}

// errorTypeName is the type of an error or a panic value without its package, and never its text.
func errorTypeName(value any) string {
	kind := reflect.TypeOf(value)
	if kind != nil && kind.Kind() == reflect.Pointer {
		kind = kind.Elem()
	}
	if kind == nil || !captureTypePattern.MatchString(kind.Name()) {
		return "Error"
	}
	return kind.Name()
}

// framePaths turns a local file name into the path the collector gets. The zero value keeps only the base name.
type framePaths struct{ root, prefix string }

func newFramePaths(repoRoot, repoPath string) framePaths {
	root := strings.TrimRight(filepath.ToSlash(strings.TrimSpace(repoRoot)), "/")
	if root == "" {
		return framePaths{}
	}
	paths := framePaths{root: root + "/"}
	if folder := strings.TrimRight(strings.TrimSpace(repoPath), "/"); validRepoPath(folder) {
		paths.prefix = folder + "/"
	}
	return paths
}

func validRepoPath(path string) bool {
	for _, part := range splitSlash(path) {
		if part == "." || part == ".." {
			return false
		}
	}
	return captureRepoPathPattern.MatchString(path)
}

func (p framePaths) contains(file string) bool {
	return p.root != "" && strings.HasPrefix(filepath.ToSlash(file), p.root)
}

func (p framePaths) name(file string) string {
	if relative, isInside := strings.CutPrefix(filepath.ToSlash(file), p.root); p.root != "" && isInside {
		if path := p.prefix + relative; validFramePath(path) {
			return path
		}
	}
	return filepath.Base(file)
}

var (
	scrubEmailPattern         = regexp.MustCompile(`[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\.[A-Za-z]{2,}`)
	scrubAuthorizationPattern = regexp.MustCompile(`(?i)\b((?:proxy-)?authorization\\?["']?\s*[:=]>?\s*)(?:"[^"]*"|'[^']*'|\\?["']?(?:(?:bearer|basic|digest|negotiate|token|apikey)\s+)?[^\s"',;&)\\]+)`)
	scrubBearerPattern        = regexp.MustCompile(`(?i)\b(bearer)\s+[^\s"',;]+`)
	scrubAPIKeyPattern        = regexp.MustCompile(`\b(?:site_pk_|sk_live_|sk_test_|pk_live_|pk_test_|custd_|gh[pousr]_|AKIA)[A-Za-z0-9_-]{8,}`)
	scrubSecretPattern        = regexp.MustCompile(`(?i)\b(password|passwd|pwd|secret|token|api[_-]?key|apikey|access[_-]?token|refresh[_-]?token|cookie|set-cookie|client[_-]?secret|private[_-]?key|dsn|credential)\s*([=:])\s*(?:"[^"]*"|'[^']*'|[^\s,;&)]+)`)
	// The query, location and phone patterns are the same in every SDK.
	scrubURLQueryPattern           = regexp.MustCompile(`([A-Za-z][A-Za-z0-9+.-]{1,30}://[^\s?"'<>\x60]*)\?[^\s"'<>\x60]+`)
	scrubPathQueryPattern          = regexp.MustCompile(`([A-Za-z0-9_/.~%-])\?[A-Za-z0-9_.%~\[\]-]+=[^\s"'<>\x60]*`)
	scrubLocationPattern           = regexp.MustCompile(`(^|[^A-Za-z0-9_.])(?:[-+]?[0-9]{1,3}\.[0-9]{4,}(?:\s{0,3},\s{0,3}|\s{1,3})[-+]?[0-9]{1,3}\.[0-9]{2,}|[-+]?[0-9]{1,3}\.[0-9]{2,}(?:\s{0,3},\s{0,3}|\s{1,3})[-+]?[0-9]{1,3}\.[0-9]{4,})\b`)
	scrubInternationalPhonePattern = regexp.MustCompile(`(^|[^A-Za-z0-9_.+-])(?:\+[1-9][0-9]{0,2}[ -]?\([0-9]{1,4}\)[ -]?[0-9]{2,4}(?:[ -][0-9]{2,7}){1,4}|\+[1-9][0-9]{0,2}\)?[ -](?:[0-9]{1,4}(?:[ -][0-9]{2,4}){2,4}|[0-9]{2,4}[ -][0-9]{4,9}|[0-9]{7,12})|\+[2-9][0-9]{3,6}(?:(?:[ -][0-9]{3,4}){2}|[ -][0-9]{5,9})|\+1[2-9][0-9]{2}[ -][0-9]{3}[ -][0-9]{4})\b`)
	scrubNationalPhonePattern      = regexp.MustCompile(`(^|[^A-Za-z0-9_.+-])(?:\(?0[0-9]{1,4}\)?[ -][0-9]{3,4}[ -][0-9]{3,4}|\(?0[0-9]{2,4}\)?[ -][0-9]{6,9}|0[1-9](?:[ -][0-9]{2}){4}|(?:\([0-9]{3}\) ?|[0-9]{3}[ -])[0-9]{3}[ -][0-9]{4})\b`)
	scrubDigitsPattern             = regexp.MustCompile(`\d{8,}`)
)

const (
	maxScrubInputRunes   = 4096
	maxErrorMessageRunes = 1024
	maxFramePathBytes    = 256
)

func extractErrorMessage(value any) string {
	switch err := value.(type) {
	case error:
		if err != nil {
			return err.Error()
		}
	case string:
		return err
	}
	return ""
}

func scrubErrorMessage(raw string) string {
	if raw == "" {
		return ""
	}
	s := truncateRunes(raw, maxScrubInputRunes)
	s = scrubEmailPattern.ReplaceAllString(s, "[email]")
	s = scrubAuthorizationPattern.ReplaceAllString(s, "$1[redacted]")
	s = scrubBearerPattern.ReplaceAllString(s, "$1 [redacted]")
	s = scrubAPIKeyPattern.ReplaceAllString(s, "[redacted]")
	s = scrubSecretPattern.ReplaceAllString(s, "$1$2[redacted]")
	s = scrubURLQueryPattern.ReplaceAllString(s, "$1?[query]")
	s = scrubPathQueryPattern.ReplaceAllString(s, "$1?[query]")
	s = scrubLocationPattern.ReplaceAllString(s, "$1[location]")
	s = scrubInternationalPhonePattern.ReplaceAllString(s, "$1[phone]")
	s = scrubNationalPhonePattern.ReplaceAllString(s, "$1[phone]")
	s = scrubDigitsPattern.ReplaceAllString(s, "[number]")
	return truncateRunes(strings.TrimSpace(s), maxErrorMessageRunes)
}

type errorEnvelopeException struct {
	Type      string `json:"type"`
	Value     string `json:"value,omitempty"`
	Mechanism struct {
		Handled bool `json:"handled"`
	} `json:"mechanism"`
	Stacktrace struct {
		Frames []ErrorCaptureFrame `json:"frames"`
	} `json:"stacktrace"`
}
type errorEnvelopeUser struct {
	ID string `json:"id"`
}
type errorEnvelopeEvent struct {
	ID          string        `json:"event_id"`
	Timestamp   string        `json:"timestamp"`
	Platform    ErrorPlatform `json:"platform"`
	Level       string        `json:"level"`
	Message     string        `json:"message,omitempty"`
	Environment string        `json:"environment"`
	Release     string        `json:"release,omitempty"`
	SDK         struct {
		Name    string `json:"name"`
		Version string `json:"version"`
	} `json:"sdk"`
	User      *errorEnvelopeUser     `json:"user,omitempty"`
	Tags      *errorEnvelopeTags     `json:"tags,omitempty"`
	Contexts  *errorEnvelopeContexts `json:"contexts,omitempty"`
	Exception struct {
		Values []errorEnvelopeException `json:"values"`
	} `json:"exception"`
}
type errorEnvelopeContexts struct {
	Trace errorEnvelopeTrace `json:"trace"`
}
type errorEnvelopeTrace struct {
	TraceID string `json:"trace_id"`
	SpanID  string `json:"span_id,omitempty"`
}
type errorEnvelopeTags struct {
	CorrelationID string `json:"correlation_id,omitempty"`
	Commit        string `json:"commit,omitempty"`
}

func newErrorEnvelopeEvent(id string, input ErrorCaptureEvent) errorEnvelopeEvent {
	capturedAt := input.capturedAt
	if capturedAt.IsZero() {
		capturedAt = time.Now()
	}
	event := errorEnvelopeEvent{ID: id, Timestamp: capturedAt.UTC().Format(time.RFC3339Nano), Platform: input.Platform, Level: "error", Message: input.Message, Environment: input.Environment, Release: input.Release}
	event.SDK.Name = "custd.go"
	event.SDK.Version = Version
	if input.UserKeyHash != "" {
		event.User = &errorEnvelopeUser{ID: input.UserKeyHash}
	}
	if input.CorrelationID != "" || input.commit != "" {
		event.Tags = &errorEnvelopeTags{CorrelationID: input.CorrelationID, Commit: input.commit}
	}
	if input.TraceID != "" {
		event.Contexts = &errorEnvelopeContexts{Trace: errorEnvelopeTrace{TraceID: input.TraceID, SpanID: input.SpanID}}
	}
	exception := errorEnvelopeException{Type: input.ExceptionType, Value: input.Message}
	exception.Mechanism.Handled = input.Mode != ErrorCaptureUnhandled
	exception.Stacktrace.Frames = append([]ErrorCaptureFrame{}, input.Frames...)
	event.Exception.Values = []errorEnvelopeException{exception}
	return event
}
