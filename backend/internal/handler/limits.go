package handler

import (
	"backend/internal/ratelimit"
	"fmt"
	"math"
	"net/http"
	"net/netip"
	"strconv"
	"time"
)

// Limits holds the attempt limits of docs/AUTH.md. Members often share one
// address, such as a campus network, so the limits per address are loose.
type Limits struct {
	loginByAccount *ratelimit.Limiter
	loginByAddress *ratelimit.Limiter
	register       *ratelimit.Limiter
}

func NewLimits() *Limits {
	return &Limits{
		loginByAccount: ratelimit.New(10, 15*time.Minute),
		loginByAddress: ratelimit.New(50, 15*time.Minute),
		register:       ratelimit.New(30, time.Hour),
	}
}

// takeLogin counts a login attempt before the password is checked, so that many
// requests at once cannot pass the limit. The account limit is per address, so
// nobody can lock someone else out of their account.
func (l *Limits) takeLogin(address, username string) time.Duration {
	if wait := l.loginByAddress.Take(address); wait > 0 {
		return wait
	}
	return l.loginByAccount.Take(address + " " + username)
}

// refundLogin makes only wrong passwords count.
func (l *Limits) refundLogin(address, username string) {
	l.loginByAddress.Refund(address)
	l.loginByAccount.Refund(address + " " + username)
}

// clientAddress identifies who is connecting. An IPv6 user usually controls a
// whole /64 network, so it counts as one address.
//
// Behind a proxy this is the proxy's address, and everyone would share one limit.
func clientAddress(r *http.Request) string {
	addrPort, err := netip.ParseAddrPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	addr := addrPort.Addr().Unmap()
	if addr.Is6() {
		if prefix, err := addr.WithZone("").Prefix(64); err == nil {
			return prefix.String()
		}
	}
	return addr.String()
}

func respondTooManyAttempts(w http.ResponseWriter, wait time.Duration) {
	w.Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(wait.Seconds()))))
	respondWithError(w, http.StatusTooManyRequests,
		fmt.Sprintf("Muitas tentativas. Tente de novo em %d min.", int(math.Ceil(wait.Minutes()))))
}
