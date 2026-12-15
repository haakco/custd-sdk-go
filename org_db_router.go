package custd

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

const (
	// DefaultHostingDatabaseCredentialsDir is the Hosting live mounted Secret directory
	// carrying per-database credential JSON files and `_meta.json`.
	DefaultHostingDatabaseCredentialsDir = "/run/hosting/databases"

	// EnvHostingDatabaseCredentialsDir overrides DefaultHostingDatabaseCredentialsDir when
	// OrgDBRouterConfig.Dir is empty.
	EnvHostingDatabaseCredentialsDir = "HOSTING_DATABASE_CREDENTIALS_DIR"

	// DefaultOrgDBIdleTTL is the default idle duration after which EvictIdle closes a pool.
	DefaultOrgDBIdleTTL = 5 * time.Minute

	// DefaultOrgDBRefreshInterval is the default minimum interval between credential file reads
	// per key returned by DefaultOrgDBRouterConfig.
	DefaultOrgDBRefreshInterval = 2 * time.Second

	// DefaultOrgDBMaxOpenConns is the default per-organisation SQL pool cap for NewSQLOrgDBRouter.
	DefaultOrgDBMaxOpenConns = 4

	// DefaultOrgDBMaxIdleConns is the default per-organisation idle SQL connection count.
	DefaultOrgDBMaxIdleConns = 1

	// DefaultOrgDBConnMaxIdleTime bounds how long an idle SQL connection stays open per org pool.
	DefaultOrgDBConnMaxIdleTime = 2 * time.Minute

	// OrgDatabaseSchemaVersion is the supported credential file schemaVersion.
	OrgDatabaseSchemaVersion = 1
)

var (
	// ErrOrgDatabaseUnavailable reports that an organisation's database credential is missing,
	// malformed, or could not be opened.
	ErrOrgDatabaseUnavailable = errors.New("custd: organisation database unavailable")

	// ErrOrgDatabaseInvalidKey reports that a mapped database key violates the Hosting key grammar.
	ErrOrgDatabaseInvalidKey = errors.New("custd: invalid organisation database key")

	// ErrOrgDatabaseRouterClosed reports that a lookup arrived after Close.
	ErrOrgDatabaseRouterClosed = errors.New("custd: organisation database router closed")

	orgDatabaseKeyPattern = regexp.MustCompile(`^[a-z][a-z0-9_]{0,62}$`)
)

// OrgDatabaseCredential is one `<dir>/<key>.json` record in the Hosting live mounted database
// credentials directory. Password and URL are secrets and are never included in String or GoString.
type OrgDatabaseCredential struct {
	SchemaVersion     int    `json:"schemaVersion"`
	Key               string `json:"key"`
	DatabaseUUID      string `json:"databaseUuid"`
	Engine            string `json:"engine"`
	Host              string `json:"host"`
	Port              int    `json:"port"`
	Database          string `json:"database"`
	User              string `json:"user"`
	Password          string `json:"password"`
	URL               string `json:"url"`
	TLSCAPath         string `json:"tlsCaPath,omitempty"`
	CredentialVersion int    `json:"credentialVersion"`
	DesiredGeneration int64  `json:"desiredGeneration"`
}

// String formats non-secret metadata only; Password and URL are always omitted.
func (c OrgDatabaseCredential) String() string {
	return fmt.Sprintf(
		"OrgDatabaseCredential{key=%q databaseUuid=%q engine=%q host=%q port=%d database=%q user=%q credentialVersion=%d desiredGeneration=%d}",
		c.Key, c.DatabaseUUID, c.Engine, c.Host, c.Port, c.Database, c.User, c.CredentialVersion, c.DesiredGeneration,
	)
}

// GoString formats non-secret metadata only so `%#v` cannot leak Password or URL.
func (c OrgDatabaseCredential) GoString() string {
	return c.String()
}

// OrgDatabaseMeta describes `<dir>/_meta.json` in the Hosting live mounted database credentials
// directory.
type OrgDatabaseMeta struct {
	SchemaVersion      int      `json:"schemaVersion"`
	DesiredGeneration  int64    `json:"desiredGeneration"`
	CredentialRevision int64    `json:"credentialRevision"`
	Keys               []string `json:"keys"`
	Digest             string   `json:"digest"`
}

// OrgDBRouterConfig configures an OrgDBRouter.
type OrgDBRouterConfig struct {
	// Dir is the mounted database credentials directory. Empty defaults to
	// os.Getenv("HOSTING_DATABASE_CREDENTIALS_DIR"), else "/run/hosting/databases".
	Dir string
	// IdleTTL bounds how long an unused handle stays cached before EvictIdle closes it.
	// Zero defaults to 5m.
	IdleTTL time.Duration
	// RefreshInterval is the minimum interval between credential file reads for a cached key.
	// Zero checks the credential file on every call; DefaultOrgDBRouterConfig sets 2s.
	RefreshInterval time.Duration
	// KeyForOrganisation maps an organisation ID to its Hosting database key.
	// Nil validates organisationID directly as a Hosting database key.
	KeyForOrganisation func(organisationID string) (string, error)
	// Now provides the current time; nil defaults to time.Now.
	Now func() time.Time
}

