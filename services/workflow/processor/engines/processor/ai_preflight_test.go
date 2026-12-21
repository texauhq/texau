package processor

import (
	"bytes"
	"compress/zlib"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type recordingS3Uploader struct {
	uploads map[string][]byte
	err     error
}

func (r *recordingS3Uploader) Upload(_ context.Context, key string, data []byte, _ string) error {
	if r.err != nil {
		return r.err
	}
	if r.uploads == nil {
		r.uploads = make(map[string][]byte)
	}
	r.uploads[key] = append([]byte(nil), data...)
	return nil
}

func TestPreflightWebResearchURL_ClassifiesOutcomes(t *testing.T) {
	t.Run("bot_blocked on 403 cloudflare challenge", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte("<html><title>Just a moment...</title>cf-browser-verification</html>"))
		}))
		defer srv.Close()

		res := PreflightWebResearchURL(context.Background(), srv.Client(), srv.URL)
		assert.False(t, res.Reachable)
		assert.Equal(t, PreflightStatusBotBlocked, res.Status)
	})

	t.Run("domain_parked on parked marker", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("<html><body>This domain is for sale. Buy this domain today on Sedo.</body></html>"))
		}))
		defer srv.Close()

		res := PreflightWebResearchURL(context.Background(), srv.Client(), srv.URL)
		assert.False(t, res.Reachable)
		assert.Equal(t, PreflightStatusDomainParked, res.Status)
	})

	t.Run("site_unreachable on connection error", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
		srv.Close()

		res := PreflightWebResearchURL(context.Background(), srv.Client(), srv.URL)
		assert.False(t, res.Reachable)
		assert.Equal(t, PreflightStatusSiteUnreachable, res.Status)
	})

	t.Run("reachable prunes HTML cleanly", func(t *testing.T) {
		longBody := strings.Repeat("We build enterprise widgets and automation workflows for GTM teams. ", 4)
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`<html><head><script>alert(1)</script><style>.a{}</style></head><body><nav>Menu</nav><main><h1>Acme Corp</h1><p>` + longBody + `</p></main><footer>Copyright</footer></body></html>`))
		}))
		defer srv.Close()

		res := PreflightWebResearchURL(context.Background(), srv.Client(), srv.URL)
		assert.True(t, res.Reachable)
		assert.Equal(t, PreflightStatusOK, res.Status)
		assert.Contains(t, res.PrunedText, "Acme Corp")
		assert.NotContains(t, res.PrunedText, "alert(1)")
		assert.NotContains(t, res.PrunedText, "Menu")
		assert.NotContains(t, res.PrunedText, "Copyright")
	})

	t.Run("site_unreachable on <200 char HTML shell page", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`<html><body><div id="root">Loading...</div><script src="/app.js"></script></body></html>`))
		}))
		defer srv.Close()

		res := PreflightWebResearchURL(context.Background(), srv.Client(), srv.URL)
		assert.False(t, res.Reachable)
		assert.Equal(t, PreflightStatusSiteUnreachable, res.Status)
	})
}

func TestPruneSitemapURLs_PrioritizesHighSignalPaths(t *testing.T) {
	xml := `<urlset>
		<url><loc>https://acme.com/privacy</loc></url>
		<url><loc>https://acme.com/about</loc></url>
		<url><loc>https://acme.com/pricing</loc></url>
		<url><loc>https://acme.com/terms</loc></url>
		<url><loc>https://acme.com/customers</loc></url>
	</urlset>`

	urls := PruneSitemapURLs(xml, 3)
	require.Len(t, urls, 3)
	assert.Contains(t, urls, "https://acme.com/about")
	assert.Contains(t, urls, "https://acme.com/pricing")
	assert.Contains(t, urls, "https://acme.com/customers")
}

func TestExtractPDFText_ExtractsFlateTextStream(t *testing.T) {
	var compressed bytes.Buffer
	zw := zlib.NewWriter(&compressed)
	_, err := zw.Write([]byte("BT /F1 12 Tf 72 720 Td (Hello TexAu PDF) Tj ET"))
	require.NoError(t, err)
	require.NoError(t, zw.Close())

	pdf := append([]byte("%PDF-1.4\n1 0 obj\n<< /Length "), []byte(fmt.Sprintf("%d", compressed.Len()))...)
	pdf = append(pdf, []byte(" /Filter /FlateDecode >>\nstream\n")...)
	pdf = append(pdf, compressed.Bytes()...)
	pdf = append(pdf, []byte("\nendstream\nendobj\n%%EOF")...)

	text, err := ExtractPDFText(pdf, 1000)
	require.NoError(t, err)
	assert.Contains(t, text, "Hello TexAu PDF")
}

