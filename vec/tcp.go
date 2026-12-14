package vec

import (
	"net/http"

	"github.com/yaklang/opentivec/collect"
)

// TCPMeta holds passive TCP/SYN stack fingerprint attributes injected by an L4/eBPF/proxy layer.
// It is an alias for collect.TCPMeta so collect observations pass directly into vec.Input.
type TCPMeta = collect.TCPMeta

// InferTCPOS performs passive OS inference from TCP/SYN stack metadata.
// It returns normalized likelihood scores in [0,1] for Windows, Linux, and macOS/iOS,
// normalized hop distance from the estimated initial TTL, and the top OS guess
// ("windows", "linux", "macos", or "" when indeterminate).
func InferTCPOS(t TCPMeta) (win, linux, macOS, ttlDist float32, guess string) {
	return collect.InferTCPOS(t)
}

// ComputeJA4H computes a compact JA4H-style HTTP header fingerprint from r.
// Returns "" if r is nil.
func ComputeJA4H(r *http.Request) string {
	return collect.ComputeJA4H(r)
}

// ComputeJA4HFromMeta computes a compact JA4H-style HTTP header fingerprint from pure collect.HTTPMeta.
func ComputeJA4HFromMeta(m collect.HTTPMeta) string {
	return collect.ComputeJA4HFromMeta(m)
}
