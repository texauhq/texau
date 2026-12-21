package services

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
)

func newSitemapTestService() *service {
	return &service{logger: clients.NewLogger(&entities.Config{LogLevel: "error"})}
}

// TestFindSitemapURLs_BlocksInternalHosts ensures the unauthenticated sitemap
// endpoint refuses to fetch loopback, link-local, private and cloud metadata hosts.
func TestFindSitemapURLs_BlocksInternalHosts(t *testing.T) {
	s := newSitemapTestService()

	domains := []string{
		"http://169.254.169.254",
		"http://127.0.0.1:8080",
		"http://10.0.0.1",
		"http://[::1]",
		"http://localhost:8081",
		"http://metadata.google.internal",
	}

	for _, domain := range domains {
		t.Run(domain, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()

			_, err := s.FindSitemapURLs(ctx, &requests.FindSitemapURLsRequest{Domain: domain})
			assert.ErrorContains(t, err, "validation failed")
		})
	}
}

// TestValidateURLForSSRF_RejectsUnsafeURLs covers the cases the guard used to let through.
func TestValidateURLForSSRF_RejectsUnsafeURLs(t *testing.T) {
	tests := []struct {
		name    string
		rawURL  string
		wantErr string
	}{
		{name: "file scheme", rawURL: "file:///etc/passwd", wantErr: "scheme"},
		{name: "gopher scheme", rawURL: "gopher://example.com/", wantErr: "scheme"},
		{name: "embedded credentials", rawURL: "https://user:pass@example.com/", wantErr: "credentials"},
		{name: "cloud metadata hostname", rawURL: "http://metadata.google.internal/", wantErr: "not allowed"},
		{name: "unresolvable hostname", rawURL: "https://sitemap-ssrf-test.invalid/", wantErr: "resolve"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			parsedURL, err := url.Parse(tt.rawURL)
			require.NoError(t, err)

			err = validateURLForSSRF(parsedURL)
			assert.ErrorContains(t, err, tt.wantErr)
		})
	}
}

// TestSitemapFetch_DoesNotFollowRedirectToInternalHost ensures a remote host
// cannot bounce a sitemap probe into the private network with a 302.
func TestSitemapFetch_DoesNotFollowRedirectToInternalHost(t *testing.T) {
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer target.Close()

	redirector := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL+"/sitemap.xml", http.StatusFound)
	}))
	defer redirector.Close()

	s := newSitemapTestService()

	assert.False(t, s.urlExists(context.Background(), redirector.URL+"/sitemap.xml"),
		"a redirect to a loopback host must not be followed")
}

// TestParseAllSitemaps_SkipsInternalSitemapURLs ensures sitemap locations taken
// from fetched content are re-validated before they become the next request target.
func TestParseAllSitemaps_SkipsInternalSitemapURLs(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/xml")
		_, _ = w.Write([]byte(`<?xml version="1.0" encoding="UTF-8"?><urlset><url><loc>https://example.com/page</loc></url></urlset>`))
	}))
	defer srv.Close()

	s := newSitemapTestService()

	urls, err := s.parseAllSitemaps(context.Background(), []string{srv.URL + "/sitemap.xml"}, srv.URL, make(map[string]bool), 0)
	require.NoError(t, err)
	assert.Empty(t, urls, "sitemap locations pointing at internal hosts must not be fetched")
}

func TestIsPrivateIP_BlocksIPv6PrivateAndUnspecified(t *testing.T) {
	for _, s := range []string{"::", "0.0.0.0", "fd00::1", "fd00:ec2::254", "224.0.0.1", "::ffff:10.0.0.1"} {
		if !isPrivateIP(net.ParseIP(s)) {
			t.Errorf("isPrivateIP(%q) = false, want true", s)
		}
	}
	if isPrivateIP(net.ParseIP("2001:4860:4860::8888")) {
		t.Error("public IPv6 address was blocked")
	}
}

// The URL check resolves DNS once and the request resolves it again, so a
// rebinding host can pass the check and then point at an internal IP. The
// client must re-check the address it actually dials.
func TestSSRFGuardedClient_RefusesInternalAddressAtDial(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	resp, err := newSSRFGuardedClient(5 * time.Second).Get(srv.URL)
	if resp != nil {
		_ = resp.Body.Close()
	}
	require.Error(t, err, "dialing a loopback address must be refused even without the URL pre-check")
	assert.Contains(t, err.Error(), "blocked")
}

type sitemapRoundTripFunc func(*http.Request) (*http.Response, error)

func (f sitemapRoundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func xmlHTTPResponse(body string) *http.Response {
	return &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": []string{"application/xml"}},
		Body:       io.NopCloser(strings.NewReader(body)),
	}
}

