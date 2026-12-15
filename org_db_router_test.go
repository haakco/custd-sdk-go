package custd

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type fakeOrgDBHandle struct {
	id      int64
	key     string
	version int
	url     string
	closed  atomic.Bool
}

type fakeOrgDBTracker struct {
	mu       sync.Mutex
	nextID   atomic.Int64
	opened   []*fakeOrgDBHandle
	closed   []*fakeOrgDBHandle
	onOpen   func(ctx context.Context, cred OrgDatabaseCredential) error
	closeErr error
}

func (f *fakeOrgDBTracker) open(ctx context.Context, cred OrgDatabaseCredential) (*fakeOrgDBHandle, error) {
	if f.onOpen != nil {
		if err := f.onOpen(ctx, cred); err != nil {
			return nil, err
		}
	}
	h := &fakeOrgDBHandle{
		id:      f.nextID.Add(1),
		key:     cred.Key,
		version: cred.CredentialVersion,
		url:     cred.URL,
	}
	f.mu.Lock()
	f.opened = append(f.opened, h)
	f.mu.Unlock()
	return h, nil
}

func (f *fakeOrgDBTracker) close(h *fakeOrgDBHandle) error {
	h.closed.Store(true)
	f.mu.Lock()
	f.closed = append(f.closed, h)
	f.mu.Unlock()
	return f.closeErr
}

func (f *fakeOrgDBTracker) openCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.opened)
}

func (f *fakeOrgDBTracker) closeCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.closed)
}

func sampleOrgCredential(key string, version int, secret string) OrgDatabaseCredential {
	return OrgDatabaseCredential{
		SchemaVersion:     OrgDatabaseSchemaVersion,
		Key:               key,
		DatabaseUUID:      "0198a3b2-0000-7000-8000-000000000001",
		Engine:            "postgres",
		Host:              "pg.internal",
		Port:              5432,
		Database:          key,
		User:              "app_" + key,
		Password:          secret,
		URL:               fmt.Sprintf("postgres://app_%s:%s@pg.internal:5432/%s?sslmode=require", key, secret, key),
		TLSCAPath:         "/run/hosting/ca.crt",
		CredentialVersion: version,
		DesiredGeneration: int64(version),
	}
}

func writeOrgCredentialFile(t *testing.T, dir, key string, cred OrgDatabaseCredential) {
	t.Helper()
	raw, err := json.Marshal(cred)
	if err != nil {
		t.Fatal(err)
	}
	writeRawFileAtomic(t, filepath.Join(dir, key+".json"), raw)
}

func writeRawFileAtomic(t *testing.T, path string, data []byte) {
	t.Helper()
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(tmp, path); err != nil {
		t.Fatal(err)
	}
}

func TestOrgDBRouterLazyOpenAndCacheHit(t *testing.T) {
	dir := t.TempDir()
	writeOrgCredentialFile(t, dir, "org_alpha", sampleOrgCredential("org_alpha", 1, "pw-alpha-1"))

	tracker := &fakeOrgDBTracker{}
	router, err := NewOrgDBRouter(OrgDBRouterConfig{Dir: dir, RefreshInterval: 0}, tracker.open, tracker.close)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = router.Close() }()

	if tracker.openCount() != 0 {
		t.Fatalf("expected lazy open, got %d opens before lookup", tracker.openCount())
	}

	first, err := router.ForOrganisation(context.Background(), "org_alpha")
	if err != nil {
		t.Fatal(err)
	}
	second, err := router.ForOrganisation(context.Background(), "org_alpha")
	if err != nil {
		t.Fatal(err)
	}

	if first != second {
		t.Fatalf("expected cached handle hit, got different handles (%d vs %d)", first.id, second.id)
	}
	if tracker.openCount() != 1 {
		t.Fatalf("open count = %d, want 1", tracker.openCount())
	}
}

