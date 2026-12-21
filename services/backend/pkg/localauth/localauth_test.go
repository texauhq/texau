package localauth

import (
	"crypto/rand"
	"crypto/rsa"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const testSecret = "0123456789abcdef0123456789abcdef"

var t0 = time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)

func signHS256(t *testing.T, secret string, claims jwt.MapClaims) string {
	t.Helper()
	s, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(secret))
	require.NoError(t, err)
	return s
}

func TestIssueAndParseToken_RoundTrip(t *testing.T) {
	token, issued, err := IssueToken(testSecret, "u1", t0)
	require.NoError(t, err)
	assert.Equal(t, "u1", issued.UserID)

	claims, err := ParseToken(testSecret, token, t0.Add(time.Hour))
	require.NoError(t, err)
	assert.Equal(t, "u1", claims.UserID)
	assert.NotEmpty(t, claims.JTI)
	assert.Equal(t, t0.Add(168*time.Hour).Unix(), claims.ExpiresAt.Unix())
}

func TestParseToken_RejectsExpired(t *testing.T) {
	token, _, err := IssueToken(testSecret, "u1", t0)
	require.NoError(t, err)
	_, err = ParseToken(testSecret, token, t0.Add(TokenTTL+time.Second))
	assert.Error(t, err)
}

func TestParseToken_RejectsWrongSecret(t *testing.T) {
	token, _, err := IssueToken(testSecret, "u1", t0)
	require.NoError(t, err)
	_, err = ParseToken(strings.Repeat("x", 32), token, t0)
	assert.Error(t, err)
}

func TestParseToken_RejectsNoExp(t *testing.T) {
	token := signHS256(t, testSecret, jwt.MapClaims{"sub": "u1", "iss": Issuer, "jti": "j1"})
	_, err := ParseToken(testSecret, token, t0)
	assert.Error(t, err)
}

func TestParseToken_RejectsNoSub(t *testing.T) {
	token := signHS256(t, testSecret, jwt.MapClaims{"iss": Issuer, "jti": "j1", "exp": t0.Add(time.Hour).Unix()})
	_, err := ParseToken(testSecret, token, t0)
	assert.Error(t, err)
}

func TestParseToken_RejectsNoJTI(t *testing.T) {
	token := signHS256(t, testSecret, jwt.MapClaims{"sub": "u1", "iss": Issuer, "exp": t0.Add(time.Hour).Unix()})
	_, err := ParseToken(testSecret, token, t0)
	assert.Error(t, err)
}

func TestParseToken_RejectsWrongIssuer(t *testing.T) {
	token := signHS256(t, testSecret, jwt.MapClaims{"sub": "u1", "iss": "clerk", "jti": "j1", "exp": t0.Add(time.Hour).Unix()})
	_, err := ParseToken(testSecret, token, t0)
	assert.Error(t, err)
}

func TestParseToken_RejectsAlgNone(t *testing.T) {
	token, err := jwt.NewWithClaims(jwt.SigningMethodNone, jwt.MapClaims{
		"sub": "u1", "iss": Issuer, "jti": "j1", "exp": t0.Add(time.Hour).Unix(),
	}).SignedString(jwt.UnsafeAllowNoneSignatureType)
	require.NoError(t, err)
	_, err = ParseToken(testSecret, token, t0)
	assert.Error(t, err)
}

func TestParseToken_RejectsRS256(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	token, err := jwt.NewWithClaims(jwt.SigningMethodRS256, jwt.MapClaims{
		"sub": "u1", "iss": Issuer, "jti": "j1", "exp": t0.Add(time.Hour).Unix(),
	}).SignedString(key)
	require.NoError(t, err)
	_, err = ParseToken(testSecret, token, t0)
	assert.Error(t, err)
}

func TestHashPassword_TooShort(t *testing.T) {
	_, err := HashPassword("1234567")
	assert.Error(t, err)
}

func TestHashPassword_TooLong(t *testing.T) {
	_, err := HashPassword(strings.Repeat("a", 73))
	assert.Error(t, err)
}

func TestCheckPassword(t *testing.T) {
	hash, err := HashPassword("correct horse")
	require.NoError(t, err)
	assert.True(t, CheckPassword(hash, "correct horse"))
	assert.False(t, CheckPassword(hash, "wrong horse"))
	assert.False(t, CheckPassword("", "correct horse"))
}

func TestRevokedKey(t *testing.T) {
	assert.Equal(t, "auth:revoked:abc", RevokedKey("abc"))
}

func TestIssueTokenWithGeneration_CarriesTheGeneration(t *testing.T) {
	token, issued, err := IssueTokenWithGeneration(testSecret, "u1", t0, 7)
	require.NoError(t, err)
	assert.True(t, issued.HasGeneration)
	assert.Equal(t, int64(7), issued.Generation)

	claims, err := ParseToken(testSecret, token, t0)
	require.NoError(t, err)
	assert.True(t, claims.HasGeneration)
	assert.Equal(t, int64(7), claims.Generation)
}

func TestParseToken_TokenWithoutGenerationClaimIsGenerationZero(t *testing.T) {
	token, _, err := IssueToken(testSecret, "u1", t0)
	require.NoError(t, err)

	claims, err := ParseToken(testSecret, token, t0)
	require.NoError(t, err)
	assert.False(t, claims.HasGeneration)
	assert.Zero(t, claims.Generation)
}