func TestSitemapParser_EnforcesSitemapCountAndByteAndURLCaps(t *testing.T) {
	t.Run("caps_child_sitemap_fetches_at_15", func(t *testing.T) {
		fetches := 0
		client := &http.Client{
			Transport: sitemapRoundTripFunc(func(r *http.Request) (*http.Response, error) {
				fetches++
				if r.URL.Path == "/sitemap_index.xml" {
					var b strings.Builder
					b.WriteString(`<?xml version="1.0" encoding="UTF-8"?><sitemapindex>`)
					for i := 0; i < 40; i++ {
						b.WriteString(`<sitemap><loc>https://93.184.216.34/child-` + string(rune('a'+(i%26))) + `-` + string(rune('0'+(i/26))) + `.xml</loc></sitemap>`)
					}
					b.WriteString(`</sitemapindex>`)
					return xmlHTTPResponse(b.String()), nil
				}
				return xmlHTTPResponse(`<?xml version="1.0" encoding="UTF-8"?><urlset><url><loc>https://example.com` + r.URL.Path + `</loc></url></urlset>`), nil
			}),
		}

		s := newSitemapTestService()
		s.sitemapHTTPClient = client

		urls, err := s.collectSitemapURLsWithBudget(context.Background(), []string{"https://93.184.216.34/sitemap_index.xml"}, "https://93.184.216.34", 10000)
		require.NoError(t, err)
		assert.Equal(t, maxSitemapCount, fetches, "must stop after %d total sitemap fetches", maxSitemapCount)
		assert.Len(t, urls, maxSitemapCount-1)
	})

	t.Run("caps_collected_urls_at_limit", func(t *testing.T) {
		fetches := 0
		client := &http.Client{
			Transport: sitemapRoundTripFunc(func(r *http.Request) (*http.Response, error) {
				fetches++
				var b strings.Builder
				b.WriteString(`<?xml version="1.0" encoding="UTF-8"?><urlset>`)
				for i := 0; i < 150; i++ {
					b.WriteString(`<url><loc>https://example.com/p/` + r.URL.Path + `/` + string(rune('a'+(i%26))) + string(rune('0'+((i/26)%10))) + `</loc></url>`)
				}
				b.WriteString(`</urlset>`)
				return xmlHTTPResponse(b.String()), nil
			}),
		}

		s := newSitemapTestService()
		s.sitemapHTTPClient = client

		urls, err := s.collectSitemapURLsWithBudget(context.Background(), []string{
			"https://93.184.216.34/s1.xml",
			"https://93.184.216.34/s2.xml",
			"https://93.184.216.34/s3.xml",
		}, "https://93.184.216.34", 200)
		require.NoError(t, err)
		assert.Len(t, urls, 200)
		assert.Equal(t, 2, fetches, "must stop fetching once URL cap is reached")
	})

	t.Run("enforces_cumulative_byte_budget", func(t *testing.T) {
		fetches := 0
		chunk := strings.Repeat("x", 4*1024*1024) // ~4 MiB per sitemap
		client := &http.Client{
			Transport: sitemapRoundTripFunc(func(r *http.Request) (*http.Response, error) {
				fetches++
				return xmlHTTPResponse(`<?xml version="1.0" encoding="UTF-8"?><urlset><!-- ` + chunk + ` --><url><loc>https://example.com` + r.URL.Path + `</loc></url></urlset>`), nil
			}),
		}

		s := newSitemapTestService()
		s.sitemapHTTPClient = client

		urls, err := s.collectSitemapURLsWithBudget(context.Background(), []string{
			"https://93.184.216.34/s1.xml",
			"https://93.184.216.34/s2.xml",
			"https://93.184.216.34/s3.xml",
			"https://93.184.216.34/s4.xml",
			"https://93.184.216.34/s5.xml",
		}, "https://93.184.216.34", 10000)
		require.NoError(t, err)
		assert.Equal(t, 3, fetches, "must stop once 10 MiB cumulative budget is exhausted")
		assert.LessOrEqual(t, len(urls), 3)
	})
}

func TestAdminAndIntegrationHTTPClients_RefuseInternalAddressAtDial(t *testing.T) {
	s := &service{
		config: &entities.Config{LogLevel: "error", AdminHTTPTimeoutSeconds: 5},
		logger: clients.NewLogger(&entities.Config{LogLevel: "error"}),
	}
	s.initAdminHTTPClient()

	t.Run("adminHTTPClient_pins_dial_and_blocks_loopback", func(t *testing.T) {
		resp, err := s.getAdminHTTPClient().Get("http://127.0.0.1:8080/internal")
		if resp != nil {
			_ = resp.Body.Close()
		}
		require.Error(t, err)
		assert.Contains(t, err.Error(), "blocked")
	})

	t.Run("integrationHTTPClient_pins_dial_and_blocks_loopback", func(t *testing.T) {
		resp, err := s.getIntegrationHTTPClient().Get("http://127.0.0.1:8080/internal")
		if resp != nil {
			_ = resp.Body.Close()
		}
		require.Error(t, err)
		assert.Contains(t, err.Error(), "blocked")
	})
}