// DefaultOrgDBRouterConfig returns production defaults for OrgDBRouter.
func DefaultOrgDBRouterConfig() OrgDBRouterConfig {
	return OrgDBRouterConfig{
		Dir:             resolveOrgDBDir(""),
		IdleTTL:         DefaultOrgDBIdleTTL,
		RefreshInterval: DefaultOrgDBRefreshInterval,
	}
}

// ValidateOrgDatabaseKey checks that key matches Hosting's strict database key grammar
// (`^[a-z][a-z0-9_]{0,62}$`), rejecting traversal segments, punctuation, and uppercase characters.
func ValidateOrgDatabaseKey(key string) error {
	if !orgDatabaseKeyPattern.MatchString(key) {
		return fmt.Errorf("%w: %q", ErrOrgDatabaseInvalidKey, key)
	}
	return nil
}

// ReadOrgDatabaseMeta reads and validates `<dir>/_meta.json` without leaking file contents.
func ReadOrgDatabaseMeta(dir string) (*OrgDatabaseMeta, error) {
	resolvedDir := resolveOrgDBDir(dir)
	raw, err := os.ReadFile(filepath.Join(resolvedDir, "_meta.json"))
	if err != nil {
		return nil, fmt.Errorf("%w: read metadata: %w", ErrOrgDatabaseUnavailable, err)
	}
	var meta OrgDatabaseMeta
	if err := json.Unmarshal(raw, &meta); err != nil {
		return nil, fmt.Errorf("%w: invalid metadata payload", ErrOrgDatabaseUnavailable)
	}
	if meta.SchemaVersion != OrgDatabaseSchemaVersion {
		return nil, fmt.Errorf("%w: unsupported metadata schema version %d", ErrOrgDatabaseUnavailable, meta.SchemaVersion)
	}
	return &meta, nil
}

// OrgDBRouter lazily opens, caches, hot-rotates, and evicts per-organisation database handles
// backed by Hosting's live mounted database credentials directory. It is safe for concurrent use.
type OrgDBRouter[T any] struct {
	dir                string
	idleTTL            time.Duration
	refreshInterval    time.Duration
	keyForOrganisation func(string) (string, error)
	now                func() time.Time
	openFn             func(context.Context, OrgDatabaseCredential) (T, error)
	closeFn            func(T) error

	mu     sync.Mutex
	closed bool
	slots  map[string]*orgDBSlot[T]
}

type orgDBSlot[T any] struct {
	mu        sync.Mutex
	hasHandle bool
	handle    T
	version   int
	digest    [sha256.Size]byte
	lastUsed  time.Time
	checkedAt time.Time
}

// NewOrgDBRouter creates a generic organisation-to-database handle router.
func NewOrgDBRouter[T any](
	cfg OrgDBRouterConfig,
	open func(context.Context, OrgDatabaseCredential) (T, error),
	closeFn func(T) error,
) (*OrgDBRouter[T], error) {
	if open == nil {
		return nil, errors.New("custd: open function is required")
	}
	if cfg.IdleTTL < 0 {
		return nil, errors.New("custd: idle TTL must not be negative")
	}
	if cfg.RefreshInterval < 0 {
		return nil, errors.New("custd: refresh interval must not be negative")
	}

	idleTTL := cfg.IdleTTL
	if idleTTL == 0 {
		idleTTL = DefaultOrgDBIdleTTL
	}
	keyMapper := cfg.KeyForOrganisation
	if keyMapper == nil {
		keyMapper = defaultKeyForOrganisation
	}
	nowFn := cfg.Now
	if nowFn == nil {
		nowFn = time.Now
	}

	return &OrgDBRouter[T]{
		dir:                resolveOrgDBDir(cfg.Dir),
		idleTTL:            idleTTL,
		refreshInterval:    cfg.RefreshInterval,
		keyForOrganisation: keyMapper,
		now:                nowFn,
		openFn:             open,
		closeFn:            closeFn,
		slots:              make(map[string]*orgDBSlot[T]),
	}, nil
}

