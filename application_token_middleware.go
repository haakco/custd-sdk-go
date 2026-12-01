package custd

import (
	"context"
	"errors"
	"net/http"
	"strings"
)

type applicationPrincipalContextKey struct{}

// Middleware admits a request only with a valid application access token in
// `Authorization: Bearer <token>`, and puts its principal in the request
// context (read it with ApplicationPrincipalFromContext). A missing or refused
// token answers 401; unreadable signing keys answer 503.
func (v *ApplicationTokenVerifier) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		scheme, token, found := strings.Cut(r.Header.Get("Authorization"), " ")
		if !found || !strings.EqualFold(scheme, "Bearer") {
			refuseApplicationRequest(w, http.StatusUnauthorized)
			return
		}
		principal, err := v.Verify(r.Context(), token)
		if errors.Is(err, ErrApplicationTokenKeysUnavailable) {
			refuseApplicationRequest(w, http.StatusServiceUnavailable)
			return
		}
		if err != nil {
			refuseApplicationRequest(w, http.StatusUnauthorized)
			return
		}
		ctx := context.WithValue(r.Context(), applicationPrincipalContextKey{}, principal)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// ApplicationPrincipalFromContext returns the principal Middleware admitted.
func ApplicationPrincipalFromContext(ctx context.Context) (ApplicationPrincipal, bool) {
	principal, ok := ctx.Value(applicationPrincipalContextKey{}).(ApplicationPrincipal)
	return principal, ok
}

func refuseApplicationRequest(w http.ResponseWriter, status int) {
	if status == http.StatusUnauthorized {
		w.Header().Set("WWW-Authenticate", `Bearer error="invalid_token"`)
	}
	http.Error(w, http.StatusText(status), status)
}
