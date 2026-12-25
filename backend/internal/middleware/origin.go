package middleware

import (
	"net/http"
)

// CheckOrigin refuses state-changing requests that a browser sends from any site
// other than the frontend. Requests from outside a browser carry no origin and
// pass, because they cannot use someone else's cookie.
func CheckOrigin(next http.Handler) http.Handler {
	protection := http.NewCrossOriginProtection()
	if err := protection.AddTrustedOrigin(frontendOrigin); err != nil {
		panic(err)
	}
	protection.SetDenyHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"error":"Origem da requisição não permitida."}`))
	}))
	return protection.Handler(next)
}