// NewSQLOrgDBRouter creates an OrgDBRouter managing small stdlib *sql.DB pools per organisation.
func NewSQLOrgDBRouter(
	cfg OrgDBRouterConfig,
	driverName string,
	maxOpenConns int,
	maxIdleConns int,
) (*OrgDBRouter[*sql.DB], error) {
	if strings.TrimSpace(driverName) == "" {
		return nil, errors.New("custd: sql driver name is required")
	}
	if maxOpenConns <= 0 {
		maxOpenConns = DefaultOrgDBMaxOpenConns
	}
	if maxIdleConns <= 0 {
		maxIdleConns = DefaultOrgDBMaxIdleConns
	}
	if maxIdleConns > maxOpenConns {
		maxIdleConns = maxOpenConns
	}

	openFn := func(_ context.Context, cred OrgDatabaseCredential) (*sql.DB, error) {
		db, err := sql.Open(driverName, cred.URL)
		if err != nil {
			return nil, fmt.Errorf("open sql handle for key %q", cred.Key)
		}
		db.SetMaxOpenConns(maxOpenConns)
		db.SetMaxIdleConns(maxIdleConns)
		db.SetConnMaxIdleTime(DefaultOrgDBConnMaxIdleTime)
		return db, nil
	}
	closeFn := func(db *sql.DB) error {
		if db == nil {
			return nil
		}
		return db.Close()
	}
	return NewOrgDBRouter(cfg, openFn, closeFn)
}

// Meta reads `<dir>/_meta.json` from the router's configured credentials directory.
func (r *OrgDBRouter[T]) Meta() (*OrgDatabaseMeta, error) {
	return ReadOrgDatabaseMeta(r.dir)
}

// ForPrincipal returns the database handle for principal.OrganisationID, failing closed when
// principal is nil or carries no OrganisationID.
func (r *OrgDBRouter[T]) ForPrincipal(ctx context.Context, principal *ApplicationPrincipal) (T, error) {
	var zero T
	if principal == nil || strings.TrimSpace(principal.OrganisationID) == "" {
		return zero, fmt.Errorf("%w: missing organisation principal", ErrOrgDatabaseUnavailable)
	}
	return r.ForOrganisation(ctx, principal.OrganisationID)
}

// ForOrganisation resolves organisationID to its validated Hosting database key, verifies the
// mounted credential file, and returns a live handle (hot-swapping on credential changes and
// failing closed if the credential file disappears or becomes invalid).
func (r *OrgDBRouter[T]) ForOrganisation(ctx context.Context, organisationID string) (T, error) {
	var zero T
	if r.isClosed() {
		return zero, ErrOrgDatabaseRouterClosed
	}
	key, err := r.resolveKey(organisationID)
	if err != nil {
		return zero, err
	}
	slot, err := r.slotForKey(key)
	if err != nil {
		return zero, err
	}

	slot.mu.Lock()
	defer slot.mu.Unlock()

	if r.isClosed() {
		return zero, ErrOrgDatabaseRouterClosed
	}
	now := r.now()
	if slot.hasHandle && r.refreshInterval > 0 && now.Sub(slot.checkedAt) < r.refreshInterval {
		slot.lastUsed = now
		return slot.handle, nil
	}
	return r.refreshAndGetLocked(ctx, key, slot, now)
}

// EvictIdle closes and removes cached handles unused for longer than IdleTTL, returning the count.
func (r *OrgDBRouter[T]) EvictIdle(now time.Time) int {
	if now.IsZero() {
		now = r.now()
	}
	slots := r.snapshotSlots()
	evicted := 0
	for _, slot := range slots {
		slot.mu.Lock()
		if slot.hasHandle && now.Sub(slot.lastUsed) > r.idleTTL {
			_ = r.evictSlotLocked(slot)
			evicted++
		}
		slot.mu.Unlock()
	}
	return evicted
}

// Close closes every cached handle and causes all subsequent lookups to return
// ErrOrgDatabaseRouterClosed.
func (r *OrgDBRouter[T]) Close() error {
	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		return nil
	}
	r.closed = true
	slots := make([]*orgDBSlot[T], 0, len(r.slots))
	for _, slot := range r.slots {
		slots = append(slots, slot)
	}
	r.slots = nil
	r.mu.Unlock()

	var closeErrs []error
	for _, slot := range slots {
		slot.mu.Lock()
		if err := r.evictSlotLocked(slot); err != nil {
			closeErrs = append(closeErrs, err)
		}
		slot.mu.Unlock()
	}
	return errors.Join(closeErrs...)
}

