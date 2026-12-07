package auth

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestLANBasicAuthMiddleware(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	h := LANBasicAuthMiddleware("atlas", "secret", next)

	tests := []struct {
		name       string
		remoteAddr string
		username   string
		password   string
		method     string
		want       int
	}{
		{name: "LAN request requires auth", remoteAddr: "192.168.1.20:4000", want: http.StatusUnauthorized},
		{name: "CORS preflight allowed", remoteAddr: "192.168.1.20:4000", want: http.StatusNoContent, method: http.MethodOptions},
		{name: "valid credentials", remoteAddr: "192.168.1.20:4000", username: "atlas", password: "secret", want: http.StatusNoContent},
		{name: "invalid credentials", remoteAddr: "192.168.1.20:4000", username: "atlas", password: "wrong", want: http.StatusUnauthorized},
		{name: "IPv4 loopback bypass", remoteAddr: "127.0.0.1:4000", want: http.StatusNoContent},
		{name: "IPv6 loopback bypass", remoteAddr: "[::1]:4000", want: http.StatusNoContent},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			method := tt.method
			if method == "" {
				method = http.MethodGet
			}
			req := httptest.NewRequest(method, "/health", nil)
			req.RemoteAddr = tt.remoteAddr
			if tt.username != "" {
				req.SetBasicAuth(tt.username, tt.password)
			}
			w := httptest.NewRecorder()
			h.ServeHTTP(w, req)
			if w.Code != tt.want {
				t.Fatalf("status = %d, want %d", w.Code, tt.want)
			}
		})
	}
}
