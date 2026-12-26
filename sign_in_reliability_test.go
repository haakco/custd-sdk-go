package custd

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func saveExpiringLogin(t *testing.T, store NativeTokenStore) {
	t.Helper()
	if err := store.Save(nativeTestClientID, &NativeStoredTokens{AccessToken: "at-old", RefreshToken: "rt-1"}); err != nil {
		t.Fatal(err)
	}
}

// refreshServer answers every refresh with a new login after running onRefresh.
func refreshServer(t *testing.T, onRefresh func()) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		onRefresh()
		writeTestJSON(w, map[string]any{"access_token": "at-new", "refresh_token": "rt-2", "expires_in": 3600})
	}))
	t.Cleanup(server.Close)
	return server
}

func TestSignOutDuringARefreshStaysSignedOut(t *testing.T) {
	started, finish := make(chan struct{}), make(chan struct{})
	server := refreshServer(t, func() { close(started); <-finish })
	store := &MemoryNativeTokenStore{}
	saveExpiringLogin(t, store)
	refreshing := NewNativeSignIn(nativeRegistration(server.URL), store)
	signingOut := NewNativeSignIn(nativeRegistration(server.URL), store)

	var group sync.WaitGroup
	group.Go(func() { _, _ = refreshing.AccessToken(context.Background()) })
	<-started
	group.Go(func() {
		if err := signingOut.SignOut(); err != nil {
			t.Errorf("sign out: %v", err)
		}
	})
	time.Sleep(50 * time.Millisecond)
	close(finish)
	group.Wait()
	if signedIn, err := signingOut.IsSignedIn(); err != nil || signedIn {
		t.Fatalf("signed in after sign-out = %v, %v", signedIn, err)
	}
}

func TestRefreshKeepsWhatAnotherWriterStoredMeanwhile(t *testing.T) {
	newer := NativeStoredTokens{AccessToken: "at-other", RefreshToken: "rt-other", ExpiresAt: time.Now().Add(time.Hour).Unix()}
	for name, tc := range map[string]struct {
		change func(NativeTokenStore) error
		access string
	}{
		"another login":  {func(s NativeTokenStore) error { return s.Save(nativeTestClientID, &newer) }, "at-other"},
		"signed out":     {func(s NativeTokenStore) error { return s.Clear(nativeTestClientID) }, ""},
		"nothing at all": {func(NativeTokenStore) error { return nil }, "at-new"},
	} {
		t.Run(name, func(t *testing.T) {
			store := &MemoryNativeTokenStore{}
			saveExpiringLogin(t, store)
			// A version without the shared lock writes while this refresh is running.
			server := refreshServer(t, func() { _ = tc.change(store) })
			access, err := NewNativeSignIn(nativeRegistration(server.URL), store).AccessToken(context.Background())
			if access != tc.access || (err != nil) != (tc.access == "") {
				t.Fatalf("access = %q, %v; want %q", access, err, tc.access)
			}
			stored, _ := store.Load(nativeTestClientID)
			if (stored == nil) != (tc.access == "") || stored != nil && stored.AccessToken != tc.access {
				t.Fatalf("stored = %+v; want %q", stored, tc.access)
			}
		})
	}
}

func TestSessionsSharingALoginRefreshItOnce(t *testing.T) {
	var refreshes atomic.Int32
	server := refreshServer(t, func() { refreshes.Add(1); time.Sleep(20 * time.Millisecond) })
	store := &MemoryNativeTokenStore{}
	saveExpiringLogin(t, store)
	var group sync.WaitGroup
	for range 8 {
		group.Go(func() {
			access, err := NewNativeSignIn(nativeRegistration(server.URL), store).AccessToken(context.Background())
			if err != nil || access != "at-new" {
				t.Errorf("access = %q, %v", access, err)
			}
		})
	}
	group.Wait()
	if got := refreshes.Load(); got != 1 {
		t.Fatalf("refreshes = %d, want 1", got)
	}
}

func TestBrowserSignInIgnoresACallbackWithAnotherState(t *testing.T) {
	server := nativeSignInTestServer(t)
	session := NewNativeSignIn(nativeRegistration(server.URL), &MemoryNativeTokenStore{})
	access, err := session.SignIn(context.Background(), func(authorizationURL string) {
		go func() {
			parsed, _ := url.Parse(authorizationURL)
			callback := parsed.Query().Get("redirect_uri")
			for _, query := range []string{"?code=x&state=wrong", "?error=denied", "?code=code-1&state=" + parsed.Query().Get("state")} {
				if response, err := http.Get(callback + query); err == nil {
					_ = response.Body.Close()
				}
			}
		}()
	})
	if err != nil || access != "at-authorization_code" {
		t.Fatalf("sign in = %q, %v", access, err)
	}
}

func TestDeviceSignInUsesThePublishedEndpoint(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/published/device", func(w http.ResponseWriter, _ *http.Request) {
		writeTestJSON(w, map[string]any{"device_code": "dc", "user_code": "UC", "verification_uri": "v", "expires_in": 600})
	})
	mux.HandleFunc("/.well-known/openid-configuration", func(w http.ResponseWriter, _ *http.Request) { writeTestJSON(w, map[string]string{}) })
	mux.HandleFunc("/oauth2/token", func(w http.ResponseWriter, _ *http.Request) {
		writeTestJSON(w, map[string]any{"access_token": "at-device", "refresh_token": "rt", "expires_in": 3600})
	})
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	registration := nativeRegistration(server.URL)
	registration.DeviceEndpoint = server.URL + "/published/device"
	access, err := NewNativeSignIn(registration, &MemoryNativeTokenStore{}).SignInDevice(context.Background(), nil)
	if err != nil || access != "at-device" {
		t.Fatalf("device sign in = %q, %v", access, err)
	}
}
