package grpc

import (
	"context"
	"crypto/x509"
	"encoding/pem"
	"net"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"

	"github.com/texauhq/texau-v3-workflows/pkg/clients/edition"
	agentpb "github.com/texauhq/texau-v3-workflows/pkg/proto/agent"
	pb "github.com/texauhq/texau-v3-workflows/pkg/proto/backend"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
)

func serviceNames(t *testing.T, features edition.Features) map[string]grpc.ServiceInfo {
	t.Helper()
	cfg := &entities.Config{LogLevel: "error", Features: features}
	result, err := NewGRPCServer(ServerParams{Logger: clients.NewLogger(cfg), Config: cfg})
	require.NoError(t, err)
	t.Cleanup(result.Server.Stop)
	return result.Server.GetServiceInfo()
}

func TestNewGRPCServerRegistersCopilotServicesOnlyWhenEnabled(t *testing.T) {
	off := edition.Defaults(edition.OSS)
	off.CopilotEnabled = false
	on := off
	on.CopilotEnabled = true

	hasCopilot := func(info map[string]grpc.ServiceInfo) bool {
		for name := range info {
			if strings.HasPrefix(name, "copilot.") {
				return true
			}
		}
		return false
	}
	assert.False(t, hasCopilot(serviceNames(t, off)), "copilot services must not be served when the switch is off")
	assert.True(t, hasCopilot(serviceNames(t, on)))
	assert.NotEmpty(t, serviceNames(t, off), "the backend service stays available to the workflow service")
}

