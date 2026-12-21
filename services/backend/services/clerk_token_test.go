package services

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
)

// newJWKSServer serves a JWKS document containing the given public key and
// counts every request it receives.
func newJWKSServer(t *testing.T, kid string, pub *rsa.PublicKey, hits *int64) *httptest.Server {
	t.Helper()

	mux := http.NewServeMux()
	mux.HandleFunc("/.well-known/jwks.json", func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt64(hits, 1)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(JWKS{Keys: []JWK{{
			Kid: kid,
			Kty: "RSA",
			Use: "sig",
			N:   base64.RawURLEncoding.EncodeToString(pub.N.Bytes()),
			E:   base64.RawURLEncoding.EncodeToString(big.NewInt(int64(pub.E)).Bytes()),
		}}})
	})

	ts := httptest.NewServer(mux)
	t.Cleanup(ts.Close)
	return ts
}

// signClerkToken mints an RS256 token for the given issuer and subject.
func signClerkToken(t *testing.T, key *rsa.PrivateKey, kid, issuer, sub string) string {
	t.Helper()

	token := jwt.NewWithClaims(jwt.SigningMethodRS256, &ClerkTokenClaims{
		Sub: sub,
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    issuer,
			Subject:   sub,
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
		},
	})
	token.Header["kid"] = kid

	signed, err := token.SignedString(key)
	require.NoError(t, err)
	return signed
}

func newClerkTestService(issuer string) *service {
	return &service{
		config: &entities.Config{ClerkIssuer: issuer},
		logger: clients.NewLogger(&entities.Config{LogLevel: "error"}),
	}
}

// A token whose issuer is not the configured Clerk issuer must be rejected, and
// must never cause an outbound request to the issuer it names.
func TestVerifyClerkTokenRejectsForeignIssuer(t *testing.T) {
	attackerKey, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)

	var hits int64
	attackerJWKS := newJWKSServer(t, "attacker-kid", &attackerKey.PublicKey, &hits)

	signed := signClerkToken(t, attackerKey, "attacker-kid", attackerJWKS.URL, "user_victim")

	svc := newClerkTestService("https://legit.clerk.accounts.dev")

	sub, err := svc.VerifyClerkToken(context.Background(), signed)

	assert.Error(t, err, "token signed by a foreign issuer must be rejected")
	assert.Empty(t, sub, "no subject may be returned for a foreign issuer token")
	assert.Equal(t, int64(0), atomic.LoadInt64(&hits), "no JWKS request may be made to a non-allowlisted issuer")
}

// With no Clerk issuer configured the verifier must fail closed rather than
// trusting whatever the token claims.
func TestVerifyClerkTokenFailsClosedWithoutConfiguredIssuer(t *testing.T) {
	attackerKey, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)

	var hits int64
	attackerJWKS := newJWKSServer(t, "attacker-kid", &attackerKey.PublicKey, &hits)

	signed := signClerkToken(t, attackerKey, "attacker-kid", attackerJWKS.URL, "user_victim")

	svc := newClerkTestService("")

	sub, err := svc.VerifyClerkToken(context.Background(), signed)

	assert.Error(t, err, "verification must fail when no Clerk issuer is configured")
	assert.Empty(t, sub)
	assert.Equal(t, int64(0), atomic.LoadInt64(&hits), "no JWKS request may be made when no issuer is configured")
}

// A token from the configured issuer is still accepted, and its JWKS is fetched
// only once across repeated verifications.
func TestVerifyClerkTokenAcceptsConfiguredIssuer(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)

	var hits int64
	clerkJWKS := newJWKSServer(t, "clerk-kid", &key.PublicKey, &hits)

	signed := signClerkToken(t, key, "clerk-kid", clerkJWKS.URL, "user_real")

	svc := newClerkTestService(clerkJWKS.URL)

	sub, err := svc.VerifyClerkToken(context.Background(), signed)
	require.NoError(t, err)
	assert.Equal(t, "user_real", sub)

	sub, err = svc.VerifyClerkToken(context.Background(), signed)
	require.NoError(t, err)
	assert.Equal(t, "user_real", sub)

	assert.Equal(t, int64(1), atomic.LoadInt64(&hits), "JWKS must be cached per issuer")
}