func TestOrgDBRouterCrossOrgIsolationAndMapper(t *testing.T) {
	dir := t.TempDir()
	writeOrgCredentialFile(t, dir, "org_a", sampleOrgCredential("org_a", 1, "pw-a"))
	writeOrgCredentialFile(t, dir, "org_b", sampleOrgCredential("org_b", 1, "pw-b"))

	mapping := map[string]string{
		"uuid-a": "org_a",
		"uuid-b": "org_b",
		"uuid-c": "org_missing",
	}
	tracker := &fakeOrgDBTracker{}
	router, err := NewOrgDBRouter(OrgDBRouterConfig{
		Dir:             dir,
		RefreshInterval: 0,
		KeyForOrganisation: func(orgID string) (string, error) {
			key, ok := mapping[orgID]
			if !ok {
				return "", fmt.Errorf("%w: unknown org", ErrOrgDatabaseUnavailable)
			}
			return key, nil
		},
	}, tracker.open, tracker.close)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = router.Close() }()

	handleA, err := router.ForOrganisation(context.Background(), "uuid-a")
	if err != nil {
		t.Fatal(err)
	}
	handleB, err := router.ForOrganisation(context.Background(), "uuid-b")
	if err != nil {
		t.Fatal(err)
	}
	if handleA == handleB || handleA.key != "org_a" || handleB.key != "org_b" {
		t.Fatalf("cross-org isolation broken: A=%+v B=%+v", handleA, handleB)
	}

	if _, err := router.ForOrganisation(context.Background(), "uuid-c"); !errors.Is(err, ErrOrgDatabaseUnavailable) {
		t.Fatalf("missing org err = %v, want ErrOrgDatabaseUnavailable", err)
	}
	// Missing org C must not disrupt org A.
	againA, err := router.ForOrganisation(context.Background(), "uuid-a")
	if err != nil {
		t.Fatal(err)
	}
	if againA != handleA {
		t.Fatalf("org A handle changed after missing org C lookup")
	}
}

func TestOrgDBRouterRejectsInvalidKeys(t *testing.T) {
	dir := t.TempDir()
	tracker := &fakeOrgDBTracker{}
	router, err := NewOrgDBRouter(OrgDBRouterConfig{Dir: dir}, tracker.open, tracker.close)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = router.Close() }()

	invalid := []string{
		"",
		"   ",
		"../etc",
		"../org_a",
		"_meta",
		"_leading",
		"ORG_A",
		"org-a",
		"org.a",
		"org/a",
		"1org",
		"a" + strings.Repeat("b", 63), // 64 chars > max 63
	}
	for _, key := range invalid {
		if _, err := router.ForOrganisation(context.Background(), key); !errors.Is(err, ErrOrgDatabaseInvalidKey) {
			t.Errorf("key %q: err = %v, want ErrOrgDatabaseInvalidKey", key, err)
		}
	}
	if tracker.openCount() != 0 {
		t.Fatalf("invalid keys opened %d handles", tracker.openCount())
	}
}

