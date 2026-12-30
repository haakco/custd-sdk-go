package custd

import (
	"bufio"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type privateFailure struct{ email string }

func (e *privateFailure) Error() string { return e.email }

func TestTraceMiddlewareNamesTheRouteAndNeverTheAddress(t *testing.T) {
	mux := http.NewServeMux()
	ok := func(http.ResponseWriter, *http.Request) {}
	mux.HandleFunc("GET /users/{user}", ok)
	mux.HandleFunc("example.com/hosts/{host}", ok)
	mux.HandleFunc("/set/{id}", func(_ http.ResponseWriter, r *http.Request) { SetTraceRoute(r.Context(), "/set/{by}/{app}") })
	copies := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), privateFailure{}, 1)))
		})
	}
	fromMux := func(r *http.Request) string {
		_, pattern := mux.Handler(r)
		return pattern
	}
	for _, tc := range []struct {
		name, path, want string
		handler          http.Handler
		routeFunc        func(*http.Request) string
	}{
		{"pattern", "/users/jane?token=jane", "GET /users/{user}", mux, nil},
		{"pattern with a host", "/hosts/jane", "GET /hosts/{host}", mux, nil},
		{"no route", "/jane", "GET unmatched", mux, nil},
		{"set by the application", "/set/jane", "GET /set/{by}/{app}", mux, nil},
		{"a copied request loses its pattern", "/users/jane", "GET unmatched", copies(mux), nil},
		{"route function", "/users/jane", "GET /users/{user}", copies(mux), fromMux},
		{"route function that panics", "/users/jane", "", mux, func(*http.Request) string { panic("no") }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stub := newTraceStub()
			tracer := stub.tracer(t, TraceConfig{Sample: new(1.0), RouteFunc: tc.routeFunc})
			tracer.Middleware(tc.handler).ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, tc.path, nil))
			requests := stub.sent(t, tracer)
			if tc.want == "" {
				if len(requests) != 0 {
					t.Fatal(requests)
				}
				return
			}
			if root := spansOf(t, requests[0])[0]; root.Name != tc.want || strings.Contains(requests[0].Body, "jane") {
				t.Fatalf("%s", requests[0].Body)
			}
		})
	}
}

func TestTraceMiddlewareLeavesPanicsAlone(t *testing.T) {
	failure := &privateFailure{email: "jane@example.com"}
	for _, tc := range []struct {
		name            string
		value           any
		status, errType any
	}{
		{"panic", failure, "500", "privateFailure"},
		{"aborted on purpose", http.ErrAbortHandler, nil, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stub := newTraceStub()
			tracer := stub.tracer(t, TraceConfig{Sample: new(1.0)})
			func() {
				defer func() {
					if got := recover(); got != tc.value {
						t.Errorf("the panic became %v", got)
					}
				}()
				tracer.Middleware(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic(tc.value) })).
					ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))
			}()
			request := stub.sent(t, tracer)[0]
			root := spansOf(t, request)[0]
			if root.attribute("http.response.status_code") != tc.status || root.attribute("error.type") != tc.errType || (root.Status != nil) != (tc.errType != nil) || strings.Contains(request.Body, "jane") {
				t.Fatalf("%s", request.Body)
			}
		})
	}
}

func TestTraceMiddlewareGivesTheServerItsRequestBack(t *testing.T) {
	stub := newTraceStub()
	mux := http.NewServeMux()
	mux.HandleFunc("/upload", func(_ http.ResponseWriter, r *http.Request) { _ = r.ParseMultipartForm(1) })
	request := httptest.NewRequest(http.MethodPost, "/upload", strings.NewReader("--x\r\nContent-Disposition: form-data; name=\"a\"\r\n\r\n1\r\n--x--\r\n"))
	request.Header.Set("Content-Type", "multipart/form-data; boundary=x")
	stub.tracer(t, TraceConfig{}).Middleware(mux).ServeHTTP(httptest.NewRecorder(), request)
	// An outer middleware reads the pattern, and net/http removes the files of the form.
	if request.Pattern != "/upload" || request.MultipartForm == nil {
		t.Fatalf("pattern %q, form %v", request.Pattern, request.MultipartForm)
	}
}

func TestTraceMiddlewareKeepsWhatTheServersWriterCanDo(t *testing.T) {
	stub := newTraceStub()
	tracer := stub.tracer(t, TraceConfig{Sample: new(1.0)})
	mux := http.NewServeMux()
	mux.HandleFunc("/events", func(w http.ResponseWriter, _ *http.Request) {
		if _, isReaderFrom := w.(io.ReaderFrom); !isReaderFrom && w.(http.Flusher) != nil {
			if _, isPusher := w.(http.Pusher); !isPusher {
				t.Error("neither io.ReaderFrom nor http.Pusher")
			}
		}
		w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
		w.(http.Flusher).Flush()
		stub.set(traceTestStart.Add(time.Hour), 0)
	})
	mux.HandleFunc("/socket", func(w http.ResponseWriter, _ *http.Request) {
		conn, _, err := http.NewResponseController(w).Hijack()
		if err != nil {
			t.Error(err)
			return
		}
		defer func() { _ = conn.Close() }()
		_, _ = io.WriteString(conn, "HTTP/1.1 101 Switching Protocols\r\n\r\n")
		stub.set(traceTestStart.Add(time.Hour), 0)
	})
	mux.HandleFunc("/copy", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusEarlyHints)
		w.WriteHeader(http.StatusTeapot)
		_, _ = io.Copy(w, bufio.NewReader(strings.NewReader("file")))
		stub.set(traceTestStart.Add(time.Hour), 0)
	})
	for _, isHTTP2 := range []bool{false, true} {
		server := httptest.NewUnstartedServer(tracer.Middleware(mux))
		server.EnableHTTP2 = isHTTP2
		server.StartTLS()
		for _, tc := range []struct {
			path, status string
			duration     time.Duration
		}{
			{"/events", "200", 0}, {"/socket", "101", 0}, {"/copy", "418", time.Hour},
		} {
			if isHTTP2 && tc.path == "/socket" {
				continue // HTTP/2 has no connection to take over.
			}
			stub.set(traceTestStart, 0)
			before := len(stub.sent(t, tracer))
			response, err := server.Client().Get(server.URL + tc.path)
			if err != nil {
				t.Fatal(err)
			}
			_ = response.Body.Close()
			if isHTTP2 != (response.ProtoMajor == 2) {
				t.Fatal(response.Proto)
			}
			requests := stub.sent(t, tracer)
			for deadline := time.Now().Add(5 * time.Second); len(requests) == before && time.Now().Before(deadline); requests = stub.sent(t, tracer) {
				time.Sleep(time.Millisecond)
			}
			if len(requests) == before {
				t.Fatalf("%s is not traced", tc.path)
			}
			root := spansOf(t, requests[before])[0]
			if duration := unixNano(t, root.EndTimeUnixNano).Sub(unixNano(t, root.StartTimeUnixNano)); duration != tc.duration || root.attribute("http.response.status_code") != tc.status {
				t.Errorf("%s: %v, %+v", tc.path, duration, root)
			}
		}
		server.Close()
	}
}
