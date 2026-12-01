package custd

import (
	"context"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"sync"
	"time"
)

// applicationSigningKeys caches the issuer's RSA signing keys. The set is
// re-read when it is older than the refresh interval and when a token names a
// key it does not hold, so a key rotation needs no restart. Fetches are at
// least minApplicationKeysRefetch apart, so unknown key IDs cannot flood the
// issuer; a failed re-read keeps serving the keys already held.
type applicationSigningKeys struct {
	url      string
	client   *http.Client
	interval time.Duration
	now      func() time.Time

	mu          sync.Mutex
	keys        map[string]*rsa.PublicKey
	loadedAt    time.Time
	attemptedAt time.Time
	fetchErr    error
}

func newApplicationSigningKeys(
	url string, client *http.Client, interval time.Duration, now func() time.Time,
) *applicationSigningKeys {
	if client == nil {
		client = &http.Client{Timeout: applicationKeysFetchTimeout}
	}
	if interval <= 0 {
		interval = defaultApplicationKeysInterval
	}
	return &applicationSigningKeys{url: url, client: client, interval: interval, now: now}
}

func (s *applicationSigningKeys) key(ctx context.Context, keyID string) (*rsa.PublicKey, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	key, known := s.keys[keyID]
	stale := s.keys == nil || now.Sub(s.loadedAt) >= s.interval
	if (stale || !known) && now.Sub(s.attemptedAt) >= minApplicationKeysRefetch {
		s.attemptedAt = now
		fetched, err := s.fetch(ctx)
		s.fetchErr = err
		if err == nil {
			s.keys, s.loadedAt = fetched, now
		}
		key, known = s.keys[keyID]
	}
	if known {
		return key, nil
	}
	// After a failed read an unknown key may be a rotation we could not see.
	if s.fetchErr != nil {
		return nil, s.fetchErr
	}
	return nil, fmt.Errorf("%w: token signing key is not published", ErrApplicationTokenRefused)
}

type applicationJWK struct {
	KeyType string `json:"kty"`
	KeyID   string `json:"kid"`
	Use     string `json:"use"`
	N       string `json:"n"`
	E       string `json:"e"`
}

func (s *applicationSigningKeys) fetch(ctx context.Context) (map[string]*rsa.PublicKey, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, s.url, nil)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrApplicationTokenKeysUnavailable, err)
	}
	request.Header.Set("Accept", "application/json")
	response, err := s.client.Do(request)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrApplicationTokenKeysUnavailable, err)
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%w: JWKS answered HTTP %d", ErrApplicationTokenKeysUnavailable, response.StatusCode)
	}
	var set struct {
		Keys []applicationJWK `json:"keys"`
	}
	if err := json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(&set); err != nil {
		return nil, fmt.Errorf("%w: decode JWKS: %w", ErrApplicationTokenKeysUnavailable, err)
	}
	keys := make(map[string]*rsa.PublicKey, len(set.Keys))
	for _, jwk := range set.Keys {
		if key := jwk.rsaSigningKey(); key != nil {
			keys[jwk.KeyID] = key
		}
	}
	if len(keys) == 0 {
		return nil, fmt.Errorf("%w: JWKS has no RSA signing keys", ErrApplicationTokenKeysUnavailable)
	}
	return keys, nil
}

// rsaSigningKey returns the key, or nil for a key that is not an RSA signing key.
func (k applicationJWK) rsaSigningKey() *rsa.PublicKey {
	if k.KeyType != "RSA" || k.KeyID == "" || (k.Use != "" && k.Use != "sig") {
		return nil
	}
	modulus, errN := base64.RawURLEncoding.DecodeString(k.N)
	exponent, errE := base64.RawURLEncoding.DecodeString(k.E)
	if errN != nil || errE != nil || len(modulus) < 256 || len(exponent) == 0 || len(exponent) > 4 {
		return nil
	}
	e := new(big.Int).SetBytes(exponent)
	return &rsa.PublicKey{N: new(big.Int).SetBytes(modulus), E: int(e.Int64())}
}