func TestOrgDBRouterAtomicKubeletSymlinkSwapHotRotates(t *testing.T) {
	dir := t.TempDir()
	data1 := filepath.Join(dir, "..data_1")
	data2 := filepath.Join(dir, "..data_2")
	if err := os.MkdirAll(data1, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(data2, 0o700); err != nil {
		t.Fatal(err)
	}
	writeOrgCredentialFile(t, data1, "org_rot", sampleOrgCredential("org_rot", 1, "pw-v1"))
	writeOrgCredentialFile(t, data2, "org_rot", sampleOrgCredential("org_rot", 2, "pw-v2"))

	// Kubelet layout: org_rot.json -> ..data/org_rot.json and ..data -> ..data_1.
	if err := os.Symlink("..data_1", filepath.Join(dir, "..data")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join("..data", "org_rot.json"), filepath.Join(dir, "org_rot.json")); err != nil {
		t.Fatal(err)
	}

	tracker := &fakeOrgDBTracker{}
	router, err := NewOrgDBRouter(OrgDBRouterConfig{Dir: dir, RefreshInterval: 0}, tracker.open, tracker.close)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = router.Close() }()

	h1, err := router.ForOrganisation(context.Background(), "org_rot")
	if err != nil {
		t.Fatal(err)
	}
	if h1.version != 1 {
		t.Fatalf("h1.version = %d, want 1", h1.version)
	}

	// Atomically swap ..data -> ..data_2 via tmp symlink + rename (kubelet atomic projection).
	tmpLink := filepath.Join(dir, "..data_tmp")
	if err := os.Symlink("..data_2", tmpLink); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(tmpLink, filepath.Join(dir, "..data")); err != nil {
		t.Fatal(err)
	}

	h2, err := router.ForOrganisation(context.Background(), "org_rot")
	if err != nil {
		t.Fatal(err)
	}
	if h2 == h1 || h2.version != 2 {
		t.Fatalf("expected rotated handle v2, got h2=%+v (h1=%+v)", h2, h1)
	}
	if !h1.closed.Load() {
		t.Fatal("old handle was not closed after rotation")
	}
	if h2.closed.Load() {
		t.Fatal("new handle was unexpectedly closed")
	}

	// Same credentialVersion but changed content digest still rotates.
	writeOrgCredentialFile(t, data2, "org_rot", sampleOrgCredential("org_rot", 2, "pw-v2-changed"))
	h3, err := router.ForOrganisation(context.Background(), "org_rot")
	if err != nil {
		t.Fatal(err)
	}
	if h3 == h2 || !h2.closed.Load() {
		t.Fatalf("expected digest change to hot-swap handle (h2.closed=%v)", h2.closed.Load())
	}
}

func TestOrgDBRouterFileRemovalEvictsImmediatelyAndFailsClosed(t *testing.T) {
	dir := t.TempDir()
	writeOrgCredentialFile(t, dir, "org_gone", sampleOrgCredential("org_gone", 1, "pw-gone"))

	tracker := &fakeOrgDBTracker{}
	router, err := NewOrgDBRouter(OrgDBRouterConfig{Dir: dir, RefreshInterval: 0}, tracker.open, tracker.close)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = router.Close() }()

	h, err := router.ForOrganisation(context.Background(), "org_gone")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(dir, "org_gone.json")); err != nil {
		t.Fatal(err)
	}

	_, err = router.ForOrganisation(context.Background(), "org_gone")
	if !errors.Is(err, ErrOrgDatabaseUnavailable) {
		t.Fatalf("err after removal = %v, want ErrOrgDatabaseUnavailable", err)
	}
	if !h.closed.Load() {
		t.Fatal("cached handle was not closed when credential file was removed")
	}
}

func TestOrgDBRouterCorruptAndBadSchemaFailClosedWithoutSecretLeak(t *testing.T) {
	const secretPassword = "super-secret-password-do-not-leak"
	const secretURL = "postgres://app_org_bad:super-secret-password-do-not-leak@pg.internal:5432/org_bad"

	cred := sampleOrgCredential("org_bad", 1, secretPassword)
	if strings.Contains(cred.String(), secretPassword) || strings.Contains(cred.String(), secretURL) {
		t.Fatalf("OrgDatabaseCredential.String() leaked secret: %s", cred.String())
	}
	if strings.Contains(fmt.Sprintf("%#v", cred), secretPassword) {
		t.Fatalf("OrgDatabaseCredential.GoString() leaked secret: %#v", cred)
	}

	dir := t.TempDir()
	writeOrgCredentialFile(t, dir, "org_bad", cred)

	tracker := &fakeOrgDBTracker{}
	router, err := NewOrgDBRouter(OrgDBRouterConfig{Dir: dir, RefreshInterval: 0}, tracker.open, tracker.close)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = router.Close() }()

	h, err := router.ForOrganisation(context.Background(), "org_bad")
	if err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name string
		raw  string
	}{
		{"corrupt json", `{"schemaVersion":1,"password":"` + secretPassword + `","url":"` + secretURL + `"`},
		{"wrong schemaVersion", `{"schemaVersion":2,"key":"org_bad","password":"` + secretPassword + `","url":"` + secretURL + `"}`},
		{"key mismatch", `{"schemaVersion":1,"key":"other_org","password":"` + secretPassword + `","url":"` + secretURL + `"}`},
		{"empty url", `{"schemaVersion":1,"key":"org_bad","password":"` + secretPassword + `","url":""}`},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			writeRawFileAtomic(t, filepath.Join(dir, "org_bad.json"), []byte(tc.raw))
			_, err := router.ForOrganisation(context.Background(), "org_bad")
			if !errors.Is(err, ErrOrgDatabaseUnavailable) {
				t.Fatalf("err = %v, want ErrOrgDatabaseUnavailable", err)
			}
			if strings.Contains(err.Error(), secretPassword) || strings.Contains(err.Error(), secretURL) {
				t.Fatalf("error leaked secret: %v", err)
			}
		})
	}
	if !h.closed.Load() {
		t.Fatal("cached handle was not closed after corrupt credential payload")
	}
}

