package opentivec

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestNewDeviceIDAndTokenID(t *testing.T) {
	id1 := NewDeviceID()
	id2 := NewDeviceID()
	if len(id1) != 64 || len(id2) != 64 {
		t.Fatalf("expected 64-char hex device IDs, got %d and %d", len(id1), len(id2))
	}
	if id1 == id2 {
		t.Fatalf("expected unique device IDs, got identical %q", id1)
	}
	for _, r := range id1 {
		if !strings.ContainsRune("0123456789abcdef", r) {
			t.Fatalf("unexpected non-hex char %q in %q", r, id1)
		}
	}

	tid1 := NewTokenID()
	tid2 := NewTokenID()
	if len(tid1) != 32 || len(tid2) != 32 || tid1 == tid2 {
		t.Fatalf("expected distinct 32-char hex token IDs, got %q and %q", tid1, tid2)
	}
}

func TestSealAndOpenDeviceToken(t *testing.T) {
	secret := "test-secret-key"
	now := time.Unix(1700000000, 0).UTC()
	lifetime := 30 * 24 * time.Hour
	deviceID := NewDeviceID()

	tok := SealDeviceToken(secret, "Example.COM", deviceID, now.Add(lifetime))
	if tok == "" {
		t.Fatal("expected non-empty token")
	}

	gotID, issued := OpenDeviceToken(secret, "example.com", tok, lifetime, now.Add(time.Hour))
	if gotID != deviceID {
		t.Fatalf("deviceID mismatch: got %q, want %q", gotID, deviceID)
	}
	if !issued.Equal(now) {
		t.Fatalf("issued mismatch: got %v, want %v", issued, now)
	}

	// Wrong domain
	if id, _ := OpenDeviceToken(secret, "other.com", tok, lifetime, now); id != "" {
		t.Fatalf("expected empty ID on wrong domain, got %q", id)
	}

	// Wrong secret
	if id, _ := OpenDeviceToken("wrong-secret", "example.com", tok, lifetime, now); id != "" {
		t.Fatalf("expected empty ID on wrong secret, got %q", id)
	}

	// Expired token
	if id, _ := OpenDeviceToken(secret, "example.com", tok, lifetime, now.Add(lifetime+time.Second)); id != "" {
		t.Fatalf("expected empty ID on expired token, got %q", id)
	}

	// Tampered token
	tampered := tok[:len(tok)-1] + "A"
	if tampered == tok {
		tampered = tok[:len(tok)-1] + "B"
	}
	if id, _ := OpenDeviceToken(secret, "example.com", tampered, lifetime, now); id != "" {
		t.Fatalf("expected empty ID on tampered token, got %q", id)
	}

	// Invalid inputs to SealDeviceToken
	if SealDeviceToken("", "example.com", deviceID, now.Add(lifetime)) != "" {
		t.Fatal("expected empty token for empty secret")
	}
	if SealDeviceToken(secret, "example.com", "short", now.Add(lifetime)) != "" {
		t.Fatal("expected empty token for short deviceID")
	}
}

func TestSameSecondDistinctTokensLifetimeInvarianceAndReseal(t *testing.T) {
	secret := "test-secret-key"
	now := time.Unix(1700000000, 0).UTC()
	lifetime30 := 30 * 24 * time.Hour
	lifetime29 := 29 * 24 * time.Hour
	deviceID := NewDeviceID()

	// 1. Two tokens sealed in the exact same second for the same device must differ and carry distinct TokenIDs.
	tok1, claims1 := SealDeviceTokenClaims(secret, "app.example.com", DeviceTokenClaims{
		DeviceID:  deviceID,
		IssuedAt:  now,
		ExpiresAt: now.Add(lifetime30),
	})
	tok2, claims2 := SealDeviceTokenClaims(secret, "app.example.com", DeviceTokenClaims{
		DeviceID:  deviceID,
		IssuedAt:  now,
		ExpiresAt: now.Add(lifetime30),
	})
	if tok1 == "" || tok2 == "" || tok1 == tok2 {
		t.Fatalf("expected distinct tokens in same second, got %q and %q", tok1, tok2)
	}
	if claims1.TokenID == claims2.TokenID {
		t.Fatalf("expected distinct TokenIDs in same second, got identical %q", claims1.TokenID)
	}

	// 2. Changing configured DeviceLifetime from 30d to 29d must NOT shift IssuedAt by 24h.
	opened1, ok := OpenDeviceTokenClaims(secret, "app.example.com", tok1, lifetime29, now.Add(time.Hour))
	if !ok {
		t.Fatal("expected tok1 to open under 29d lifetime config")
	}
	if !opened1.IssuedAt.Equal(now) {
		t.Fatalf("expected exact IssuedAt %v after lifetime change, got %v", now, opened1.IssuedAt)
	}
	if opened1.TokenID != claims1.TokenID || opened1.DeviceID != deviceID {
		t.Fatalf("claims mismatch after open: got %+v, want %+v", opened1, claims1)
	}

	// 3. Re-sealing for parent cookie domain preserves DeviceID, TokenID, IssuedAt, and ExpiresAt.
	parentTok, parentClaims := SealDeviceTokenClaims(secret, "example.com", opened1)
	if parentTok == "" || parentTok == tok1 {
		t.Fatalf("expected distinct domain-bound token on re-seal")
	}
	reopened, ok := OpenDeviceTokenClaims(secret, "example.com", parentTok, lifetime29, now.Add(2*time.Hour))
	if !ok {
		t.Fatal("expected re-sealed parent token to open")
	}
	if reopened != parentClaims || reopened.TokenID != claims1.TokenID || !reopened.IssuedAt.Equal(now) {
		t.Fatalf("expected preserved credential claims across domain upgrade: got %+v, want %+v", reopened, claims1)
	}

	// 4. Legacy two-part token ("deviceID.expiresUnix") remains readable with deterministic fallback TokenID.
	expUnix := now.Add(lifetime30).Unix()
	legacyPayload := deviceID + "." + strconv.FormatInt(expUnix, 10)
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte("example.com"))
	_, _ = mac.Write([]byte{0})
	_, _ = mac.Write([]byte(legacyPayload))
	legacyTok := base64.RawURLEncoding.EncodeToString([]byte(legacyPayload)) + "." +
		base64.RawURLEncoding.EncodeToString(mac.Sum(nil))

	legacyClaims, ok := OpenDeviceTokenClaims(secret, "example.com", legacyTok, lifetime30, now.Add(time.Minute))
	if !ok {
		t.Fatal("expected legacy 2-part token to remain valid")
	}
	if legacyClaims.DeviceID != deviceID || len(legacyClaims.TokenID) != 32 || !legacyClaims.IssuedAt.Equal(now) {
		t.Fatalf("unexpected legacy claims: %+v", legacyClaims)
	}
}

func TestMatchCookieDomain(t *testing.T) {
	domains := []string{"example.com", ".sub.example.com", "other.org"}
	tests := []struct {
		host string
		want string
	}{
		{"example.com", "example.com"},
		{"app.example.com:8443", "example.com"},
		{"a.sub.example.com", "sub.example.com"},
		{"sub.example.com", "sub.example.com"},
		{"notexample.com", ""},
		{"other.org:443", "other.org"},
		{"", ""},
	}
	for _, tc := range tests {
		if got := MatchCookieDomain(tc.host, domains); got != tc.want {
			t.Errorf("MatchCookieDomain(%q) = %q, want %q", tc.host, got, tc.want)
		}
	}
}
