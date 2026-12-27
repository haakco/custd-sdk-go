package custd

import (
	"cmp"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/zalando/go-keyring"
)

// A credential store limits how large one entry may be: Windows Credential Manager allows
// 2560 bytes, which is 1280 characters for the stores that write UTF-16. A token signed with
// a 4096-bit key is larger, so a large credential is split across numbered part entries.
//
// The account's own entry is the commit point. It holds either the credential itself or a
// manifest naming a slot and the checksum of its parts. A save writes the slot the manifest does
// not name and only then replaces the manifest, so a crash at any moment leaves the old
// credential or the new one, never a mix.
//
// Savers hold the account's lock (sign_in_lock.go). Version 3.203.0 has no lock and may be
// writing either of its slots at any moment, so a save never writes or removes those; only
// clearing the credential does.
const maxCredentialEntryLength = 1200

var (
	credentialSlots       = [2]string{"c", "d"}
	legacyCredentialSlots = [2]string{"a", "b"}
)

// credentialLoadAttempts covers a load that meets another process replacing the credential.
const credentialLoadAttempts = 3

type credentialManifest struct {
	Slot   string `json:"slot"`
	Parts  int    `json:"parts"`
	SHA256 string `json:"sha256"`
}

// credentialEntries is one service's entries in the credential store. get reports
// keyring.ErrNotFound for a missing entry.
type credentialEntries interface {
	get(account string) (string, error)
	set(account, value string) error
	remove(account string) error
}

type keyringEntries struct{ service string }

func (k keyringEntries) get(account string) (string, error) { return keyring.Get(k.service, account) }

func (k keyringEntries) set(account, value string) error {
	return keyring.Set(k.service, account, value)
}

func (k keyringEntries) remove(account string) error {
	err := keyring.Delete(k.service, account)
	if errors.Is(err, keyring.ErrNotFound) {
		return nil
	}
	return err
}

func credentialPartAccount(account, slot string, index int) string {
	return fmt.Sprintf("%s#%s#%d", account, slot, index)
}

// windowsCredentialTarget returns the canonical Windows Credential Manager target name shared
// by every Custd SDK. Matches github.com/zalando/go-keyring, which always writes service:account.
func windowsCredentialTarget(service, account string) string {
	return service + ":" + account
}

// loadCredential returns the stored credential. One whose parts are missing or do not match
// their checksum counts as not found: the person signs in again, which replaces it.
func loadCredential(entries credentialEntries, account string) (string, error) {
	for range credentialLoadAttempts {
		stored, err := entries.get(account)
		if err != nil {
			return "", err
		}
		manifest, split := parseCredentialManifest(stored)
		if !split {
			return stored, nil
		}
		credential, err := joinCredentialParts(entries, account, manifest)
		if err == nil || !errors.Is(err, keyring.ErrNotFound) {
			return credential, err
		}
	}
	return "", keyring.ErrNotFound
}

func parseCredentialManifest(stored string) (credentialManifest, bool) {
	var manifest credentialManifest
	if err := json.Unmarshal([]byte(stored), &manifest); err != nil {
		return credentialManifest{}, false
	}
	return manifest, manifest.Parts > 0
}

func joinCredentialParts(entries credentialEntries, account string, manifest credentialManifest) (string, error) {
	var joined strings.Builder
	for index := range manifest.Parts {
		part, err := entries.get(credentialPartAccount(account, manifest.Slot, index))
		if err != nil {
			return "", err
		}
		joined.WriteString(part)
	}
	if credentialChecksum(joined.String()) != manifest.SHA256 {
		return "", keyring.ErrNotFound
	}
	credential, err := base64.StdEncoding.DecodeString(joined.String())
	return string(credential), err
}

func credentialChecksum(encoded string) string {
	sum := sha256.Sum256([]byte(encoded))
	return hex.EncodeToString(sum[:])
}

