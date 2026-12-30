package custd

import (
	"bufio"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"time"
)

// Middleware follows each request that next handles, except health checks. Put it outside every other middleware. A nil
// Tracer returns next itself.
func (t *Tracer) Middleware(next http.Handler) http.Handler {
	if t == nil {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if healthPathPattern.MatchString(r.URL.Path) || runningTrace(r.Context()) != nil {
			next.ServeHTTP(w, r)
			return
		}
		running := t.start(r.Header.Get("traceparent"))
		traced := r.WithContext(withTrace(r.Context(), running))
		writer := &traceResponseWriter{ResponseWriter: w, now: t.config.Now}
		hasReturned := false
		defer func() {
			// An outer middleware reads the pattern, and net/http removes the files of the form, both from its own request.
			r.Pattern, r.MultipartForm = traced.Pattern, traced.MultipartForm
			var problem any
			if !hasReturned {
				problem = recover()
			}
			t.finishRequest(running, traced, writer, hasReturned, problem)
			if problem != nil {
				panic(problem)
			}
		}()
		next.ServeHTTP(writer.likeTheOriginal(), traced)
		hasReturned = true
	})
}

func (t *Tracer) finishRequest(running *trace, r *http.Request, writer *traceResponseWriter, hasReturned bool, problem any) {
	// A trace that is lost is acceptable. A request that fails because of the application's RouteFunc is not.
	defer func() { _ = recover() }()
	endedAt := t.config.Now()
	if !writer.handedOverAt.IsZero() {
		endedAt = writer.handedOverAt
	}
	status, errorType := writer.status, ""
	err, _ := problem.(error)
	switch {
	case hasReturned && status == 0:
		status = http.StatusOK
	case !hasReturned && !errors.Is(err, http.ErrAbortHandler):
		status, errorType = http.StatusInternalServerError, errorTypeOf(problem)
	}
	running.finish(requestOutcome(r.Method, t.routeTemplate(running, r), status, errorType), endedAt)
}

func (t *Tracer) routeTemplate(running *trace, r *http.Request) string {
	running.mu.Lock()
	route := running.route
	running.mu.Unlock()
	if route == "" && t.config.RouteFunc != nil {
		route = t.config.RouteFunc(r)
	}
	if route == "" {
		route = r.Pattern
	}
	// A pattern of http.ServeMux can start with a method and a host.
	return route[max(strings.IndexByte(route, '/'), 0):]
}

// traceResponseWriter remembers the status, and when the answer became something that has no end of its own.
type traceResponseWriter struct {
	http.ResponseWriter
	now    func() time.Time
	status int
	// handedOverAt is when an event stream started or the connection was taken over. How long it then stays open says
	// nothing about how slow the application is.
	handedOverAt time.Time
}

func (w *traceResponseWriter) begin(status int) {
	isFinal := status >= 200 || status == http.StatusSwitchingProtocols
	if w.status != 0 || !isFinal {
		return
	}
	w.status = status
	if strings.HasPrefix(w.Header().Get("Content-Type"), "text/event-stream") {
		w.handedOverAt = w.now()
	}
}

func (w *traceResponseWriter) WriteHeader(status int) {
	w.begin(status)
	w.ResponseWriter.WriteHeader(status)
}

func (w *traceResponseWriter) Write(p []byte) (int, error) {
	w.begin(http.StatusOK)
	return w.ResponseWriter.Write(p)
}

func (w *traceResponseWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// likeTheOriginal returns a writer with the optional methods of the one it wraps, because handlers ask for them with a
// type assertion.
func (w *traceResponseWriter) likeTheOriginal() http.ResponseWriter {
	_, canFlush := w.ResponseWriter.(http.Flusher)
	_, canHijack := w.ResponseWriter.(http.Hijacker)
	_, canReadFrom := w.ResponseWriter.(io.ReaderFrom)
	pusher, canPush := w.ResponseWriter.(http.Pusher)
	switch {
	case canFlush && canHijack && canReadFrom:
		return struct {
			*traceResponseWriter
			traceFlusher
			traceHijacker
			traceReaderFrom
		}{w, traceFlusher{w}, traceHijacker{w}, traceReaderFrom{w}}
	case canFlush && canHijack:
		return struct {
			*traceResponseWriter
			traceFlusher
			traceHijacker
		}{w, traceFlusher{w}, traceHijacker{w}}
	case canFlush && canPush:
		return struct {
			*traceResponseWriter
			traceFlusher
			http.Pusher
		}{w, traceFlusher{w}, pusher}
	case canFlush:
		return struct {
			*traceResponseWriter
			traceFlusher
		}{w, traceFlusher{w}}
	default:
		return w
	}
}

type traceFlusher struct{ writer *traceResponseWriter }

func (f traceFlusher) Flush() { _ = f.FlushError() }

func (f traceFlusher) FlushError() error {
	f.writer.begin(http.StatusOK)
	return http.NewResponseController(f.writer.ResponseWriter).Flush()
}

type traceHijacker struct{ writer *traceResponseWriter }

func (h traceHijacker) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	conn, buffer, err := http.NewResponseController(h.writer.ResponseWriter).Hijack()
	if err == nil {
		h.writer.begin(http.StatusSwitchingProtocols)
		h.writer.handedOverAt = h.writer.now()
	}
	return conn, buffer, err
}

type traceReaderFrom struct{ writer *traceResponseWriter }

func (f traceReaderFrom) ReadFrom(source io.Reader) (int64, error) {
	f.writer.begin(http.StatusOK)
	return io.Copy(f.writer.ResponseWriter, source)
}
