// Package localauth issues and verifies the backend's own session tokens and
// password hashes, used when AUTH_PROVIDER=local (open-source edition).
package localauth

import (
	"errors"
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

const (
	// Issuer is the `iss` claim of every locally issued token.
	Issuer = "texau-local"
	// TokenTTL is how long a locally issued token stays valid.
	TokenTTL = 7 * 24 * time.Hour
	// MinPasswordLen is the minimum accepted password length in bytes.
	MinPasswordLen = 8
	// MaxPasswordBytes is bcrypt's input limit; longer passwords are rejected, not truncated.
	MaxPasswordBytes = 72
)

// Claims is the verified content of a local token.
type Claims struct {
	UserID    string
	JTI       string
	ExpiresAt time.Time
	// Generation is the user's session generation when the token was issued (claim "gen").
	// HasGeneration is false for tokens issued before the claim existed, which count as
	// generation 0.
	Generation    int64
	HasGeneration bool
}

// IssueToken signs an HS256 token for userID valid for TokenTTL from now. The token has no
// generation claim, the format used before session generations existed.
func IssueToken(secret, userID string, now time.Time) (string, Claims, error) {
	return issueToken(secret, userID, now, nil)
}

// IssueTokenWithGeneration is IssueToken with the user's current session generation in the
// "gen" claim, so ending all sessions can reject the token by generation.
func IssueTokenWithGeneration(secret, userID string, now time.Time, generation int64) (string, Claims, error) {
	return issueToken(secret, userID, now, &generation)
}

func issueToken(secret, userID string, now time.Time, generation *int64) (string, Claims, error) {
	jti, err := uuid.NewV7()
	if err != nil {
		return "", Claims{}, fmt.Errorf("generate token id: %w", err)
	}
	exp := now.Add(TokenTTL)
	claims := jwt.MapClaims{
		"sub": userID,
		"exp": exp.Unix(),
		"iat": now.Unix(),
		"jti": jti.String(),
		"iss": Issuer,
	}
	issued := Claims{UserID: userID, JTI: jti.String(), ExpiresAt: time.Unix(exp.Unix(), 0)}
	if generation != nil {
		claims["gen"] = *generation
		issued.Generation, issued.HasGeneration = *generation, true
	}
	signed, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(secret))
	if err != nil {
		return "", Claims{}, fmt.Errorf("sign token: %w", err)
	}
	return signed, issued, nil
}

// ParseToken verifies signature (HS256 only), issuer and expiry as of now.
func ParseToken(secret, token string, now time.Time) (Claims, error) {
	parsed, err := jwt.Parse(token, func(*jwt.Token) (interface{}, error) {
		return []byte(secret), nil
	},
		jwt.WithValidMethods([]string{"HS256"}),
		jwt.WithIssuer(Issuer),
		jwt.WithExpirationRequired(),
		jwt.WithTimeFunc(func() time.Time { return now }),
	)
	if err != nil {
		return Claims{}, err
	}
	mc, ok := parsed.Claims.(jwt.MapClaims)
	if !ok {
		return Claims{}, errors.New("invalid token claims")
	}
	sub, _ := mc.GetSubject()
	jti, _ := mc["jti"].(string)
	exp, err := mc.GetExpirationTime()
	if err != nil || exp == nil {
		return Claims{}, errors.New("token has no expiry")
	}
	if sub == "" {
		return Claims{}, errors.New("token has no subject")
	}
	if jti == "" {
		return Claims{}, errors.New("token has no id")
	}
	parsedClaims := Claims{UserID: sub, JTI: jti, ExpiresAt: exp.Time}
	if gen, ok := mc["gen"].(float64); ok {
		parsedClaims.Generation, parsedClaims.HasGeneration = int64(gen), true
	}
	return parsedClaims, nil
}

// HashPassword bcrypt-hashes pw after enforcing the length limits.
func HashPassword(pw string) (string, error) {
	if len(pw) < MinPasswordLen {
		return "", fmt.Errorf("password must be at least %d characters", MinPasswordLen)
	}
	if len(pw) > MaxPasswordBytes {
		return "", fmt.Errorf("password must be at most %d bytes", MaxPasswordBytes)
	}
	h, err := bcrypt.GenerateFromPassword([]byte(pw), bcrypt.DefaultCost)
	if err != nil {
		return "", fmt.Errorf("hash password: %w", err)
	}
	return string(h), nil
}

// CheckPassword reports whether pw matches hash.
func CheckPassword(hash, pw string) bool {
	if hash == "" {
		return false
	}
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(pw)) == nil
}

// RevokedKey is the Redis key marking a token id as revoked.
func RevokedKey(jti string) string { return "auth:revoked:" + jti }