func TestValidateGRPCSecret(t *testing.T) {
	long := strings.Repeat("s", 32)
	tests := []struct {
		name    string
		address string
		secret  string
		wantErr bool
	}{
		{"loopback needs no secret", "127.0.0.1:5050", "", false},
		{"localhost needs no secret", "localhost:5050", "", false},
		{"ipv6 loopback needs no secret", "[::1]:5050", "", false},
		{"private address without secret", "10.0.0.5:5050", "", true},
		{"private address with short secret", "10.0.0.5:5050", strings.Repeat("s", 31), true},
		{"private address with long secret", "10.0.0.5:5050", long, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateGRPCSecret(tt.address, tt.secret)
			if tt.wantErr {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

func TestSecretInterceptorRejectsMissingAndWrongSecret(t *testing.T) {
	secret := strings.Repeat("s", 32)
	intercept := unarySecretInterceptor(secret)
	called := false
	handler := func(ctx context.Context, req any) (any, error) {
		called = true
		return "ok", nil
	}

	for name, ctx := range map[string]context.Context{
		"no metadata":  context.Background(),
		"wrong secret": metadata.NewIncomingContext(context.Background(), metadata.Pairs(grpcSecretMetadataKey, strings.Repeat("x", 32))),
		"prefix only":  metadata.NewIncomingContext(context.Background(), metadata.Pairs(grpcSecretMetadataKey, secret[:31])),
	} {
		called = false
		_, err := intercept(ctx, nil, &grpc.UnaryServerInfo{}, handler)
		require.Error(t, err, name)
		assert.Equal(t, codes.Unauthenticated, status.Code(err), name)
		assert.False(t, called, name)
	}

	ctx := metadata.NewIncomingContext(context.Background(), metadata.Pairs(grpcSecretMetadataKey, secret))
	got, err := intercept(ctx, nil, &grpc.UnaryServerInfo{}, handler)
	require.NoError(t, err)
	assert.Equal(t, "ok", got)
	assert.True(t, called)
}

type fakeServerStream struct {
	grpc.ServerStream
	ctx context.Context
}

func (f fakeServerStream) Context() context.Context { return f.ctx }

func TestStreamSecretInterceptor(t *testing.T) {
	secret := strings.Repeat("s", 32)
	intercept := streamSecretInterceptor(secret)
	called := false
	handler := func(srv any, ss grpc.ServerStream) error { called = true; return nil }

	err := intercept(nil, fakeServerStream{ctx: context.Background()}, &grpc.StreamServerInfo{}, handler)
	assert.Equal(t, codes.Unauthenticated, status.Code(err))
	assert.False(t, called)

	ctx := metadata.NewIncomingContext(context.Background(), metadata.Pairs(grpcSecretMetadataKey, secret))
	require.NoError(t, intercept(nil, fakeServerStream{ctx: ctx}, &grpc.StreamServerInfo{}, handler))
	assert.True(t, called)
}

func TestNewGRPCServerRefusesCallsWithoutSecret(t *testing.T) {
	cfg := &entities.Config{LogLevel: "error", Features: edition.Defaults(edition.OSS)}
	result, err := NewGRPCServer(ServerParams{Logger: clients.NewLogger(cfg), Config: cfg})
	require.NoError(t, err)
	srv := result.Server
	t.Cleanup(srv.Stop)
	lis := bufconn.Listen(1 << 20)
	go func() { _ = srv.Serve(lis) }()
	conn, err := grpc.NewClient("passthrough:///bufnet",
		grpc.WithContextDialer(func(context.Context, string) (net.Conn, error) { return lis.Dial() }),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })

	// Even a caller that sends an empty secret header must be refused.
	ctx := metadata.AppendToOutgoingContext(context.Background(), grpcSecretMetadataKey, "")
	err = conn.Invoke(ctx, pb.BackendService_CheckAndAwardMilestone_FullMethodName, &pb.CheckMilestoneRequest{}, &pb.CheckMilestoneResponse{})
	assert.Equal(t, codes.Unauthenticated, status.Code(err))
}

func TestCheckGRPCSecretEmptyConfiguredSecretFailsClosed(t *testing.T) {
	ctx := metadata.NewIncomingContext(context.Background(), metadata.Pairs(grpcSecretMetadataKey, ""))
	assert.Equal(t, codes.Unauthenticated, status.Code(checkGRPCSecret(ctx, "")))
}

func TestAgentClientSendsSharedSecret(t *testing.T) {
	var got []string
	invoker := func(ctx context.Context, _ string, _, _ any, _ *grpc.ClientConn, _ ...grpc.CallOption) error {
		md, _ := metadata.FromOutgoingContext(ctx)
		got = md.Get(grpcSecretMetadataKey)
		return nil
	}
	require.NoError(t, secretUnaryClientInterceptor("s3cret")(context.Background(), "/m", nil, nil, nil, invoker))
	assert.Equal(t, []string{"s3cret"}, got)
}

func TestAgentGRPCTLSRejectsInvalidConfiguration(t *testing.T) {
	t.Setenv("AGENT_GRPC_TLS_ENABLED", "true")
	t.Setenv("AGENT_GRPC_CA_CERT_FILE", t.TempDir()+"/missing.pem")
	cfg := &entities.Config{AgentGRPCAddress: "agent.example.com:443", LogLevel: "error"}
	client, err := NewAgentGRPCClient(cfg, clients.NewLogger(cfg))
	if client != nil {
		_ = client.Close()
	}
	require.Error(t, err)
}

func TestBackendGRPCTLSRejectsPartialConfiguration(t *testing.T) {
	t.Setenv("GRPC_TLS_CERT_FILE", t.TempDir()+"/missing.pem")
	t.Setenv("GRPC_TLS_KEY_FILE", "")
	_, err := backendGRPCTLSOption()
	require.Error(t, err)
}

func TestGRPCTLSConfiguredClientAndServerHandshake(t *testing.T) {
	// Use the standard library's localhost fixture, which also has an example.com SAN.
	fixture := httptest.NewTLSServer(nil)
	fixture.Close()
	keypair := fixture.TLS.Certificates[0]
	keyDER, err := x509.MarshalPKCS8PrivateKey(keypair.PrivateKey)
	require.NoError(t, err)
	dir := t.TempDir()
	certFile, keyFile := filepath.Join(dir, "server.pem"), filepath.Join(dir, "key.pem")
	require.NoError(t, os.WriteFile(certFile, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: keypair.Certificate[0]}), 0600))
	require.NoError(t, os.WriteFile(keyFile, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER}), 0600))
	t.Setenv("GRPC_TLS_CERT_FILE", certFile)
	t.Setenv("GRPC_TLS_KEY_FILE", keyFile)
	t.Setenv("AGENT_GRPC_TLS_ENABLED", "true")
	t.Setenv("AGENT_GRPC_CA_CERT_FILE", certFile)
	t.Setenv("AGENT_GRPC_SERVER_NAME", "example.com")

	lis, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = lis.Close() })
	cfg := &entities.Config{AgentGRPCAddress: lis.Addr().String(), GRPCSharedSecret: "test-secret", LogLevel: "error"}
	logger := clients.NewLogger(cfg)
	server, err := NewGRPCServer(ServerParams{Logger: logger, Config: cfg})
	require.NoError(t, err)
	agentpb.RegisterAgentServiceServer(server.Server, testTLSAgentServer{})
	t.Cleanup(server.Server.Stop)
	go func() { _ = server.Server.Serve(lis) }()

	t.Run("trusted certificate and server name", func(t *testing.T) {
		client, err := NewAgentGRPCClient(cfg, logger)
		require.NoError(t, err)
		t.Cleanup(func() { _ = client.Close() })
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_, err = client.AddOnboardingMemory(ctx, &agentpb.AddOnboardingMemoryRequest{})
		require.NoError(t, err)
	})
	t.Run("wrong server name", func(t *testing.T) {
		t.Setenv("AGENT_GRPC_SERVER_NAME", "wrong.invalid")
		client, err := NewAgentGRPCClient(cfg, logger)
		require.NoError(t, err)
		t.Cleanup(func() { _ = client.Close() })
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_, err = client.AddOnboardingMemory(ctx, &agentpb.AddOnboardingMemoryRequest{})
		require.ErrorContains(t, err, "certificate")
	})
}

type testTLSAgentServer struct {
	agentpb.UnimplementedAgentServiceServer
}

func (testTLSAgentServer) AddOnboardingMemory(context.Context, *agentpb.AddOnboardingMemoryRequest) (*agentpb.AddOnboardingMemoryResponse, error) {
	return &agentpb.AddOnboardingMemoryResponse{}, nil
}
