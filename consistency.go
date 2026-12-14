package opentivec

import (
	"net/http"

	"github.com/yaklang/opentivec/collect"
)

// CheckHTTPHeaderConsistency inspects cross-header contradictions on an incoming HTTP request.
// Missing headers never trigger a mismatch; only explicit contradictions between present headers do.
func CheckHTTPHeaderConsistency(r *http.Request) (mismatch bool, reason string) {
	return collect.CheckHTTPHeaderConsistency(r)
}

// CheckTLSConsistency compares a JA4 TLS fingerprint against the request's User-Agent.
// Returns (false, "") when ja4 is empty or the User-Agent does not claim a modern browser.
func CheckTLSConsistency(r *http.Request, ja4 string) (mismatch bool, reason string) {
	return collect.CheckTLSConsistency(r, ja4)
}
