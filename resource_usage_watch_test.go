package custd

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

func TestResourceUsageDelay(t *testing.T) {
	now := time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)
	for name, tc := range map[string]struct {
		next     time.Time
		interval int64
		want     time.Duration
	}{
		"waits for the next sample":              {now.Add(9 * time.Second), 15, 9500 * time.Millisecond},
		"a sample time that passed":              {now.Add(-time.Hour), 15, 15 * time.Second},
		"a sample time too far ahead":            {now.Add(time.Hour), 15, 15 * time.Second},
		"no sample time":                         {time.Time{}, 15, 15 * time.Second},
		"no interval never makes a tight loop":   {now, 0, 5 * time.Second},
		"a tiny interval is raised to a minimum": {now.Add(-time.Second), 1, 5 * time.Second},
	} {
		t.Run(name, func(t *testing.T) {
			if got := resourceUsageDelay(ResourceUsageLive{NextSampleAt: tc.next, IntervalSeconds: tc.interval}, now); got != tc.want {
				t.Fatalf("delay = %s, want %s", got, tc.want)
			}
		})
	}
}

func TestWatchResourceUsageWaitsReportsErrorsAndGoesOn(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		start := time.Now()
		refused := errors.New("hosting unavailable")
		var readAt []time.Duration
		read := func(context.Context) (*ResourceUsageLive, error) {
			readAt = append(readAt, time.Since(start))
			if len(readAt) == 2 {
				return nil, refused
			}
			return &ResourceUsageLive{NextSampleAt: time.Now().Add(9 * time.Second), IntervalSeconds: 10}, nil
		}

		var failures []error
		for live, err := range WatchResourceUsage(t.Context(), read) {
			if err != nil {
				failures = append(failures, err)
				if live != nil {
					t.Error("a failed read carried a reading")
				}
			}
			if len(readAt) == 3 {
				break
			}
		}

		want := []time.Duration{0, 9500 * time.Millisecond, 19500 * time.Millisecond}
		if !slices.Equal(readAt, want) {
			t.Fatalf("read at %v, want %v", readAt, want)
		}
		if len(failures) != 1 || !errors.Is(failures[0], refused) {
			t.Fatalf("failures = %v", failures)
		}
	})
}

func TestWatchResourceUsageStopsWhenCancelledWhileWaiting(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		start := time.Now()
		ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
		defer cancel()
		readings := 0
		for _, err := range WatchResourceUsage(ctx, func(context.Context) (*ResourceUsageLive, error) {
			return &ResourceUsageLive{IntervalSeconds: 30}, nil
		}) {
			if err != nil {
				t.Fatal(err)
			}
			readings++
		}
		if readings != 1 || time.Since(start) != 3*time.Second {
			t.Fatalf("%d readings in %s", readings, time.Since(start))
		}
	})
}

func TestWatchResourceUsageDoesNotReportItsOwnCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	for _, err := range WatchResourceUsage(ctx, func(ctx context.Context) (*ResourceUsageLive, error) {
		cancel()
		return nil, ctx.Err()
	}) {
		t.Fatalf("reported %v", err)
	}
}

func TestAppHostingUsageKeepsAMissingReadingApartFromZero(t *testing.T) {
	doer := newCaptureDoer(http.StatusOK, `{"source":"hosted_app","range":"7d","start":"2026-12-18T10:00:00Z","end":"2026-12-25T10:00:00Z","stepSeconds":600,
		"total":{"key":"total","label":"Total","kind":"total","state":"partial","current":{"time":"2026-12-25T10:00:00Z","cpuCores":0},"limits":{}},
		"parts":null,"events":null}`)
	report, err := newAdminTestClient(t, doer, "http://localhost:8080").AppHosting.Usage(t.Context(), appHostingSurfaceEnv, ResourceUsageRangeWeek)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(doer.requests[0].URL, appHostingSurfacePath+"/usage?range=7d") {
		t.Fatalf("url = %s", doer.requests[0].URL)
	}
	current := report.Total.Current
	if current.CPUCores == nil || *current.CPUCores != 0 {
		t.Fatalf("a measured zero read as %v", current.CPUCores)
	}
	if current.MemoryBytes != nil || report.Total.Limits.MemoryBytes != nil {
		t.Fatal("a missing reading or limit read as a number")
	}
}

func TestWatchResourceUsageFollowsAnOwnSystem(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		start := time.Now()
		reads := 0
		for live, err := range WatchResourceUsage(t.Context(), func(context.Context) (*TelemetrySystemLive, error) {
			reads++
			usage := ResourceUsageLive{NextSampleAt: time.Now().Add(9 * time.Second), IntervalSeconds: 10}
			return &TelemetrySystemLive{System: TelemetrySystem{Name: "web-1"}, Usage: usage}, nil
		}) {
			if err != nil || live.System.Name != "web-1" {
				t.Fatalf("reading = %+v, %v", live, err)
			}
			if reads == 2 {
				break
			}
		}
		if waited := time.Since(start); waited != 9500*time.Millisecond {
			t.Fatalf("waited %s", waited)
		}
	})
}