func TestOrgDBRouterIdleEvictionAndRefreshInterval(t *testing.T) {
	dir := t.TempDir()
	writeOrgCredentialFile(t, dir, "org_stale", sampleOrgCredential("org_stale", 1, "pw-stale"))
	writeOrgCredentialFile(t, dir, "org_active", sampleOrgCredential("org_active", 1, "pw-active"))

	now := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)
	tracker := &fakeOrgDBTracker{}
	router, err := NewOrgDBRouter(OrgDBRouterConfig{
		Dir:             dir,
		IdleTTL:         5 * time.Minute,
		RefreshInterval: 2 * time.Second,
		Now:             func() time.Time { return now },
	}, tracker.open, tracker.close)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = router.Close() }()

	staleH, err := router.ForOrganisation(context.Background(), "org_stale")
	if err != nil {
		t.Fatal(err)
	}
	activeH, err := router.ForOrganisation(context.Background(), "org_active")
	if err != nil {
		t.Fatal(err)
	}

	// Within RefreshInterval (1s < 2s), cached handle is returned without re-reading disk.
	writeOrgCredentialFile(t, dir, "org_active", sampleOrgCredential("org_active", 2, "pw-active-2"))
	now = now.Add(time.Second)
	cachedActive, err := router.ForOrganisation(context.Background(), "org_active")
	if err != nil {
		t.Fatal(err)
	}
	if cachedActive != activeH {
		t.Fatal("expected RefreshInterval cache hit before 2s elapsed")
	}

	// After 4m, refresh org_active (past RefreshInterval -> picks up v2) while org_stale stays idle.
	now = now.Add(4 * time.Minute)
	activeV2, err := router.ForOrganisation(context.Background(), "org_active")
	if err != nil {
		t.Fatal(err)
	}
	if activeV2 == activeH || activeV2.version != 2 {
		t.Fatalf("expected active org to rotate after RefreshInterval, got %+v", activeV2)
	}

	// Advance 2m more: org_stale is 6m01s idle (>5m), org_active is 2m idle (<=5m).
	now = now.Add(2 * time.Minute)
	evicted := router.EvictIdle(now)
	if evicted != 1 {
		t.Fatalf("evicted = %d, want 1", evicted)
	}
	if !staleH.closed.Load() {
		t.Fatal("stale handle was not closed by EvictIdle")
	}
	if activeV2.closed.Load() {
		t.Fatal("active handle was evicted prematurely")
	}
}

