package grpc

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	agentpb "github.com/texauhq/texau-v3-workflows/pkg/proto/agent"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/keepalive"
	"google.golang.org/grpc/metadata"
)

// AgentGRPCClient wraps a connection to the AgentService
type AgentGRPCClient struct {
	conn   *grpc.ClientConn
	client agentpb.AgentServiceClient
	logger *clients.Logger
	addr   string
}

// NewAgentGRPCClient creates a new AgentGRPCClient
func NewAgentGRPCClient(cfg *entities.Config, logger *clients.Logger) (*AgentGRPCClient, error) {
	addr := cfg.AgentGRPCAddress
	if addr == "" {
		logger.Infof(context.Background(), "Agent gRPC address not configured, skipping agent client initialization")
		return &AgentGRPCClient{logger: logger}, nil
	}

	logger.Infof(context.Background(), "Initializing Agent gRPC client for address: %s", addr)

	transportCreds, err := agentGRPCTransportCredentials()
	if err != nil {
		return nil, err
	}
	opts := []grpc.DialOption{
		grpc.WithTransportCredentials(transportCreds),
		grpc.WithChainUnaryInterceptor(secretUnaryClientInterceptor(cfg.GRPCSharedSecret)),
		grpc.WithChainStreamInterceptor(secretStreamClientInterceptor(cfg.GRPCSharedSecret)),
		grpc.WithDefaultCallOptions(
			grpc.MaxCallRecvMsgSize(10*1024*1024),
			grpc.MaxCallSendMsgSize(10*1024*1024),
		),
		grpc.WithKeepaliveParams(keepalive.ClientParameters{
			// Send pings every 30s when idle to detect dead connections early
			// and keep the connection alive through server-side MaxConnectionIdle.
			Time:                30 * time.Second,
			Timeout:             10 * time.Second,
			PermitWithoutStream: true,
		}),
	}

	conn, err := grpc.NewClient(addr, opts...)
	if err != nil {
		return nil, fmt.Errorf("failed to create agent grpc client at %s: %w", addr, err)
	}

	c := agentpb.NewAgentServiceClient(conn)

	logger.Infof(context.Background(), "Agent gRPC client initialized")

	return &AgentGRPCClient{conn: conn, client: c, logger: logger, addr: addr}, nil
}

func agentGRPCTransportCredentials() (credentials.TransportCredentials, error) {
	rawEnabled := strings.TrimSpace(os.Getenv("AGENT_GRPC_TLS_ENABLED"))
	if rawEnabled == "" {
		rawEnabled = "false"
	}
	enabled, err := strconv.ParseBool(rawEnabled)
	if err != nil {
		return nil, fmt.Errorf("invalid AGENT_GRPC_TLS_ENABLED: %w", err)
	}
	if !enabled {
		return insecure.NewCredentials(), nil
	}

	cfg := &tls.Config{
		MinVersion: tls.VersionTLS12,
		ServerName: strings.TrimSpace(os.Getenv("AGENT_GRPC_SERVER_NAME")),
	}
	if caFile := strings.TrimSpace(os.Getenv("AGENT_GRPC_CA_CERT_FILE")); caFile != "" {
		pem, err := os.ReadFile(caFile)
		if err != nil {
			return nil, fmt.Errorf("read AGENT_GRPC_CA_CERT_FILE: %w", err)
		}
		cfg.RootCAs = x509.NewCertPool()
		if !cfg.RootCAs.AppendCertsFromPEM(pem) {
			return nil, fmt.Errorf("AGENT_GRPC_CA_CERT_FILE contains no valid certificates")
		}
	}
	return credentials.NewTLS(cfg), nil
}

// GetClient returns the underlying generated client
func (c *AgentGRPCClient) GetClient() agentpb.AgentServiceClient {
	return c.client
}

// ProcessQuery starts the server-streaming ProcessQuery RPC
func (c *AgentGRPCClient) ProcessQuery(ctx context.Context, req *agentpb.QueryRequest) (agentpb.AgentService_ProcessQueryClient, error) {
	return c.client.ProcessQuery(ctx, req)
}

// AddOnboardingMemory persists onboarding QA pairs as facts in Mem0 via the agent service.
// Returns (nil, nil) when the agent client isn't configured so callers can no-op safely.
func (c *AgentGRPCClient) AddOnboardingMemory(ctx context.Context, req *agentpb.AddOnboardingMemoryRequest) (*agentpb.AddOnboardingMemoryResponse, error) {
	if c.client == nil {
		return nil, nil
	}
	return c.client.AddOnboardingMemory(ctx, req)
}

// Close closes the underlying connection
func (c *AgentGRPCClient) Close() error {
	if c.conn != nil {
		c.logger.Infof(context.Background(), "Closing Agent gRPC client connection to %s", c.addr)
		return c.conn.Close()
	}
	return nil
}

// secretUnaryClientInterceptor sends the shared secret as metadata on every outgoing call.
func secretUnaryClientInterceptor(secret string) grpc.UnaryClientInterceptor {
	return func(ctx context.Context, method string, req, reply any, cc *grpc.ClientConn, invoker grpc.UnaryInvoker, opts ...grpc.CallOption) error {
		return invoker(withSecret(ctx, secret), method, req, reply, cc, opts...)
	}
}

func secretStreamClientInterceptor(secret string) grpc.StreamClientInterceptor {
	return func(ctx context.Context, desc *grpc.StreamDesc, cc *grpc.ClientConn, method string, streamer grpc.Streamer, opts ...grpc.CallOption) (grpc.ClientStream, error) {
		return streamer(withSecret(ctx, secret), desc, cc, method, opts...)
	}
}

func withSecret(ctx context.Context, secret string) context.Context {
	if secret == "" {
		return ctx
	}
	return metadata.AppendToOutgoingContext(ctx, grpcSecretMetadataKey, secret)
}
