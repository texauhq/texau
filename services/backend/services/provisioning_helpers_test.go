package services

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/pkg/clients/posthog"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	backendErrors "github.com/texauhq/texau-v3-workflows/services/backend/errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
)

// recordingPostHog keeps every event.
type recordingPostHog struct {
	posthog.Client
	mu     sync.Mutex
	events []posthog.TrackEvent
}

func (p *recordingPostHog) TrackWithFlags(_ context.Context, e posthog.TrackEvent) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.events = append(p.events, e)
	return nil
}

func (p *recordingPostHog) Capture(ctx context.Context, e posthog.CaptureEvent) error {
	return p.TrackWithFlags(ctx, posthog.TrackEvent{DistinctID: e.DistinctID, Event: e.Event, Properties: e.Properties})
}

func (p *recordingPostHog) named(name string) []posthog.TrackEvent {
	p.mu.Lock()
	defer p.mu.Unlock()
	var out []posthog.TrackEvent
	for _, e := range p.events {
		if e.Event == name {
			out = append(out, e)
		}
	}
	return out
}

var clerkTestKey = sync.OnceValue(func() *rsa.PrivateKey {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		panic(err)
	}
	return key
})

// clerkStub is a Clerk instance: token keys and the Backend API user endpoint.
type clerkStub struct {
	jwks  *httptest.Server
	api   *httptest.Server
	mu    sync.Mutex
	users map[string]clients.ClerkUser
	calls []string // "METHOD path"
}

func newClerkStub(t *testing.T) *clerkStub {
	t.Helper()
	var hits int64
	c := &clerkStub{users: map[string]clients.ClerkUser{}}
	c.jwks = newJWKSServer(t, "kid", &clerkTestKey().PublicKey, &hits)
	c.api = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c.mu.Lock()
		defer c.mu.Unlock()
		c.calls = append(c.calls, r.Method+" "+r.URL.Path)
		u, ok := c.users[strings.TrimPrefix(r.URL.Path, "/users/")]
		if !ok {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		_ = json.NewEncoder(w).Encode(u)
	}))
	t.Cleanup(c.api.Close)
	return c
}

func (c *clerkStub) put(clerkID, email, first, last, verification string) {
	addr := clients.ClerkEmailAddress{ID: "em", EmailAddress: email}
	addr.Verification.Status = verification
	c.mu.Lock()
	defer c.mu.Unlock()
	c.users[clerkID] = clients.ClerkUser{ID: clerkID, PrimaryEmailAddressID: "em", FirstName: first, LastName: last, EmailAddresses: []clients.ClerkEmailAddress{addr}}
}

// attach points svc at this Clerk instance.
func (c *clerkStub) attach(svc *service) {
	svc.config.ClerkIssuer = c.jwks.URL
	svc.clerkClient = clients.NewClerkClient(svc.config, svc.logger)
	svc.clerkClient.BaseURL = c.api.URL
}

// emailable answers the service's Emailable calls with handler.
func emailable(t *testing.T, svc *service, handler http.HandlerFunc) {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	target, err := url.Parse(srv.URL)
	require.NoError(t, err)
	svc.config.EmailableAPIKey = "test-key"
	svc.adminHTTPClient = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		r = r.Clone(r.Context())
		r.URL.Scheme, r.URL.Host = target.Scheme, target.Host
		return http.DefaultTransport.RoundTrip(r)
	})}
}

func emailableVerdict(body string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(body)) }
}

func requireCode(t *testing.T, err error, code string, status int) {
	t.Helper()
	require.Error(t, err)
	d := backendErrors.Transform(err)
	assert.Equal(t, code, string(d.Code))
	assert.Equal(t, status, d.StatusCode)
}
