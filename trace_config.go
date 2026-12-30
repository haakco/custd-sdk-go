package custd

import (
	"errors"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	defaultTraceBaseURL = "https://custd.com"
	defaultTraceSample  = 0.01
	defaultTraceSlowMs  = 500
	maxTraceSlowMs      = 999_999_999
)

var traceKeyPattern = regexp.MustCompile(`^site_tk_[A-Za-z0-9_-]{48}$`)

// TraceConfig configures a Tracer. Key and ServiceName are required.
type TraceConfig struct {
	// Key is a Custd trace key, site_tk_. It is a server secret.
	Key string
	// BaseURL is https://custd.com when empty.
	BaseURL     string
	ServiceName string
	Environment string
	// Release and Commit name this build. A malformed value is left out, so a bad build variable never turns tracing off.
	Release string
	Commit  string
	// Sample is the part of all requests that is sent, 0 to 1. Nil means 0.01.
	Sample *float64
	// SlowMs is how long a request takes to be sent always. A job is slow from 10 times that. 0 means 500.
	SlowMs int
	// RouteFunc gives the route template of a request that has ended, such as /users/{user}, and never the address.
	// Without it, or when it returns nothing, the template is http.Request.Pattern.
	RouteFunc  func(*http.Request) string
	HTTPClient *http.Client
	Now        func() time.Time
}

// errInvalidTraceTarget has the same words in every SDK, and never a part of the key.
var errInvalidTraceTarget = errors.New("custd: tracing is off, because the trace key or the server URL is not valid")

// NewTracerFromEnv fills what overrides leaves out from CUSTD_TRACE_KEY, CUSTD_TRACE_SAMPLE, CUSTD_TRACE_SLOW_MS and
// CUSTD_API_URL. Without a key it returns nil and no error: tracing is off, and every method of a nil Tracer still works.
func NewTracerFromEnv(overrides TraceConfig) (*Tracer, error) {
	config := overrides
	if strings.TrimSpace(config.Key) == "" {
		config.Key = strings.TrimSpace(os.Getenv("CUSTD_TRACE_KEY"))
	}
	if config.Key == "" {
		return nil, nil
	}
	if strings.TrimSpace(config.BaseURL) == "" {
		config.BaseURL = strings.TrimSpace(os.Getenv(envCustdAPIURL))
	}
	if config.Sample == nil {
		config.Sample = new(traceSampleFrom(os.Getenv("CUSTD_TRACE_SAMPLE")))
	}
	if config.SlowMs == 0 {
		config.SlowMs = traceSlowMsFrom(os.Getenv("CUSTD_TRACE_SLOW_MS"))
	}
	return NewTracer(config)
}

// withDefaults returns the configuration to use, or an error when it cannot be used.
func (c TraceConfig) withDefaults() (TraceConfig, error) {
	if c.BaseURL == "" {
		c.BaseURL = defaultTraceBaseURL
	}
	if c.Sample == nil {
		c.Sample = new(defaultTraceSample)
	}
	if c.SlowMs == 0 {
		c.SlowMs = defaultTraceSlowMs
	}
	if c.Now == nil {
		c.Now = time.Now
	}
	if !captureReleasePattern.MatchString(c.Release) {
		c.Release = ""
	}
	if !captureCommitPattern.MatchString(c.Commit) {
		c.Commit = ""
	}
	origin, isValid := serverOrigin(c.BaseURL)
	c.BaseURL = origin
	if !isValid || !traceKeyPattern.MatchString(c.Key) {
		return c, errInvalidTraceTarget
	}
	if c.ServiceName == "" || !isTraceSample(*c.Sample) || c.SlowMs <= 0 {
		return c, errors.New("custd: invalid trace configuration")
	}
	return c, nil
}

// isTraceSample is false for a value that is not a number.
func isTraceSample(value float64) bool { return value >= 0 && value <= 1 }

func traceSampleFrom(text string) float64 {
	value, err := strconv.ParseFloat(strings.TrimSpace(text), 64)
	if err != nil || !isTraceSample(value) {
		return defaultTraceSample
	}
	return value
}

func traceSlowMsFrom(text string) int {
	value, err := strconv.ParseUint(strings.TrimSpace(text), 10, 32)
	if err != nil || value == 0 || value > maxTraceSlowMs {
		return defaultTraceSlowMs
	}
	return int(value)
}
