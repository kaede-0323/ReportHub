package service

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"
	"report-share/internal/config"
)

// Claims represents the JWT claims used in this application.
type Claims struct {
	UserID  int32 `json:"user_id"`
	IsAdmin bool  `json:"is_admin"`
	jwt.RegisteredClaims
}

// AuthService handles authentication-related operations.
type AuthService struct {
	validDomains map[string]struct{}
	jwtSecret    []byte
}

// domainFile represents the structure of the school domain JSON files.
type domainFile struct {
	Version int                    `json:"version"`
	Schools map[string]interface{} `json:"schools"`
}

// NewAuthService creates an AuthService by loading domain data from the given JSON files.
func NewAuthService(jwtSecret string, domainFiles ...string) (*AuthService, error) {
	validDomains := make(map[string]struct{})

	for _, path := range domainFiles {
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("failed to read domain file %s: %w", path, err)
		}

		var df domainFile
		if err := json.Unmarshal(data, &df); err != nil {
			return nil, fmt.Errorf("failed to parse domain file %s: %w", path, err)
		}

		for domain := range df.Schools {
			validDomains[domain] = struct{}{}
		}
	}

	return &AuthService{
		validDomains: validDomains,
		jwtSecret:    []byte(jwtSecret),
	}, nil
}

// IsSchoolEmail returns true if the email belongs to a known school domain.
// It validates that the email contains exactly one '@' and checks suffix match
// against the loaded domain set.
func (s *AuthService) IsSchoolEmail(email string) bool {
	parts := strings.Split(email, "@")
	if len(parts) != 2 {
		return false
	}

	domain := strings.ToLower(parts[1])
	if domain == "" {
		return false
	}

	for d := range s.validDomains {
		if domain == d || strings.HasSuffix(domain, "."+d) {
			return true
		}
	}

	return false
}

// HashPassword generates a bcrypt hash of the given password using cost 12.
func (s *AuthService) HashPassword(password string) (string, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), 12)
	if err != nil {
		return "", fmt.Errorf("failed to hash password: %w", err)
	}
	return string(hash), nil
}

// CheckPassword reports whether the plaintext password matches the bcrypt hash.
func (s *AuthService) CheckPassword(hash, password string) bool {
	err := bcrypt.CompareHashAndPassword([]byte(hash), []byte(password))
	return err == nil
}

// GenerateToken creates a signed JWT for the given user.
func (s *AuthService) GenerateToken(userID int32, isAdmin bool) (string, error) {
	now := time.Now()
	claims := Claims{
		UserID:  userID,
		IsAdmin: isAdmin,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(now.Add(config.JWTExpiration)),
			IssuedAt:  jwt.NewNumericDate(now),
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := token.SignedString(s.jwtSecret)
	if err != nil {
		return "", fmt.Errorf("failed to sign token: %w", err)
	}
	return signed, nil
}

// ValidateToken parses and validates a JWT string, returning the claims on success.
func (s *AuthService) ValidateToken(tokenString string) (*Claims, error) {
	token, err := jwt.ParseWithClaims(tokenString, &Claims{}, func(t *jwt.Token) (interface{}, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", t.Header["alg"])
		}
		return s.jwtSecret, nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to parse token: %w", err)
	}

	claims, ok := token.Claims.(*Claims)
	if !ok || !token.Valid {
		return nil, fmt.Errorf("invalid token claims")
	}

	return claims, nil
}
