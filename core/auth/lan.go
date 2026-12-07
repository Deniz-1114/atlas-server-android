package auth

import (
	"crypto/subtle"
	"net"
	"net/http"
	"strings"
)

// LANBasicAuthMiddleware protects non-loopback clients with HTTP Basic Auth.
// Requests from loopback are allowed so the Android app can use its own embedded
// engine without prompting for credentials. This middleware is intended for the
// opt-in LAN sharing mode; HTTP Basic Auth does not encrypt traffic.
func LANBasicAuthMiddleware(username, password string, next http.Handler) http.Handler {
	if username == "" || password == "" {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// CORS preflight contains no private payload and must be allowed through;
		// the actual request is still challenged unless it carries valid credentials.
		if r.Method == http.MethodOptions || isLoopbackRemote(r.RemoteAddr) {
			next.ServeHTTP(w, r)
			return
		}
		u, p, ok := r.BasicAuth()
		if ok && subtle.ConstantTimeCompare([]byte(u), []byte(username)) == 1 &&
			subtle.ConstantTimeCompare([]byte(p), []byte(password)) == 1 {
			next.ServeHTTP(w, r)
			return
		}
		w.Header().Set("WWW-Authenticate", `Basic realm="Atlas LAN", charset="UTF-8"`)
		http.Error(w, "Atlas LAN access requires valid credentials", http.StatusUnauthorized)
	})
}

func isLoopbackRemote(remoteAddr string) bool {
	host, _, err := net.SplitHostPort(remoteAddr)
	if err != nil {
		host = strings.Trim(remoteAddr, "[]")
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
