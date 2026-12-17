package auth

import (
	"encoding/base64"
	"net/http"
	"regexp"
	"testing"
	"time"

	"github.com/shyrii-delbert/brando-node/internal/model"
)

func TestSessionPayloadRoundTripAndGoldenVector(t *testing.T) {
	secret := "test-secret-key-at-least-32-chars-long"
	now := time.Unix(1700000000, 0).UTC()
	payload := SessionPayload{
		User: User{ID: 1, Username: "u", Nickname: "nick", FaceURL: "https://cdn/a.png", SelfInfo: ""},
		Exp:  now.Unix() + 60,
	}

	token, err := SignPayload(payload, secret)
	if err != nil {
		t.Fatalf("SignPayload failed: %v", err)
	}

	got, ok := VerifyPayload[SessionPayload](token, secret, now)
	if !ok || got == nil {
		t.Fatalf("VerifyPayload failed for valid token")
	}
	if got.User != payload.User {
		t.Fatalf("user mismatch: got %+v want %+v", got.User, payload.User)
	}

	// Wrong secret
	if _, ok := VerifyPayload[SessionPayload](token, "wrong-secret", now); ok {
		t.Fatalf("expected failure with wrong secret")
	}

	// Tampered signature
	last := token[len(token)-1]
	replacement := byte('a')
	if last == 'a' {
		replacement = 'b'
	}
	tampered := token[:len(token)-1] + string(replacement)
	if _, ok := VerifyPayload[SessionPayload](tampered, secret, now); ok {
		t.Fatalf("expected failure with tampered signature")
	}

	// Expired
	if _, ok := VerifyPayload[SessionPayload](token, secret, now.Add(61*time.Second)); ok {
		t.Fatalf("expected failure after expiry")
	}

	// Golden vector: verify a token signed with the exact legacy Node JSON+HMAC-SHA256 base64url algorithm.
	legacyJSON := `{"user":{"id":1,"username":"u","nickname":"nick","faceUrl":"","selfInfo":""},"exp":1700000060}`
	legacyBody := base64.RawURLEncoding.EncodeToString([]byte(legacyJSON))
	legacyToken := legacyBody + "." + signString(legacyBody, secret)
	verifiedLegacy, ok := VerifyPayload[SessionPayload](legacyToken, secret, now)
	if !ok || verifiedLegacy == nil || verifiedLegacy.User.ID != 1 || verifiedLegacy.User.Username != "u" {
		t.Fatalf("failed to verify legacy Node-format token: %+v", verifiedLegacy)
	}
}

func TestSanitizeRedirectTo(t *testing.T) {
	cases := map[string]string{
		"/albums?page=2":           "/albums?page=2",
		"https://evil.example.com": "/",
		"//evil.example.com":       "/",
		`/\evil.example.com`:       "/",
		"":                         "/",
	}
	for in, want := range cases {
		if got := SanitizeRedirectTo(in); got != want {
			t.Errorf("SanitizeRedirectTo(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestCreatePKCEChallengeRFC7636Vector(t *testing.T) {
	verifier := "dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"
	want := "E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM"
	if got := CreatePKCEChallenge(verifier); got != want {
		t.Fatalf("CreatePKCEChallenge = %q, want %q", got, want)
	}
}

func TestAPIKeyPairAndVerify(t *testing.T) {
	ak, sk, err := GenerateAPIKeyPair()
	if err != nil {
		t.Fatalf("GenerateAPIKeyPair failed: %v", err)
	}
	if !regexp.MustCompile(`^ak_[0-9a-f]{32}$`).MatchString(ak) {
		t.Fatalf("unexpected accessKey format: %s", ak)
	}
	if !regexp.MustCompile(`^sk_[0-9a-f]{64}$`).MatchString(sk) {
		t.Fatalf("unexpected secretKey format: %s", sk)
	}
	h := HashAPIKeySecret(sk)
	if !VerifyAPIKeySecret(sk, h) {
		t.Fatalf("expected secret verification to succeed")
	}
	if VerifyAPIKeySecret(sk+"x", h) {
		t.Fatalf("expected modified secret to fail")
	}
}

func TestParseAPIKeyCredentials(t *testing.T) {
	h1 := http.Header{}
	h1.Set("Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte("ak_123:sk_456")))
	ak, sk, ok := ParseAPIKeyCredentials(h1)
	if !ok || ak != "ak_123" || sk != "sk_456" {
		t.Fatalf("Basic auth parse failed: ok=%v ak=%q sk=%q", ok, ak, sk)
	}

	h2 := http.Header{}
	h2.Set("X-Access-Key", "ak_hdr")
	h2.Set("X-Secret-Key", "sk_hdr")
	ak, sk, ok = ParseAPIKeyCredentials(h2)
	if !ok || ak != "ak_hdr" || sk != "sk_hdr" {
		t.Fatalf("Header auth parse failed: ok=%v ak=%q sk=%q", ok, ak, sk)
	}

	if _, _, ok := ParseAPIKeyCredentials(http.Header{}); ok {
		t.Fatalf("expected empty header to fail")
	}
}

func TestAPIKeyScopesAndStatus(t *testing.T) {
	scopes, err := NormalizeAPIKeyScopes([]string{"albums:write", "albums:read", "albums:write"})
	if err != nil || len(scopes) != 2 || scopes[0] != "albums:read" || scopes[1] != "albums:write" {
		t.Fatalf("unexpected scopes: %v err=%v", scopes, err)
	}
	if _, err := NormalizeAPIKeyScopes(nil); err == nil {
		t.Fatalf("expected error for empty scopes")
	}
	if _, err := NormalizeAPIKeyScopes([]string{"invalid:scope"}); err == nil {
		t.Fatalf("expected error for invalid scope")
	}

	if !HasAPIKeyScope("albums:write", "albums:read") {
		t.Fatalf("albums:write should imply albums:read")
	}
	if HasAPIKeyScope("albums:write", "albums:delete") {
		t.Fatalf("albums:write should not imply albums:delete")
	}
	if !HasAPIKeyScope("albums:delete", "albums:delete") {
		t.Fatalf("albums:delete should match albums:delete")
	}

	now := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	past := time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC)
	if s := ComputeAPIKeyStatus(model.ApiKey{}, now); s != "active" {
		t.Fatalf("expected active, got %s", s)
	}
	if s := ComputeAPIKeyStatus(model.ApiKey{ExpiresAt: &past}, now); s != "expired" {
		t.Fatalf("expected expired, got %s", s)
	}
	if s := ComputeAPIKeyStatus(model.ApiKey{RevokedAt: &past}, now); s != "revoked" {
		t.Fatalf("expected revoked, got %s", s)
	}
}