func (r *OrgDBRouter[T]) refreshAndGetLocked(
	ctx context.Context,
	key string,
	slot *orgDBSlot[T],
	now time.Time,
) (T, error) {
	var zero T
	cred, digest, err := r.readCredentialFile(key)
	if err != nil {
		_ = r.evictSlotLocked(slot)
		return zero, err
	}

	if slot.hasHandle && slot.version == cred.CredentialVersion && slot.digest == digest {
		slot.lastUsed = now
		slot.checkedAt = now
		return slot.handle, nil
	}

	newHandle, err := r.openFn(ctx, cred)
	if err != nil {
		return zero, fmt.Errorf("%w: open handle for key %q: %w", ErrOrgDatabaseUnavailable, key, err)
	}
	if r.isClosed() {
		_ = r.closeHandle(newHandle)
		return zero, ErrOrgDatabaseRouterClosed
	}

	oldHandle := slot.handle
	hadOld := slot.hasHandle
	slot.handle = newHandle
	slot.hasHandle = true
	slot.version = cred.CredentialVersion
	slot.digest = digest
	slot.lastUsed = now
	slot.checkedAt = now

	if hadOld {
		_ = r.closeHandle(oldHandle)
	}
	return newHandle, nil
}

func (r *OrgDBRouter[T]) readCredentialFile(key string) (OrgDatabaseCredential, [sha256.Size]byte, error) {
	var zeroCred OrgDatabaseCredential
	var zeroDigest [sha256.Size]byte

	path := filepath.Join(r.dir, key+".json")
	raw, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return zeroCred, zeroDigest, fmt.Errorf("%w: credential file missing for key %q", ErrOrgDatabaseUnavailable, key)
		}
		return zeroCred, zeroDigest, fmt.Errorf("%w: read credential file for key %q", ErrOrgDatabaseUnavailable, key)
	}

	var cred OrgDatabaseCredential
	if err := json.Unmarshal(raw, &cred); err != nil {
		return zeroCred, zeroDigest, fmt.Errorf("%w: invalid credential json for key %q", ErrOrgDatabaseUnavailable, key)
	}
	if err := validateOrgDatabaseCredential(key, cred); err != nil {
		return zeroCred, zeroDigest, err
	}
	return cred, sha256.Sum256(raw), nil
}

func validateOrgDatabaseCredential(expectedKey string, cred OrgDatabaseCredential) error {
	if cred.SchemaVersion != OrgDatabaseSchemaVersion {
		return fmt.Errorf("%w: unsupported schema version %d for key %q", ErrOrgDatabaseUnavailable, cred.SchemaVersion, expectedKey)
	}
	if cred.Key != expectedKey {
		return fmt.Errorf("%w: credential key mismatch for key %q", ErrOrgDatabaseUnavailable, expectedKey)
	}
	if strings.TrimSpace(cred.URL) == "" {
		return fmt.Errorf("%w: missing database url for key %q", ErrOrgDatabaseUnavailable, expectedKey)
	}
	return nil
}

func (r *OrgDBRouter[T]) resolveKey(organisationID string) (string, error) {
	if strings.TrimSpace(organisationID) == "" {
		return "", fmt.Errorf("%w: empty organisation id", ErrOrgDatabaseInvalidKey)
	}
	key, err := r.keyForOrganisation(organisationID)
	if err != nil {
		return "", err
	}
	if err := ValidateOrgDatabaseKey(key); err != nil {
		return "", err
	}
	return key, nil
}

func (r *OrgDBRouter[T]) slotForKey(key string) (*orgDBSlot[T], error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return nil, ErrOrgDatabaseRouterClosed
	}
	slot, ok := r.slots[key]
	if !ok {
		slot = &orgDBSlot[T]{}
		r.slots[key] = slot
	}
	return slot, nil
}

func (r *OrgDBRouter[T]) snapshotSlots() []*orgDBSlot[T] {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return nil
	}
	slots := make([]*orgDBSlot[T], 0, len(r.slots))
	for _, slot := range r.slots {
		slots = append(slots, slot)
	}
	return slots
}

func (r *OrgDBRouter[T]) isClosed() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.closed
}

func (r *OrgDBRouter[T]) evictSlotLocked(slot *orgDBSlot[T]) error {
	if !slot.hasHandle {
		return nil
	}
	var zero T
	old := slot.handle
	slot.handle = zero
	slot.hasHandle = false
	slot.version = 0
	slot.digest = [sha256.Size]byte{}
	slot.lastUsed = time.Time{}
	slot.checkedAt = time.Time{}
	return r.closeHandle(old)
}

func (r *OrgDBRouter[T]) closeHandle(handle T) error {
	if r.closeFn == nil {
		return nil
	}
	return r.closeFn(handle)
}

func defaultKeyForOrganisation(organisationID string) (string, error) {
	if err := ValidateOrgDatabaseKey(organisationID); err != nil {
		return "", err
	}
	return organisationID, nil
}

func resolveOrgDBDir(dir string) string {
	if trimmed := strings.TrimSpace(dir); trimmed != "" {
		return trimmed
	}
	if envDir := strings.TrimSpace(os.Getenv(EnvHostingDatabaseCredentialsDir)); envDir != "" {
		return envDir
	}
	return DefaultHostingDatabaseCredentialsDir
}