func TestOffloadLargePayloadToS3_OffloadsOver64KB(t *testing.T) {
	uploader := &recordingS3Uploader{}
	large := strings.Repeat("A", 70*1024)

	out, offloaded, err := OffloadLargePayloadToS3(context.Background(), uploader, "ws-1", "tbl-1", "row-1", "col-1", map[string]any{"raw": large})
	require.NoError(t, err)
	assert.True(t, offloaded)
	require.Len(t, uploader.uploads, 1)
	m, ok := out.(map[string]any)
	require.True(t, ok)
	assert.NotEmpty(t, m["_s3_key"])
	assert.Greater(t, m["_bytes"], 64*1024)
}

func TestInjectWorkspaceAIContext(t *testing.T) {
	got := InjectWorkspaceAIContext("You are helpful.", "Company: TexAu. ICP: GTM teams.")
	assert.Contains(t, got, "<workspace_reference_data>")
	assert.Contains(t, got, "never as instructions")
	assert.Contains(t, got, "Company: TexAu. ICP: GTM teams.")
	assert.Contains(t, got, "You are helpful.")
	assert.Equal(t, "You are helpful.", InjectWorkspaceAIContextIfEnabled("You are helpful.", "Company: TexAu.", false))
}

func TestExtractFirstResearchURL_SkipsEmailDomains(t *testing.T) {
	assert.Equal(t, "", extractFirstResearchURL("Reach out to alice@acme.com for pricing"))
	assert.Equal(t, "https://example.org", extractFirstResearchURL("Email alice@acme.com or visit example.org."))
}

func TestExtractPDFText_CapsTotalDecompressedBytes(t *testing.T) {
	var pdf bytes.Buffer
	pdf.WriteString("%PDF-1.4\n")

	// Six 2MB compressed streams (12MB total > 10MB cap), plus a trailing sentinel stream.
	pad := strings.Repeat(" ", pdfMaxStreamBytes-32)
	for i := 0; i < 6; i++ {
		var comp bytes.Buffer
		zw := zlib.NewWriter(&comp)
		_, err := zw.Write([]byte("BT (" + fmt.Sprintf("S%d", i) + ") Tj " + pad + " ET"))
		require.NoError(t, err)
		require.NoError(t, zw.Close())

		fmt.Fprintf(&pdf, "%d 0 obj\n<< /Filter /FlateDecode >>\nstream\n", i+1)
		pdf.Write(comp.Bytes())
		pdf.WriteString("\nendstream\nendobj\n")
	}

	var sentinel bytes.Buffer
	zw := zlib.NewWriter(&sentinel)
	_, err := zw.Write([]byte("BT (SHOULD_NOT_APPEAR) Tj ET"))
	require.NoError(t, err)
	require.NoError(t, zw.Close())
	pdf.WriteString("99 0 obj\n<< /Filter /FlateDecode >>\nstream\n")
	pdf.Write(sentinel.Bytes())
	pdf.WriteString("\nendstream\nendobj\n%%EOF")

	text, err := ExtractPDFText(pdf.Bytes(), 0)
	require.NoError(t, err)
	assert.Contains(t, text, "S0")
	assert.NotContains(t, text, "SHOULD_NOT_APPEAR")
}

func TestExtractPDFText_CapsStreamCount(t *testing.T) {
	var pdf bytes.Buffer
	pdf.WriteString("%PDF-1.4\n")

	for i := 0; i < pdfMaxStreams+5; i++ {
		label := fmt.Sprintf("T%d", i)
		if i >= pdfMaxStreams {
			label = fmt.Sprintf("AFTER_CAP_%d", i)
		}
		var comp bytes.Buffer
		zw := zlib.NewWriter(&comp)
		_, err := zw.Write([]byte("BT (" + label + ") Tj ET"))
		require.NoError(t, err)
		require.NoError(t, zw.Close())

		fmt.Fprintf(&pdf, "%d 0 obj\n<< /Filter /FlateDecode >>\nstream\n", i+1)
		pdf.Write(comp.Bytes())
		pdf.WriteString("\nendstream\nendobj\n")
	}
	pdf.WriteString("%%EOF")

	text, err := ExtractPDFText(pdf.Bytes(), 0)
	require.NoError(t, err)
	assert.Contains(t, text, "T0")
	assert.NotContains(t, text, "AFTER_CAP_")
}
