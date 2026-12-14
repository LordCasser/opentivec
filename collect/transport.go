package collect

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"slices"
	"strings"
)

// TCPMeta holds passive TCP/SYN stack fingerprint attributes injected by an L4/proxy layer.
type TCPMeta struct {
	TTL         int      `json:"ttl,omitempty"`
	WindowSize  int      `json:"window_size,omitempty"`
	MSS         int      `json:"mss,omitempty"`
	WindowScale int      `json:"window_scale,omitempty"`
	DF          bool     `json:"df,omitempty"`
	Options     []string `json:"options,omitempty"`
	JA4T        string   `json:"ja4t,omitempty"`
}

// HasData reports whether any field of TCPMeta is populated.
func (t TCPMeta) HasData() bool {
	return t.TTL > 0 || t.WindowSize > 0 || t.MSS > 0 || t.WindowScale > 0 || len(t.Options) > 0 || t.JA4T != ""
}

// InferTCPOS performs passive OS inference from TCP/SYN stack metadata.
func InferTCPOS(t TCPMeta) (win, linux, macOS, ttlDist float32, guess string) {
	if !t.HasData() {
		return 0, 0, 0, 0, ""
	}

	window := t.WindowSize
	var ja4tOpts string
	if t.JA4T != "" {
		w, opts := parseJA4TBasic(t.JA4T)
		if window == 0 {
			window = w
		}
		ja4tOpts = opts
	}

	var initTTL int
	if t.TTL > 0 {
		switch {
		case t.TTL <= 64:
			initTTL = 64
		case t.TTL <= 128:
			initTTL = 128
		default:
			initTTL = 255
		}
		hops := initTTL - t.TTL
		ttlDist = clamp01(float32(hops) / 32.0)
	}

	var wScore, lScore, mScore float32
	switch initTTL {
	case 128:
		wScore += 0.55
	case 64:
		lScore += 0.30
		mScore += 0.30
	}

	hasSack, hasTS, hasWS, darwinOrder, linuxOrder, winOrder := classifyTCPOptions(t.Options, ja4tOpts)
	if darwinOrder {
		mScore += 0.55
	}
	if linuxOrder {
		lScore += 0.50
	}
	if winOrder {
		wScore += 0.35
	}
	if hasSack && hasTS && hasWS && !darwinOrder {
		lScore += 0.25
	}
	if hasSack && hasWS && !hasTS {
		wScore += 0.20
	}

	switch window {
	case 65535:
		if initTTL == 64 || darwinOrder {
			mScore += 0.30
		} else {
			wScore += 0.20
			mScore += 0.15
		}
	case 64240, 8192, 65392, 65520:
		if initTTL == 128 || !hasTS {
			wScore += 0.25
		} else {
			lScore += 0.15
		}
	case 29200, 65160, 14600, 5840, 32120:
		lScore += 0.25
	}

	win = clamp01(wScore)
	linux = clamp01(lScore)
	macOS = clamp01(mScore)

	best := float32(0)
	if win > best {
		best = win
		guess = "windows"
	}
	if linux > best {
		best = linux
		guess = "linux"
	}
	if macOS > best {
		best = macOS
		guess = "macos"
	}
	if best < 0.25 {
		guess = ""
	}
	return win, linux, macOS, ttlDist, guess
}

// NormalizeJA4Stable extracts the cross-request stable portion of a JA4 fingerprint:
// JA4a with ALPN masked to "**" plus JA4b cipher hash.
func NormalizeJA4Stable(ja4 string) string {
	ja4 = strings.ToLower(strings.TrimSpace(ja4))
	if ja4 == "" {
		return ""
	}
	parts := strings.Split(ja4, "_")
	if len(parts) < 2 {
		return ja4
	}
	a := parts[0]
	if len(a) >= 10 {
		a = a[:8] + "**" + a[10:]
	}
	return a + "_" + parts[1]
}

// ComputeJA4H computes a compact JA4H-style HTTP header fingerprint from r.
func ComputeJA4H(r *http.Request) string {
	if r == nil {
		return ""
	}
	return ComputeJA4HFromMeta(extractHTTPMeta(r, nil))
}