// A token from the configured issuer with no expiry must be rejected.
func TestVerifyClerkTokenRequiresExpiry(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)

	var hits int64
	clerkJWKS := newJWKSServer(t, "clerk-kid", &key.PublicKey, &hits)

	token := jwt.NewWithClaims(jwt.SigningMethodRS256, &ClerkTokenClaims{
		Sub: "user_real",
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:   clerkJWKS.URL,
			Subject:  "user_real",
			IssuedAt: jwt.NewNumericDate(time.Now()),
		},
	})
	token.Header["kid"] = "clerk-kid"
	signed, err := token.SignedString(key)
	require.NoError(t, err)

	svc := newClerkTestService(clerkJWKS.URL)

	sub, err := svc.VerifyClerkToken(context.Background(), signed)
	assert.Error(t, err, "a token without an expiry must be rejected")
	assert.Empty(t, sub)
}

// rotatingJWKSServer serves whichever key is current, so a test can rotate keys mid-run.
func rotatingJWKSServer(t *testing.T, current *atomic.Value, hits *int64) *httptest.Server {
	t.Helper()

	mux := http.NewServeMux()
	mux.HandleFunc("/.well-known/jwks.json", func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt64(hits, 1)
		k := current.Load().(JWK)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(JWKS{Keys: []JWK{k}})
	})

	ts := httptest.NewServer(mux)
	t.Cleanup(ts.Close)
	return ts
}

func jwkFor(kid string, pub *rsa.PublicKey) JWK {
	return JWK{
		Kid: kid,
		Kty: "RSA",
		Use: "sig",
		N:   base64.RawURLEncoding.EncodeToString(pub.N.Bytes()),
		E:   base64.RawURLEncoding.EncodeToString(big.NewInt(int64(pub.E)).Bytes()),
	}
}

// After Clerk rotates its signing key, a token with the new kid must verify at
// once, not after the cached JWKS expires.
func TestVerifyClerkTokenRefetchesJWKSOnUnknownKid(t *testing.T) {
	oldKey, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	newKey, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)

	var current atomic.Value
	current.Store(jwkFor("old-kid", &oldKey.PublicKey))
	var hits int64
	jwksServer := rotatingJWKSServer(t, &current, &hits)
	svc := newClerkTestService(jwksServer.URL)

	_, err = svc.VerifyClerkToken(context.Background(), signClerkToken(t, oldKey, "old-kid", jwksServer.URL, "user_a"))
	require.NoError(t, err)

	current.Store(jwkFor("new-kid", &newKey.PublicKey))

	sub, err := svc.VerifyClerkToken(context.Background(), signClerkToken(t, newKey, "new-kid", jwksServer.URL, "user_b"))
	require.NoError(t, err)
	assert.Equal(t, "user_b", sub)
	assert.Equal(t, int64(2), atomic.LoadInt64(&hits))
}

// Tokens with made-up kids must not turn into one JWKS request each.
func TestVerifyClerkTokenRateLimitsKidMissRefetch(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)

	var current atomic.Value
	current.Store(jwkFor("real-kid", &key.PublicKey))
	var hits int64
	jwksServer := rotatingJWKSServer(t, &current, &hits)
	svc := newClerkTestService(jwksServer.URL)

	for i := 0; i < 5; i++ {
		_, err := svc.VerifyClerkToken(context.Background(), signClerkToken(t, key, "bogus-kid", jwksServer.URL, "user_x"))
		require.Error(t, err)
	}
	assert.LessOrEqual(t, atomic.LoadInt64(&hits), int64(2))
}
