package custd

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// One stored login has one lock. Its holder may read the login, exchange its refresh token and
// save the answer without another session, in this process or another one, doing the same.
//
// Between processes the lock is an operating system lock on a small empty file, which the system
// releases when its holder dies. Every Custd SDK uses the same file (see
// contract-fixtures/native-credential.json). Where that file cannot be opened or locked, such as
// a read-only home directory, the lock covers this process only: sign-in must not depend on it.

const (
	credentialLockWait = time.Minute
	credentialLockPoll = 50 * time.Millisecond
)

var (
	errCredentialLockWait = errors.New("custd: another sign-in or token refresh for this app has not finished; try again")
	// errCredentialLockHeld is a platform's answer that another holder has the file.
	errCredentialLockHeld = errors.New("credential lock is held")
	processLocks          sync.Map // of chan struct{}, one per key; full while held
)

// NativeTokenLocker is implemented by a NativeTokenStore whose logins other processes can reach.
// LockAccount waits a bounded time for the account's lock and returns the function that releases
// it. The lock must not outlive a process that dies. NativeSignIn locks a store without this
// method inside the process only.
type NativeTokenLocker interface {
	LockAccount(ctx context.Context, account string) (release func(), err error)
}

// lockCredential takes the lock named key in this process and then, when path is not empty, the
// lock on that file.
func lockCredential(ctx context.Context, wait time.Duration, key, path string) (func(), error) {
	ctx, cancel := context.WithTimeoutCause(ctx, wait, errCredentialLockWait)
	defer cancel()
	value, _ := processLocks.LoadOrStore(key, make(chan struct{}, 1))
	held := value.(chan struct{})
	select {
	case held <- struct{}{}:
	case <-ctx.Done():
		return nil, context.Cause(ctx)
	}
	file, err := lockCredentialFile(ctx, path)
	if err != nil {
		<-held
		return nil, err
	}
	return func() {
		if file != nil {
			_ = file.Close()
		}
		<-held
	}, nil
}

// lockCredentialFile returns the locked file, or nil when files cannot be locked here.
func lockCredentialFile(ctx context.Context, path string) (*os.File, error) {
	if path == "" || os.MkdirAll(filepath.Dir(path), 0o700) != nil {
		return nil, nil
	}
	for {
		file, err := openLockedFile(path)
		if err == nil {
			return file, nil
		}
		if !errors.Is(err, errCredentialLockHeld) {
			return nil, nil
		}
		select {
		case <-ctx.Done():
			return nil, context.Cause(ctx)
		case <-time.After(credentialLockPoll):
		}
	}
}

func openLockedFile(path string) (*os.File, error) {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, lockFileError(err)
	}
	if err := tryLockFile(file); err != nil {
		_ = file.Close()
		return nil, lockFileError(err)
	}
	return file, nil
}

// credentialLockPath is the lock file of one account of one credential-store service, or empty
// when this user has no home directory.
func credentialLockPath(service, account string) string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	name := sha256.Sum256([]byte(service + "\n" + account))
	return filepath.Join(home, ".custd", "sign-in-locks", hex.EncodeToString(name[:])+".lock")
}
