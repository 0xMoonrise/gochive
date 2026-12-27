package server

import (
	"crypto/sha256"
	"crypto/subtle"
	"net/http"

	"github.com/0xMoonrise/gochive/internal/config"
)

// basicAuth asks for the configured credentials. It does nothing when
// authentication is disabled.
func basicAuth(auth config.AuthConfig) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		if !auth.Enabled() {
			return next
		}

		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			username, password, _ := r.BasicAuth()
			validUsername := equal(username, auth.Username)
			validPassword := equal(password, auth.Password)
			if !validUsername || !validPassword {
				w.Header().Set("WWW-Authenticate", `Basic realm="gochive", charset="UTF-8"`)
				http.Error(w, "Unauthorized", http.StatusUnauthorized)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// equal compares hashes, so the time it takes does not reveal the length.
func equal(a, b string) bool {
	hashA, hashB := sha256.Sum256([]byte(a)), sha256.Sum256([]byte(b))
	return subtle.ConstantTimeCompare(hashA[:], hashB[:]) == 1
}

// noSniff stops browsers from guessing a type other than the declared one.
func noSniff(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		next.ServeHTTP(w, r)
	})
}
