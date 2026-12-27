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
		func(values map[string]string) { values["client#c#1"] = "mixed" },
		func(values map[string]string) { delete(values, "client#c#1") },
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

func TestWindowsCredentialTargetMatchesContract(t *testing.T) {
	fixture := readNativeCredentialFixture(t)
	got := windowsCredentialTarget(fixture.WindowsTarget.Service, fixture.WindowsTarget.Account)
	if got != fixture.WindowsTarget.Target {
		t.Fatalf("windowsCredentialTarget(%q, %q) = %q, want %q", fixture.WindowsTarget.Service, fixture.WindowsTarget.Account, got, fixture.WindowsTarget.Target)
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

// hookedEntries runs hook before its hookAt-th write, as another process would.
type hookedEntries struct {
	*limitedEntries
	hookAt int
	hook   func()
}

func (e *hookedEntries) beforeWrite() {
	e.hookAt--
	if e.hookAt == 0 {
		e.hook()
	}
}

func (e *hookedEntries) set(account, value string) error {
	e.beforeWrite()
	return e.limitedEntries.set(account, value)
}

func (e *hookedEntries) remove(account string) error {
	e.beforeWrite()
	return e.limitedEntries.remove(account)
}

// saveAsV3203 is the save of v3.203.0, which takes no lock.
func saveAsV3203(entries credentialEntries, account, credential string) error {
	stored, err := entries.get(account)
	if err != nil && !errors.Is(err, keyring.ErrNotFound) {
		return err
	}
	slot, replaced := "a", "b"
	if manifest, split := parseCredentialManifest(stored); split && manifest.Slot == slot {
		slot, replaced = replaced, slot
	}
	manifest, err := writeCredentialParts(entries, account, slot, credential)
	if err != nil {
		return err
	}
	if err := entries.set(account, manifest); err != nil {
		return err
	}
	return clearCredentialSlot(entries, account, replaced)
}

func TestSaveIsSafeAgainstAnEarlierVersionSavingAtTheSameTime(t *testing.T) {
	type save func(credentialEntries, string, string) error
	saves := map[string][2]save{
		"this version paused":    {saveCredential, saveAsV3203},
		"earlier version paused": {saveAsV3203, saveCredential},
	}
	for name, pair := range saves {
		for before, first := range map[string]save{"earlier": saveAsV3203, "this": saveCredential} {
			for hookAt, finished := 1, false; !finished; hookAt++ {
				values := &limitedEntries{values: map[string]string{}}
				if err := first(values, "client", largeCredential("0")); err != nil {
					t.Fatal(err)
				}
				paused := &hookedEntries{limitedEntries: values, hookAt: hookAt, hook: func() {
					if err := pair[1](values, "client", largeCredential("2")); err != nil {
						t.Error(err)
					}
				}}
				if err := pair[0](paused, "client", largeCredential("1")); err != nil {
					t.Fatal(err)
				}
				finished = paused.hookAt > 0
				got, err := loadCredential(values, "client")
				if err != nil || got != largeCredential("1") && got != largeCredential("2") {
					t.Fatalf("%s at write %d, login by %s version: credential lost (%v)", name, hookAt, before, err)
				}
			}
		}
	}
}
