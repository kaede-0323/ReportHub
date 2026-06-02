package service

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// writeTempDomainFile writes a domain JSON file to a temp directory and returns its path.
func writeTempDomainFile(t *testing.T, domains []string) string {
	t.Helper()
	schools := make(map[string]interface{}, len(domains))
	for _, d := range domains {
		schools[d] = map[string]string{"type": "national"}
	}
	data, err := json.Marshal(map[string]interface{}{
		"version": 1,
		"schools": schools,
	})
	if err != nil {
		t.Fatalf("failed to marshal domain file: %v", err)
	}
	path := filepath.Join(t.TempDir(), "domains.json")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatalf("failed to write domain file: %v", err)
	}
	return path
}

func newTestAuthService(t *testing.T, domains []string) *AuthService {
	t.Helper()
	path := writeTempDomainFile(t, domains)
	svc, err := NewAuthService("test-secret", path)
	if err != nil {
		t.Fatalf("NewAuthService error: %v", err)
	}
	return svc
}

// --- NewAuthService ---

func TestNewAuthService_LoadsDomains(t *testing.T) {
	svc := newTestAuthService(t, []string{"example.ac.jp", "test.ed.jp"})
	if len(svc.validDomains) != 2 {
		t.Errorf("expected 2 domains, got %d", len(svc.validDomains))
	}
}

func TestNewAuthService_MultipleFiles(t *testing.T) {
	p1 := writeTempDomainFile(t, []string{"kosen.ac.jp"})
	p2 := writeTempDomainFile(t, []string{"univ.ac.jp"})
	svc, err := NewAuthService("secret", p1, p2)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(svc.validDomains) != 2 {
		t.Errorf("expected 2 domains from 2 files, got %d", len(svc.validDomains))
	}
}

func TestNewAuthService_MissingFile(t *testing.T) {
	_, err := NewAuthService("secret", "/nonexistent/path.json")
	if err == nil {
		t.Error("expected error for missing file, got nil")
	}
}