func TestOrgDBRouterForPrincipalAndClose(t *testing.T) {
	dir := t.TempDir()
	writeOrgCredentialFile(t, dir, "org_p", sampleOrgCredential("org_p", 1, "pw-p"))

	tracker := &fakeOrgDBTracker{}
	router, err := NewOrgDBRouter(OrgDBRouterConfig{Dir: dir, RefreshInterval: 0}, tracker.open, tracker.close)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := router.ForPrincipal(context.Background(), nil); !errors.Is(err, ErrOrgDatabaseUnavailable) {
		t.Fatalf("nil principal err = %v, want ErrOrgDatabaseUnavailable", err)
	}
	if _, err := router.ForPrincipal(context.Background(), &ApplicationPrincipal{Subject: "u1"}); !errors.Is(err, ErrOrgDatabaseUnavailable) {
		t.Fatalf("empty org principal err = %v, want ErrOrgDatabaseUnavailable", err)
	}

	h, err := router.ForPrincipal(context.Background(), &ApplicationPrincipal{
		Subject:        "u1",
		OrganisationID: "org_p",
	})
	if err != nil {
		t.Fatal(err)
	}
	if h.key != "org_p" {
		t.Fatalf("handle key = %q, want org_p", h.key)
	}

	if err := router.Close(); err != nil {
		t.Fatal(err)
	}
	if !h.closed.Load() {
		t.Fatal("Close did not close cached handle")
	}
	if _, err := router.ForOrganisation(context.Background(), "org_p"); !errors.Is(err, ErrOrgDatabaseRouterClosed) {
		t.Fatalf("post-close lookup err = %v, want ErrOrgDatabaseRouterClosed", err)
	}
	// Closing twice is a no-op.
	if err := router.Close(); err != nil {
		t.Fatalf("second Close err = %v", err)
	}
}

func TestOrgDBRouterMetaAndDefaultsAndSQLConstructor(t *testing.T) {
	dir := t.TempDir()
	t.Setenv(EnvHostingDatabaseCredentialsDir, dir)

	cfg := DefaultOrgDBRouterConfig()
	if cfg.Dir != dir || cfg.IdleTTL != DefaultOrgDBIdleTTL || cfg.RefreshInterval != DefaultOrgDBRefreshInterval {
		t.Fatalf("DefaultOrgDBRouterConfig = %+v", cfg)
	}

	metaJSON := `{"schemaVersion":1,"desiredGeneration":7,"credentialRevision":3,"keys":["org_a","org_b"],"digest":"sha256:abc"}`
	writeRawFileAtomic(t, filepath.Join(dir, "_meta.json"), []byte(metaJSON))

	tracker := &fakeOrgDBTracker{}
	router, err := NewOrgDBRouter(OrgDBRouterConfig{}, tracker.open, tracker.close)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = router.Close() }()

	meta, err := router.Meta()
	if err != nil {
		t.Fatal(err)
	}
	if meta.SchemaVersion != 1 || meta.DesiredGeneration != 7 || meta.CredentialRevision != 3 || len(meta.Keys) != 2 || meta.Digest != "sha256:abc" {
		t.Fatalf("meta = %+v", meta)
	}

	if _, err := NewSQLOrgDBRouter(OrgDBRouterConfig{}, " ", 0, 0); err == nil {
		t.Fatal("NewSQLOrgDBRouter accepted empty driver name")
	}
	sqlRouter, err := NewSQLOrgDBRouter(OrgDBRouterConfig{Dir: dir}, "nonexistent_test_driver", 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = sqlRouter.Close() }()
	writeOrgCredentialFile(t, dir, "org_sql", sampleOrgCredential("org_sql", 1, "pw-sql-secret"))
	if _, err := sqlRouter.ForOrganisation(context.Background(), "org_sql"); !errors.Is(err, ErrOrgDatabaseUnavailable) {
		t.Fatalf("sql open with unknown driver err = %v, want ErrOrgDatabaseUnavailable", err)
	} else if strings.Contains(err.Error(), "pw-sql-secret") {
		t.Fatalf("sql open error leaked secret: %v", err)
	}
}

