package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCheckOrigin(t *testing.T) {
	h := EnableCORS(CheckOrigin(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})))

	tests := []struct {
		name, method, origin, fetchSite string
		want                            int
	}{
		{"frontend", "POST", frontendOrigin, "same-site", http.StatusNoContent},
		{"another site", "POST", "https://evil.example", "cross-site", http.StatusForbidden},
		{"another port of the same host", "DELETE", "http://localhost:9999", "same-site", http.StatusForbidden},
		{"another site, old browser", "PUT", "https://evil.example", "", http.StatusForbidden},
		{"hidden origin", "POST", "null", "", http.StatusForbidden},
		{"another site, only reading", "GET", "https://evil.example", "cross-site", http.StatusNoContent},
		{"preflight", "OPTIONS", frontendOrigin, "same-site", http.StatusOK},
		{"not a browser", "POST", "", "", http.StatusNoContent},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(tt.method, "http://localhost:8080/auth/logout", nil)
			if tt.origin != "" {
				req.Header.Set("Origin", tt.origin)
			}
			if tt.fetchSite != "" {
				req.Header.Set("Sec-Fetch-Site", tt.fetchSite)
			}
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != tt.want {
				t.Errorf("status = %d, want %d", rec.Code, tt.want)
			}
		})
	}
}