// ComputeJA4HFromMeta computes a compact JA4H-style HTTP header fingerprint from pure HTTPMeta.
func ComputeJA4HFromMeta(m HTTPMeta) string {
	if m.Method == "" && m.ProtoMajor == 0 && len(m.HeaderNames) == 0 && !m.HasCookie && !m.HasReferer {
		return ""
	}
	method := strings.ToLower(strings.TrimSpace(m.Method))
	var m2 [2]byte
	switch len(method) {
	case 0:
		m2 = [2]byte{'g', 'e'}
	case 1:
		m2 = [2]byte{method[0], 'x'}
	default:
		m2 = [2]byte{method[0], method[1]}
	}

	ver := "11"
	switch {
	case m.ProtoMajor >= 3:
		ver = "30"
	case m.ProtoMajor == 2:
		ver = "20"
	case m.ProtoMajor == 1 && m.ProtoMinor == 0:
		ver = "10"
	}

	cookieFlag := byte('n')
	if m.HasCookie {
		cookieFlag = 'c'
	}
	refererFlag := byte('n')
	if m.HasReferer {
		refererFlag = 'r'
	}

	names := make([]string, 0, len(m.HeaderNames))
	for _, k := range m.HeaderNames {
		kl := strings.ToLower(k)
		if kl == "cookie" || kl == "referer" {
			continue
		}
		names = append(names, kl)
	}
	slices.Sort(names)

	hdrCount := len(names)
	if hdrCount > 99 {
		hdrCount = 99
	}
	cHi := byte('0' + hdrCount/10)
	cLo := byte('0' + hdrCount%10)

	lang4 := [4]byte{'0', '0', '0', '0'}
	if al := m.AcceptLanguage; al != "" {
		n := 0
		for i := 0; i < len(al) && n < 4; i++ {
			c := al[i]
			if c == ',' || c == ';' {
				break
			}
			if c >= 'A' && c <= 'Z' {
				c += 'a' - 'A'
			}
			if (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') {
				lang4[n] = c
				n++
			}
		}
	}

	h := sha256.New()
	for i, name := range names {
		if i > 0 {
			_, _ = h.Write([]byte{','})
		}
		_, _ = h.Write([]byte(name))
	}
	var sum [sha256.Size]byte
	h.Sum(sum[:0])
	var hexBuf [12]byte
	hex.Encode(hexBuf[:], sum[:6])

	var out [25]byte
	out[0] = m2[0]
	out[1] = m2[1]
	out[2] = ver[0]
	out[3] = ver[1]
	out[4] = cookieFlag
	out[5] = refererFlag
	out[6] = cHi
	out[7] = cLo
	copy(out[8:12], lang4[:])
	out[12] = '_'
	copy(out[13:25], hexBuf[:])
	return string(out[:])
}

func parseJA4TBasic(ja4t string) (window int, opts string) {
	ja4t = strings.TrimSpace(ja4t)
	u1 := strings.IndexByte(ja4t, '_')
	if u1 <= 0 {
		return 0, ""
	}
	window = parsePositiveInt(ja4t[:u1])
	rest := ja4t[u1+1:]
	if u2 := strings.IndexByte(rest, '_'); u2 >= 0 {
		opts = rest[:u2]
	} else {
		opts = rest
	}
	return window, opts
}

func parsePositiveInt(s string) int {
	if len(s) == 0 {
		return 0
	}
	n := 0
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c < '0' || c > '9' {
			return 0
		}
		n = n*10 + int(c-'0')
	}
	return n
}

func classifyTCPOptions(opts []string, ja4tOpts string) (hasSack, hasTS, hasWS, darwinOrder, linuxOrder, winOrder bool) {
	var seq [16]byte
	n := 0

	if len(opts) > 0 {
		for _, o := range opts {
			if n >= len(seq) {
				break
			}
			var code byte
			switch {
			case equalFoldASCII(o, "mss"):
				code = 'M'
			case equalFoldASCII(o, "nop"):
				code = 'N'
			case equalFoldASCII(o, "ws") || equalFoldASCII(o, "wscale"):
				code = 'W'
				hasWS = true
			case equalFoldASCII(o, "sack") || equalFoldASCII(o, "sackok") || equalFoldASCII(o, "sack_perm"):
				code = 'S'
				hasSack = true
			case equalFoldASCII(o, "ts") || equalFoldASCII(o, "timestamps"):
				code = 'T'
				hasTS = true
			case equalFoldASCII(o, "eol"):
				code = 'E'
			}
			if code != 0 {
				seq[n] = code
				n++
			}
		}
	} else if ja4tOpts != "" {
		start := 0
		for i := 0; i <= len(ja4tOpts) && n < len(seq); i++ {
			if i == len(ja4tOpts) || ja4tOpts[i] == '-' {
				tok := ja4tOpts[start:i]
				start = i + 1
				var code byte
				switch tok {
				case "2":
					code = 'M'
				case "1":
					code = 'N'
				case "3":
					code = 'W'
					hasWS = true
				case "4":
					code = 'S'
					hasSack = true
				case "8":
					code = 'T'
					hasTS = true
				case "0":
					code = 'E'
				}
				if code != 0 {
					seq[n] = code
					n++
				}
			}
		}
	}

	if n == 0 {
		return
	}
	pat := string(seq[:n])
	if strings.HasPrefix(pat, "MNWNNTS") {
		darwinOrder = true
	}
	if strings.HasPrefix(pat, "MSTNW") {
		linuxOrder = true
	}
	if strings.HasPrefix(pat, "MNWNNS") && !hasTS {
		winOrder = true
	}
	return
}

func clamp01(x float32) float32 {
	if x < 0 {
		return 0
	}
	if x > 1 {
		return 1
	}
	return x
}

func toLowerASCII(c byte) byte {
	if c >= 'A' && c <= 'Z' {
		return c + ('a' - 'A')
	}
	return c
}

func equalFoldASCII(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := 0; i < len(a); i++ {
		if toLowerASCII(a[i]) != toLowerASCII(b[i]) {
			return false
		}
	}
	return true
}