func TestOrgDBRouterPerKeyLockingDoesNotBlockOtherOrgs(t *testing.T) {
	dir := t.TempDir()
	writeOrgCredentialFile(t, dir, "org_slow", sampleOrgCredential("org_slow", 1, "pw-slow"))
	writeOrgCredentialFile(t, dir, "org_fast", sampleOrgCredential("org_fast", 1, "pw-fast"))

	slowStarted := make(chan struct{})
	releaseSlow := make(chan struct{})
	var slowOpens atomic.Int32

	tracker := &fakeOrgDBTracker{
		onOpen: func(_ context.Context, cred OrgDatabaseCredential) error {
			if cred.Key == "org_slow" {
				if slowOpens.Add(1) == 1 {
					close(slowStarted)
					<-releaseSlow
				}
			}
			return nil
		},
	}
	router, err := NewOrgDBRouter(OrgDBRouterConfig{Dir: dir, RefreshInterval: 0}, tracker.open, tracker.close)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = router.Close() }()

	// Launch two concurrent lookups for org_slow; only one open should happen.
	var wg sync.WaitGroup
	handles := make([]*fakeOrgDBHandle, 2)
	for i := range 2 {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			h, err := router.ForOrganisation(context.Background(), "org_slow")
			if err != nil {
				t.Errorf("org_slow lookup %d failed: %v", idx, err)
				return
			}
			handles[idx] = h
		}(i)
	}

	<-slowStarted

	// While org_slow is blocked inside openFn, org_fast must complete immediately.
	fastDone := make(chan error, 1)
	go func() {
		_, err := router.ForOrganisation(context.Background(), "org_fast")
		fastDone <- err
	}()
	select {
	case err := <-fastDone:
		if err != nil {
			t.Fatalf("org_fast failed while org_slow open in progress: %v", err)
		}
	case <-time.After(2 * time.Second):
		close(releaseSlow)
		t.Fatal("org_fast was blocked by org_slow open")
	}

	close(releaseSlow)
	wg.Wait()

	if slowOpens.Load() != 1 {
		t.Fatalf("org_slow opened %d times, want 1", slowOpens.Load())
	}
	if handles[0] == nil || handles[0] != handles[1] {
		t.Fatalf("concurrent org_slow callers did not share the same handle")
	}
}

func TestOrgDBRouterConcurrentRaceStress(t *testing.T) {
	dir := t.TempDir()
	orgs := []string{"org_one", "org_two", "org_three", "org_four"}
	for _, key := range orgs {
		writeOrgCredentialFile(t, dir, key, sampleOrgCredential(key, 1, "pw-1-"+key))
	}

	tracker := &fakeOrgDBTracker{}
	router, err := NewOrgDBRouter(OrgDBRouterConfig{
		Dir:             dir,
		IdleTTL:         10 * time.Millisecond,
		RefreshInterval: 0,
	}, tracker.open, tracker.close)
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	var wg sync.WaitGroup

	// Readers hammering all orgs concurrently.
	for i := range 8 {
		wg.Add(1)
		go func(worker int) {
			defer wg.Done()
			for n := 0; n < 40; n++ {
				key := orgs[(worker+n)%len(orgs)]
				h, err := router.ForOrganisation(ctx, key)
				if err != nil {
					if !errors.Is(err, ErrOrgDatabaseUnavailable) && !errors.Is(err, ErrOrgDatabaseRouterClosed) {
						t.Errorf("unexpected error for %s: %v", key, err)
					}
					continue
				}
				if h.key != key {
					t.Errorf("cross-org handle mismatch: got %s for %s", h.key, key)
				}
			}
		}(i)
	}

	// Mutator rotating credentials, removing & restoring org_four, and running EvictIdle.
	wg.Add(1)
	go func() {
		defer wg.Done()
		for v := 2; v <= 8; v++ {
			writeOrgCredentialFile(t, dir, "org_one", sampleOrgCredential("org_one", v, fmt.Sprintf("pw-%d", v)))
			if v%2 == 0 {
				_ = os.Remove(filepath.Join(dir, "org_four.json"))
			} else {
				writeOrgCredentialFile(t, dir, "org_four", sampleOrgCredential("org_four", v, fmt.Sprintf("pw-%d", v)))
			}
			router.EvictIdle(time.Now().Add(time.Minute))
			time.Sleep(time.Millisecond)
		}
	}()

	wg.Wait()
	cancel()

	if err := router.Close(); err != nil {
		t.Fatal(err)
	}
	if opened, closed := tracker.openCount(), tracker.closeCount(); opened != closed {
		t.Fatalf("handle leak detected: opened=%d closed=%d", opened, closed)
	}
}