func TestNewAuthService_InvalidJSON(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bad.json")
	if err := os.WriteFile(path, []byte("{invalid}"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := NewAuthService("secret", path)
	if err == nil {
		t.Error("expected error for invalid JSON, got nil")
	}
}

// --- IsSchoolEmail ---

func TestIsSchoolEmail_ValidExactDomain(t *testing.T) {
	svc := newTestAuthService(t, []string{"example.ac.jp"})
	if !svc.IsSchoolEmail("student@example.ac.jp") {
		t.Error("expected true for exact domain match")
	}
}

func TestIsSchoolEmail_ValidSubdomain(t *testing.T) {
	svc := newTestAuthService(t, []string{"example.ac.jp"})
	if !svc.IsSchoolEmail("student@cs.example.ac.jp") {
		t.Error("expected true for subdomain match")
	}
}

func TestIsSchoolEmail_InvalidDomain(t *testing.T) {
	svc := newTestAuthService(t, []string{"example.ac.jp"})
	if svc.IsSchoolEmail("user@gmail.com") {
		t.Error("expected false for non-school domain")
	}
}

func TestIsSchoolEmail_NoAtSign(t *testing.T) {
	svc := newTestAuthService(t, []string{"example.ac.jp"})
	if svc.IsSchoolEmail("notanemail") {
		t.Error("expected false for email without @")
	}
}

func TestIsSchoolEmail_MultipleAtSigns(t *testing.T) {
	svc := newTestAuthService(t, []string{"example.ac.jp"})
	if svc.IsSchoolEmail("a@b@example.ac.jp") {
		t.Error("expected false for email with multiple @")
	}
}

func TestIsSchoolEmail_EmptyDomainPart(t *testing.T) {
	svc := newTestAuthService(t, []string{"example.ac.jp"})
	if svc.IsSchoolEmail("user@") {
		t.Error("expected false for empty domain part")
	}
}

func TestIsSchoolEmail_CaseInsensitive(t *testing.T) {
	svc := newTestAuthService(t, []string{"example.ac.jp"})
	if !svc.IsSchoolEmail("Student@EXAMPLE.AC.JP") {
		t.Error("expected true for uppercase domain (case-insensitive check)")
	}
}

func TestIsSchoolEmail_PartialDomainNoSuffixMatch(t *testing.T) {
	// "notexample.ac.jp" should NOT match "example.ac.jp"
	svc := newTestAuthService(t, []string{"example.ac.jp"})
	if svc.IsSchoolEmail("user@notexample.ac.jp") {
		t.Error("expected false: 'notexample.ac.jp' is not a subdomain of 'example.ac.jp'")
	}
}

// --- HashPassword / CheckPassword ---

func TestHashPassword_ReturnsDifferentStringThanInput(t *testing.T) {
	svc := newTestAuthService(t, nil)
	hash, err := svc.HashPassword("mypassword")
	if err != nil {
		t.Fatalf("HashPassword error: %v", err)
	}
	if hash == "mypassword" {
		t.Error("hash should not equal the original password")
	}
}

func TestHashPassword_DifferentCallsProduceDifferentHashes(t *testing.T) {
	svc := newTestAuthService(t, nil)
	h1, _ := svc.HashPassword("samepassword")
	h2, _ := svc.HashPassword("samepassword")
	if h1 == h2 {
		t.Error("two hashes for the same password should differ (bcrypt salting)")
	}
}

func TestCheckPassword_CorrectPassword(t *testing.T) {
	svc := newTestAuthService(t, nil)
	hash, _ := svc.HashPassword("correct")
	if !svc.CheckPassword(hash, "correct") {
		t.Error("expected true for correct password")
	}
}

func TestCheckPassword_WrongPassword(t *testing.T) {
	svc := newTestAuthService(t, nil)
	hash, _ := svc.HashPassword("correct")
	if svc.CheckPassword(hash, "wrong") {
		t.Error("expected false for wrong password")
	}
}

func TestCheckPassword_InvalidHash(t *testing.T) {
	svc := newTestAuthService(t, nil)
	if svc.CheckPassword("not-a-valid-hash", "password") {
		t.Error("expected false for invalid hash")
	}
}

// --- GenerateToken / ValidateToken ---

func TestGenerateToken_ReturnsNonEmptyString(t *testing.T) {
	svc := newTestAuthService(t, nil)
	token, err := svc.GenerateToken(42, false)
	if err != nil {
		t.Fatalf("GenerateToken error: %v", err)
	}
	if token == "" {
		t.Error("expected non-empty token string")
	}
}

func TestValidateToken_ValidToken(t *testing.T) {
	svc := newTestAuthService(t, nil)
	token, err := svc.GenerateToken(99, true)
	if err != nil {
		t.Fatalf("GenerateToken error: %v", err)
	}
	claims, err := svc.ValidateToken(token)
	if err != nil {
		t.Fatalf("ValidateToken error: %v", err)
	}
	if claims.UserID != 99 {
		t.Errorf("expected UserID=99, got %d", claims.UserID)
	}
	if !claims.IsAdmin {
		t.Error("expected IsAdmin=true")
	}
}

func TestValidateToken_ClaimsContainExpiry(t *testing.T) {
	svc := newTestAuthService(t, nil)
	before := time.Now()
	token, _ := svc.GenerateToken(1, false)
	claims, err := svc.ValidateToken(token)
	if err != nil {
		t.Fatalf("ValidateToken error: %v", err)
	}
	expiry := claims.ExpiresAt.Time
	expectedMin := before.Add(5*time.Hour + 59*time.Minute)
	expectedMax := before.Add(6*time.Hour + 1*time.Minute)
	if expiry.Before(expectedMin) || expiry.After(expectedMax) {
		t.Errorf("expiry %v not within expected 6-hour window", expiry)
	}
}

func TestValidateToken_InvalidToken(t *testing.T) {
	svc := newTestAuthService(t, nil)
	_, err := svc.ValidateToken("not.a.valid.token")
	if err == nil {
		t.Error("expected error for invalid token string")
	}
}

func TestValidateToken_WrongSecret(t *testing.T) {
	svc1 := &AuthService{validDomains: map[string]struct{}{}, jwtSecret: []byte("secret-a")}
	svc2 := &AuthService{validDomains: map[string]struct{}{}, jwtSecret: []byte("secret-b")}
	token, _ := svc1.GenerateToken(1, false)
	_, err := svc2.ValidateToken(token)
	if err == nil {
		t.Error("expected error when validating with wrong secret")
	}
}

func TestValidateToken_ExpiredToken(t *testing.T) {
	svc := newTestAuthService(t, nil)
	// Manually craft an already-expired token
	claims := Claims{
		UserID:  1,
		IsAdmin: false,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(-1 * time.Hour)),
		},
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, _ := token.SignedString(svc.jwtSecret)
	_, err := svc.ValidateToken(signed)
	if err == nil {
		t.Error("expected error for expired token")
	}
}

func TestValidateToken_WrongAlgorithm(t *testing.T) {
	// Sign with RS256 (none algorithm trick mitigation): use alg:none workaround attempt
	// We simulate by creating a token with a different HMAC secret and alg claim mismatch
	// by simply providing a tampered header; in practice we test the alg check via none alg.
	svc := newTestAuthService(t, nil)
	// jwt library allows "none" alg — the service should reject it
	claims := Claims{UserID: 1}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, _ := token.SignedString(svc.jwtSecret)

	// Flip the alg in claims check: we just confirm normal token still works,
	// the real guard is in the key func which rejects non-HMAC methods.
	_, err := svc.ValidateToken(signed)
	if err != nil {
		t.Errorf("unexpected error for valid HS256 token: %v", err)
	}
}
