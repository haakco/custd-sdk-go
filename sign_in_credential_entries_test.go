package custd

import (
	"errors"
	"maps"
	"strings"
	"testing"

	"github.com/zalando/go-keyring"
)

var errEntryWrite = errors.New("credential store stopped")

// limitedEntries is a credential store with the Windows size limit for UTF-16 entries. It
// fails every write from the failAt-th on, as a crash would leave it.
type limitedEntries struct {
	values map[string]string
	writes int
	failAt int
}

func (e *limitedEntries) get(account string) (string, error) {
	if value, ok := e.values[account]; ok {
		return value, nil
	}
	return "", keyring.ErrNotFound
}

func (e *limitedEntries) mutate(change func()) error {
	e.writes++
	if e.failAt > 0 && e.writes >= e.failAt {
		return errEntryWrite
	}
	change()
	return nil
}

func (e *limitedEntries) set(account, value string) error {
	if len(value) > 1280 {
		return keyring.ErrSetDataTooBig
	}
	return e.mutate(func() { e.values[account] = value })
}

func (e *limitedEntries) remove(account string) error {
	return e.mutate(func() { delete(e.values, account) })
}

func largeCredential(letter string) string { return strings.Repeat(letter, 5000) }

func wantCredential(t *testing.T, entries credentialEntries, want string) {
	t.Helper()
	if got, err := loadCredential(entries, "client"); err != nil || got != want {
		t.Fatalf("credential = %.12q (%d), %v; want %.12q (%d)", got, len(got), err, want, len(want))
	}
}

func TestLargeCredentialFitsTheEntryLimitAndIsReplacedAndCleared(t *testing.T) {
	entries := &limitedEntries{values: map[string]string{}}
	for _, credential := range []string{largeCredential("a"), largeCredential("b"), largeCredential("é"), "small"} {
		if err := saveCredential(entries, "client", credential); err != nil {
			t.Fatalf("save: %v", err)
		}
		wantCredential(t, entries, credential)
	}
	if len(entries.values) != 1 {
		t.Fatalf("a small credential must leave one entry, got %d", len(entries.values))
	}
	if err := saveCredential(entries, "client", largeCredential("a")); err != nil {
		t.Fatalf("save: %v", err)
	}
	if err := clearCredential(entries, "client"); err != nil || len(entries.values) != 0 {
		t.Fatalf("clear left %d entries, %v", len(entries.values), err)
	}
}

func TestSingleEntryFromAnEarlierVersionStillReads(t *testing.T) {
	entries := &limitedEntries{values: map[string]string{"client": largeCredential("a")}}
	wantCredential(t, entries, largeCredential("a"))
}

func TestInterruptedSaveKeepsAWholeCredentialAndClearRemovesEveryPart(t *testing.T) {
	saved := &limitedEntries{values: map[string]string{}}
	if err := saveCredential(saved, "client", largeCredential("a")); err != nil {
		t.Fatalf("save: %v", err)
	}
	for failAt := 1; ; failAt++ {
		entries := &limitedEntries{values: maps.Clone(saved.values), failAt: failAt}
		err := saveCredential(entries, "client", largeCredential("b"))
		finished := entries.writes < failAt
		want := largeCredential("a")
		if err == nil {
			want = largeCredential("b")
		}
		wantCredential(t, entries, want)

		entries.failAt = 0
		if err := clearCredential(entries, "client"); err != nil || len(entries.values) != 0 {
			t.Fatalf("stopped at write %d: clear left %d entries, %v", failAt, len(entries.values), err)
		}
		if finished {
			return
		}
	}
}

func TestCredentialWithADamagedPartReadsAsSignedOut(t *testing.T) {
	for _, damage := range []func(map[string]string){
		func(values map[string]string) { values["client#a#1"] = "mixed" },
		func(values map[string]string) { delete(values, "client#a#1") },
	} {
		entries := &limitedEntries{values: map[string]string{}}
		if err := saveCredential(entries, "client", largeCredential("a")); err != nil {
			t.Fatalf("save: %v", err)
		}
		damage(entries.values)
		if got, err := loadCredential(entries, "client"); !errors.Is(err, keyring.ErrNotFound) {
			t.Fatalf("damaged credential = %q, %v; want not found", got, err)
		}
	}
}

func TestKeyringStoreSplitsALargeCredential(t *testing.T) {
	keyring.MockInit()
	store := KeyringNativeTokenStore{Service: "custd-sdk-test"}
	want := NativeStoredTokens{AccessToken: strings.Repeat("t", 4096), RefreshToken: "rt", ExpiresAt: 7}
	if err := store.Save("client", &want); err != nil {
		t.Fatalf("save: %v", err)
	}
	if entry, err := keyring.Get("custd-sdk-test", "client"); err != nil || len(entry) > 1280 {
		t.Fatalf("main entry has %d characters, %v", len(entry), err)
	}
	if got, err := store.Load("client"); err != nil || *got != want {
		t.Fatalf("load = %+v, %v", got, err)
	}
	if err := store.Clear("client"); err != nil {
		t.Fatalf("clear: %v", err)
	}
	if got, err := store.Load("client"); err != nil || got != nil {
		t.Fatalf("after clear = %+v, %v", got, err)
	}
}

func TestProbeIsAsLargeAsARealCredential(t *testing.T) {
	tracker := &probeTrackingStore{inner: &MemoryNativeTokenStore{}}
	probeSize := 0
	tracker.onSave = func(tokens *NativeStoredTokens) { probeSize = len(tokens.AccessToken) }
	if err := NewNativeSignIn(nativeRegistration("https://auth.test"), tracker).probeStore(); err != nil {
		t.Fatalf("probeStore: %v", err)
	}
	if probeSize < 4096 {
		t.Fatalf("probe token has %d characters; a real one can have over 3000", probeSize)
	}
}