func saveCredential(entries credentialEntries, account, credential string) error {
	if len(credential) <= maxCredentialEntryLength {
		if err := entries.set(account, credential); err != nil {
			return err
		}
		removeReplacedParts(entries, account, credentialSlots[:]...)
		return nil
	}
	current, err := entries.get(account)
	if err != nil && !errors.Is(err, keyring.ErrNotFound) {
		return err
	}
	slot, replaced := credentialSlots[0], credentialSlots[1]
	if manifest, split := parseCredentialManifest(current); split && manifest.Slot == slot {
		slot, replaced = replaced, slot
	}
	manifest, err := writeCredentialParts(entries, account, slot, credential)
	if err != nil {
		return err
	}
	if err := entries.set(account, manifest); err != nil {
		return err
	}
	removeReplacedParts(entries, account, replaced)
	return nil
}

// writeCredentialParts fills one slot and returns the manifest that commits it.
func writeCredentialParts(entries credentialEntries, account, slot, credential string) (string, error) {
	encoded := base64.StdEncoding.EncodeToString([]byte(credential))
	parts := 0
	for start := 0; start < len(encoded); start += maxCredentialEntryLength {
		part := encoded[start:min(start+maxCredentialEntryLength, len(encoded))]
		if err := entries.set(credentialPartAccount(account, slot, parts), part); err != nil {
			return "", err
		}
		parts++
	}
	manifest, err := json.Marshal(credentialManifest{Slot: slot, Parts: parts, SHA256: credentialChecksum(encoded)})
	return string(manifest), err
}

// removeReplacedParts tidies up after a committed save. The new credential is already stored,
// so a failure here must not fail the sign-in; the next save or clear removes what is left.
func removeReplacedParts(entries credentialEntries, account string, slots ...string) {
	for _, slot := range slots {
		_ = clearCredentialSlot(entries, account, slot)
	}
}

func clearCredential(entries credentialEntries, account string) error {
	err := entries.remove(account)
	for _, slot := range append(credentialSlots[:], legacyCredentialSlots[:]...) {
		err = errors.Join(err, clearCredentialSlot(entries, account, slot))
	}
	return err
}

// clearCredentialSlot removes the last part first, so an interrupted clear never leaves a gap
// that would hide the remaining parts from the next one.
func clearCredentialSlot(entries credentialEntries, account, slot string) error {
	count := 0
	for ; ; count++ {
		_, err := entries.get(credentialPartAccount(account, slot, count))
		if errors.Is(err, keyring.ErrNotFound) {
			break
		}
		if err != nil {
			return err
		}
	}
	for index := count - 1; index >= 0; index-- {
		if err := entries.remove(credentialPartAccount(account, slot, index)); err != nil {
			return err
		}
	}
	return nil
}

// storedCredential reads the shared format and what each SDK stored up to v3.203.0: JavaScript
// kept milliseconds, Python kept fractions of a second and Rust used its own names.
type storedCredential struct {
	AccessToken      string   `json:"accessToken"`
	RefreshToken     string   `json:"refreshToken"`
	ExpiresAt        *float64 `json:"expiresAt"`
	ExpiresAtMs      *float64 `json:"expiresAtMs"`
	RustAccessToken  string   `json:"access_token"`
	RustRefreshToken string   `json:"refresh_token"`
	RustExpiresAt    *float64 `json:"expires_at_unix"`
}

// decodeStoredTokens returns nil for a credential that cannot be read.
func decodeStoredTokens(encoded string) *NativeStoredTokens {
	var stored storedCredential
	if json.Unmarshal([]byte(encoded), &stored) != nil {
		return nil
	}
	if stored.ExpiresAtMs != nil {
		seconds := *stored.ExpiresAtMs / 1000
		stored.ExpiresAtMs = &seconds
	}
	accessToken := cmp.Or(stored.AccessToken, stored.RustAccessToken)
	expiresAt := cmp.Or(stored.ExpiresAt, stored.RustExpiresAt, stored.ExpiresAtMs)
	if accessToken == "" || expiresAt == nil {
		return nil
	}
	return &NativeStoredTokens{
		AccessToken:  accessToken,
		RefreshToken: cmp.Or(stored.RefreshToken, stored.RustRefreshToken),
		ExpiresAt:    int64(*expiresAt),
	}
}
