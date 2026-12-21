package clients

import (
	"context"
	"encoding/pem"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
	"google.golang.org/grpc"
	"google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/metadata"
)

func TestSharedSecretInterceptorSendsSecret(t *testing.T) {
	var seen []string
	invoker := func(ctx context.Context, method string, req, reply any, cc *grpc.ClientConn, opts ...grpc.CallOption) error {
		md, _ := metadata.FromOutgoingContext(ctx)
		seen = md.Get(grpcSecretMetadataKey)
		return nil
	}

	err := sharedSecretInterceptor("shared-secret-value")(context.Background(), "/backend.Service/Call", nil, nil, nil, invoker)

	require.NoError(t, err)
	assert.Equal(t, []string{"shared-secret-value"}, seen)
}

func TestSharedSecretStreamInterceptorSendsSecret(t *testing.T) {
	var seen []string
	streamer := func(ctx context.Context, desc *grpc.StreamDesc, cc *grpc.ClientConn, method string, opts ...grpc.CallOption) (grpc.ClientStream, error) {
		md, _ := metadata.FromOutgoingContext(ctx)
		seen = md.Get(grpcSecretMetadataKey)
		return nil, nil
	}

	_, err := sharedSecretStreamInterceptor("shared-secret-value")(context.Background(), &grpc.StreamDesc{}, nil, "/backend.Service/Stream", streamer)

	require.NoError(t, err)
	assert.Equal(t, []string{"shared-secret-value"}, seen)
}

func TestBackendGRPCClient_TransportPolicy(t *testing.T) {
	for _, tc := range []struct {
		name, address, enabled, caFile, requireTLS, skipVerify, wantError string
	}{
		{name: "local plaintext", address: "localhost:5050", requireTLS: "true"},
		{name: "remote plaintext rejected", address: "dns:///backend.example:5050", requireTLS: "true", wantError: "TLS"},
		{name: "enabled with missing CA", address: "backend.example:5050", enabled: "true", caFile: "missing-test-ca.pem", wantError: "CA"},
		{name: "CA implies TLS", address: "backend.example:5050", caFile: "missing-test-ca.pem", wantError: "CA"},
		{name: "skip verification rejected", address: "localhost:5050", enabled: "true", skipVerify: "true", wantError: "BACKEND_GRPC_INSECURE_SKIP_VERIFY"},
		{name: "grpcs implies TLS", address: "grpcs://backend.example:5050", requireTLS: "true"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("BACKEND_GRPC_TLS_ENABLED", tc.enabled)
			t.Setenv("BACKEND_GRPC_CA_CERT_FILE", tc.caFile)
			t.Setenv("BACKEND_GRPC_SERVER_NAME", "")
			t.Setenv("BACKEND_GRPC_REQUIRE_TLS", tc.requireTLS)
			t.Setenv("BACKEND_GRPC_INSECURE_SKIP_VERIFY", tc.skipVerify)
			client, err := NewBackendGRPCClient(&entities.Config{BackendGRPCAddress: tc.address}, NewLogger(&entities.Config{LogLevel: "error"}))
			if client != nil {
				t.Cleanup(func() { _ = client.Close() })
			}
			if tc.wantError != "" {
				require.ErrorContains(t, err, tc.wantError)
			} else {
				require.NoError(t, err)
			}
		})
	}
}

func TestBackendGRPCClient_VerifiesTLSHandshake(t *testing.T) {
	server := grpc.NewServer()
	healthpb.RegisterHealthServer(server, health.NewServer())
	httpServer := httptest.NewUnstartedServer(server)
	httpServer.EnableHTTP2 = true
	httpServer.StartTLS()
	t.Cleanup(server.Stop)
	t.Cleanup(httpServer.Close)
	cert := httpServer.Certificate()
	caFile := filepath.Join(t.TempDir(), "backend-ca.pem")
	require.NoError(t, os.WriteFile(caFile, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: cert.Raw}), 0600))

	t.Setenv("BACKEND_GRPC_TLS_ENABLED", "false")
	t.Setenv("BACKEND_GRPC_REQUIRE_TLS", "true")
	t.Setenv("BACKEND_GRPC_INSECURE_SKIP_VERIFY", "false")
	address := "grpcs://" + strings.TrimPrefix(httpServer.URL, "https://")
	for _, tc := range []struct {
		name, ca, serverName string
		wantError            string
	}{
		{name: "trusted CA and matching name", ca: caFile, serverName: cert.DNSNames[0]},
		{name: "untrusted CA", serverName: cert.DNSNames[0], wantError: "unknown authority"},
		{name: "mismatched name", ca: caFile, serverName: "name-mismatch.example", wantError: "name-mismatch.example"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("BACKEND_GRPC_CA_CERT_FILE", tc.ca)
			t.Setenv("BACKEND_GRPC_SERVER_NAME", tc.serverName)
			client, err := NewBackendGRPCClient(&entities.Config{BackendGRPCAddress: address}, NewLogger(&entities.Config{LogLevel: "error"}))
			require.NoError(t, err)
			defer func() { _ = client.Close() }()
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			resp, err := healthpb.NewHealthClient(client.conn).Check(ctx, &healthpb.HealthCheckRequest{})
			if tc.wantError != "" {
				require.ErrorContains(t, err, tc.wantError)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, healthpb.HealthCheckResponse_SERVING, resp.Status)
		})
	}
}
