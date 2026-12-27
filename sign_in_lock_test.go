package custd

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

type nativeCredentialFixture struct {
	Lock struct {
		Service string `json:"service"`
		Account string `json:"account"`
		File    string `json:"file"`
	} `json:"lock"`
	WindowsTarget struct {
		Service string `json:"service"`
		Account string `json:"account"`
		Target  string `json:"target"`
	} `json:"windowsTarget"`
	Tokens                 NativeStoredTokens `json:"tokens"`
	Readable               map[string]string  `json:"readable"`
	ReadableWithoutRefresh map[string]string  `json:"readableWithoutRefresh"`
	Unreadable             []string           `json:"unreadable"`
}

func readNativeCredentialFixture(t *testing.T) nativeCredentialFixture {
	t.Helper()
	var fixture nativeCredentialFixture
	if err := json.Unmarshal(readContractFixture(t, "native-credential.json"), &fixture); err != nil {
		t.Fatal(err)
	}
	return fixture
}

func TestStoredCredentialFormatIsSharedByEverySDK(t *testing.T) {
	fixture := readNativeCredentialFixture(t)
	withoutRefresh := fixture.Tokens
	withoutRefresh.RefreshToken = ""
	for want, stored := range map[NativeStoredTokens]map[string]string{
		fixture.Tokens: fixture.Readable, withoutRefresh: fixture.ReadableWithoutRefresh,
	} {
		for name, encoded := range stored {
			if got := decodeStoredTokens(encoded); got == nil || *got != want {
				t.Errorf("%s = %+v, want %+v", name, got, want)
			}
		}
		if encoded, err := json.Marshal(want); err != nil || string(encoded) != stored["shared"] {
			t.Errorf("stored = %s, %v; want %s", encoded, err, stored["shared"])
		}
	}
	for _, encoded := range fixture.Unreadable {
		if got := decodeStoredTokens(encoded); got != nil {
			t.Errorf("%q = %+v, want signed out", encoded, got)
		}
	}
}

func TestCredentialLockFileIsSharedByEverySDK(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	lock := readNativeCredentialFixture(t).Lock
	release, err := KeyringNativeTokenStore{Service: lock.Service}.LockAccount(context.Background(), lock.Account)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	if _, err := openLockedFile(filepath.Join(home, lock.File)); !errors.Is(err, errCredentialLockHeld) {
		t.Fatalf("second lock = %v, want held", err)
	}
}

func TestCredentialLockWaitIsBounded(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.lock")
	held, err := openLockedFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := lockCredential(context.Background(), 60*time.Millisecond, t.Name(), path); !errors.Is(err, errCredentialLockWait) {
		t.Fatalf("lock held elsewhere = %v", err)
	}
	_ = held.Close()
	release, err := lockCredential(context.Background(), time.Second, t.Name(), path)
	if err != nil {
		t.Fatalf("lock after release: %v", err)
	}
	if _, err := lockCredential(context.Background(), 10*time.Millisecond, t.Name(), ""); !errors.Is(err, errCredentialLockWait) {
		t.Fatalf("lock held in this process = %v", err)
	}
	release()
}

func TestCredentialLockWorksWithoutAUsableFile(t *testing.T) {
	notADirectory := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(notADirectory, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	release, err := lockCredential(context.Background(), time.Second, t.Name(), filepath.Join(notADirectory, "x.lock"))
	if err != nil {
		t.Fatal(err)
	}
	release()
}

// TestCredentialLockHolder is the other process of the next test.
func TestCredentialLockHolder(t *testing.T) {
	path := os.Getenv("CUSTD_TEST_HOLD_LOCK")
	if path == "" {
		t.Skip("runs only as a child process")
	}
	release, err := lockCredential(context.Background(), time.Second, "child", path)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	_, _ = os.Stdout.WriteString("locked\n")
	_, _ = io.Copy(io.Discard, os.Stdin)
}

func TestCredentialLockOfAKilledProcessIsReleased(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.lock")
	child := exec.Command(os.Args[0], "-test.run=^TestCredentialLockHolder$")
	child.Env = append(os.Environ(), "CUSTD_TEST_HOLD_LOCK="+path)
	stdin, _ := child.StdinPipe()
	defer stdin.Close()
	stdout, _ := child.StdoutPipe()
	if err := child.Start(); err != nil {
		t.Fatal(err)
	}
	if line, err := bufio.NewReader(stdout).ReadString('\n'); line != "locked\n" {
		t.Fatalf("child said %q, %v", line, err)
	}
	if _, err := openLockedFile(path); !errors.Is(err, errCredentialLockHeld) {
		t.Fatalf("lock while the child holds it = %v", err)
	}
	_ = child.Process.Kill()
	_ = child.Wait()
	release, err := lockCredential(context.Background(), 5*time.Second, t.Name(), path)
	if err != nil {
		t.Fatalf("lock after the child died: %v", err)
	}
	release()
}
