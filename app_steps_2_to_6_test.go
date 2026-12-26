package custd

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"testing"
	"time"
)

type stubEntitlementDoer struct {
	fn func(req *http.Request) (*http.Response, error)
}

func (s stubEntitlementDoer) Do(req *http.Request) (*http.Response, error) {
	return s.fn(req)
}

func jsonHTTPResponse(status int, body string) *http.Response {
	return &http.Response{
		StatusCode: status,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(bytes.NewBufferString(body)),
	}
}

func TestAppEntitlementsCheckCachedSecurityAndFallback(t *testing.T) {
	t.Run("401 and 403 return error even when prior allow was cached", func(t *testing.T) {
		for _, status := range []int{http.StatusUnauthorized, http.StatusForbidden} {
			status := status
			current := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
			phase := "allow"
			client := NewClient(&ClientConfig{
				BaseURL:       "https://custd.test",
				APIKey:        "token",
				EnvironmentID: "env-1",
				FlushInterval: time.Hour,
				HTTPClient: stubEntitlementDoer{fn: func(*http.Request) (*http.Response, error) {
					if phase == "allow" {
						return jsonHTTPResponse(http.StatusOK, `{"allowed":true,"reason":"allowed","planKey":"pro","status":"active","cacheTtlSeconds":60}`), nil
					}
					return jsonHTTPResponse(status, `{"title":"auth failed","status":`+http.StatusText(status)+`}`), nil
				}},
			})
			client.App.Entitlements.now = func() time.Time { return current }

			first, err := client.App.Entitlements.CheckCached(context.Background(), "org-1", EntitlementCheckRequest{Feature: "sso"})
			if err != nil || !first.Allowed {
				t.Fatalf("warm cache call failed: resp=%+v err=%v", first, err)
			}

			// Expire TTL and revoke credentials (401/403).
			current = current.Add(61 * time.Second)
			phase = "denied"

			decision, err := client.App.Entitlements.CheckCached(context.Background(), "org-1", EntitlementCheckRequest{Feature: "sso"})
			if err == nil {
				t.Fatalf("status %d: expected error even with prior cached allow, got decision=%+v", status, decision)
			}
			var reqErr *RequestError
			if !errors.As(err, &reqErr) || reqErr.StatusCode != status {
				t.Fatalf("status %d: expected RequestError with status %d, got %v", status, status, err)
			}
			allowed, err := client.App.Entitlements.May(context.Background(), "org-1", "sso")
			if err == nil || allowed {
				t.Fatalf("status %d: expected May to fail closed with error, got allowed=%v err=%v", status, allowed, err)
			}
		}
	})

	t.Run("503 and network error with warm cache serve stale_cache_unavailable", func(t *testing.T) {
		for _, mode := range []string{"503", "network"} {
			mode := mode
			current := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
			phase := "allow"
			client := NewClient(&ClientConfig{
				BaseURL:       "https://custd.test",
				APIKey:        "token",
				EnvironmentID: "env-1",
				FlushInterval: time.Hour,
				HTTPClient: stubEntitlementDoer{fn: func(*http.Request) (*http.Response, error) {
					if phase == "allow" {
						return jsonHTTPResponse(http.StatusOK, `{"allowed":true,"reason":"allowed","planKey":"pro","status":"active","cacheTtlSeconds":60}`), nil
					}
					if mode == "503" {
						return jsonHTTPResponse(http.StatusServiceUnavailable, `{"title":"unavailable","status":503}`), nil
					}
					return nil, context.DeadlineExceeded
				}},
			})
			client.App.Entitlements.now = func() time.Time { return current }

			first, err := client.App.Entitlements.CheckCached(context.Background(), "org-1", EntitlementCheckRequest{Feature: "sso"})
			if err != nil || !first.Allowed {
				t.Fatalf("warm cache call failed: resp=%+v err=%v", first, err)
			}

			current = current.Add(61 * time.Second)
			phase = "outage"

			stale, err := client.App.Entitlements.CheckCached(context.Background(), "org-1", EntitlementCheckRequest{Feature: "sso"})
			if err != nil {
				t.Fatalf("mode %s: expected stale cache fallback, got err=%v", mode, err)
			}
			if !stale.Allowed || stale.Reason != "stale_cache_unavailable" {
				t.Fatalf("mode %s: expected allowed=true reason=stale_cache_unavailable, got %+v", mode, stale)
			}
			allowed, err := client.App.Entitlements.May(context.Background(), "org-1", "sso")
			if err != nil || !allowed {
				t.Fatalf("mode %s: expected May to return true from stale cache, got allowed=%v err=%v", mode, allowed, err)
			}
		}
	})

	t.Run("503 and network error with cold cache fail closed", func(t *testing.T) {
		for _, mode := range []string{"503", "network"} {
			mode := mode
			client := NewClient(&ClientConfig{
				BaseURL:       "https://custd.test",
				APIKey:        "token",
				EnvironmentID: "env-1",
				FlushInterval: time.Hour,
				HTTPClient: stubEntitlementDoer{fn: func(*http.Request) (*http.Response, error) {
					if mode == "503" {
						return jsonHTTPResponse(http.StatusServiceUnavailable, `{"title":"unavailable","status":503}`), nil
					}
					return nil, context.DeadlineExceeded
				}},
			})

			decision, err := client.App.Entitlements.CheckCached(context.Background(), "org-1", EntitlementCheckRequest{Feature: "pro_reports"})
			if err == nil || decision.Allowed {
				t.Fatalf("mode %s: expected cold cache fail-closed error, got decision=%+v err=%v", mode, decision, err)
			}
			allowed, err := client.App.Entitlements.May(context.Background(), "org-1", "pro_reports")
			if err == nil || allowed {
				t.Fatalf("mode %s: expected May cold cache fail-closed error, got allowed=%v err=%v", mode, allowed, err)
			}
		}
	})
}
