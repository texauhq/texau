package clients

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"net"
	"net/url"
	"os"
	"strconv"
	"strings"

	pb "github.com/texauhq/texau-v3-workflows/pkg/proto/backend"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
)

// BackendGRPCClient wraps the gRPC client connection and stub
type BackendGRPCClient struct {
	conn   *grpc.ClientConn
	client pb.BackendServiceClient
	logger *Logger
}

// NewBackendGRPCClient creates a new gRPC client for the backend service
// Note: Connection is established lazily (non-blocking) to avoid blocking app startup
func NewBackendGRPCClient(config *entities.Config, logger *Logger) (*BackendGRPCClient, error) {
	address, transport, err := backendGRPCTransport(config.BackendGRPCAddress, logger)
	if err != nil {
		return nil, err
	}
	logger.Infof(context.Background(), "Initializing backend gRPC client for address: %s", address)

	// Set up connection options (without WithBlock to make it non-blocking)
	opts := []grpc.DialOption{
		grpc.WithTransportCredentials(transport),
		grpc.WithDefaultCallOptions(
			grpc.MaxCallRecvMsgSize(10*1024*1024), // 10MB
			grpc.MaxCallSendMsgSize(10*1024*1024), // 10MB
		),
	}
	if config.GRPCSharedSecret != "" {
		opts = append(opts,
			grpc.WithChainUnaryInterceptor(sharedSecretInterceptor(config.GRPCSharedSecret)),
			grpc.WithChainStreamInterceptor(sharedSecretStreamInterceptor(config.GRPCSharedSecret)),
		)
	}

	// Establish connection (non-blocking - actual connection happens on first RPC call)
	conn, err := grpc.NewClient(address, opts...)
	if err != nil {
		return nil, fmt.Errorf("failed to initialize backend gRPC client for %s: %w", address, err)
	}

	client := pb.NewBackendServiceClient(conn)
	logger.Infof(context.Background(), "Backend gRPC client initialized successfully (connection will be established on first use)")

	return &BackendGRPCClient{
		conn:   conn,
		client: client,
		logger: logger,
	}, nil
}

func backendGRPCTransport(address string, logger *Logger) (string, credentials.TransportCredentials, error) {
	skipVerify, err := backendGRPCEnvBool("BACKEND_GRPC_INSECURE_SKIP_VERIFY")
	if err != nil {
		return "", nil, err
	}
	if skipVerify {
		return "", nil, fmt.Errorf("BACKEND_GRPC_INSECURE_SKIP_VERIFY must be false")
	}
	useTLS, err := backendGRPCEnvBool("BACKEND_GRPC_TLS_ENABLED")
	if err != nil {
		return "", nil, err
	}
	requireTLS, err := backendGRPCEnvBool("BACKEND_GRPC_REQUIRE_TLS")
	if err != nil {
		return "", nil, err
	}
	if strings.HasPrefix(strings.ToLower(address), "grpcs://") {
		target, err := url.Parse(address)
		if err != nil || target.Hostname() == "" || target.User != nil || target.Path != "" || target.RawQuery != "" || target.Fragment != "" {
			return "", nil, fmt.Errorf("invalid grpcs backend target (expected grpcs://host[:port])")
		}
		address, useTLS = target.Host, true
	}

	caFile := strings.TrimSpace(os.Getenv("BACKEND_GRPC_CA_CERT_FILE"))
	serverName := strings.TrimSpace(os.Getenv("BACKEND_GRPC_SERVER_NAME"))
	if !useTLS && caFile == "" && serverName == "" {
		if !isLoopbackGRPCTarget(address) {
			if requireTLS {
				return "", nil, fmt.Errorf("BACKEND_GRPC_REQUIRE_TLS requires TLS for non-loopback backend gRPC targets")
			}
			logger.WithFields(context.Background(), map[string]any{"address": address}).Warn("Security warning: backend gRPC is using plaintext for a non-loopback target")
		}
		return address, insecure.NewCredentials(), nil
	}

	tlsConfig := &tls.Config{
		MinVersion: tls.VersionTLS12,
		ServerName: serverName,
	}
	if caFile != "" {
		pem, err := os.ReadFile(caFile)
		if err != nil {
			return "", nil, fmt.Errorf("read backend gRPC CA certificate: %w", err)
		}
		roots := x509.NewCertPool()
		if !roots.AppendCertsFromPEM(pem) {
			return "", nil, fmt.Errorf("backend gRPC CA certificate file contains no valid certificates")
		}
		tlsConfig.RootCAs = roots
	}
	return address, credentials.NewTLS(tlsConfig), nil
}

func backendGRPCEnvBool(name string) (bool, error) {
	raw := strings.TrimSpace(os.Getenv(name))
	if raw == "" {
		return false, nil
	}
	value, err := strconv.ParseBool(raw)
	if err != nil {
		return false, fmt.Errorf("%s must be a boolean", name)
	}
	return value, nil
}

func isLoopbackGRPCTarget(address string) bool {
	address = strings.TrimPrefix(strings.TrimPrefix(address, "dns:///"), "passthrough:///")
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		host = strings.TrimPrefix(strings.TrimSuffix(address, "]"), "[")
	}
	return strings.EqualFold(host, "localhost") || net.ParseIP(host).IsLoopback()
}

// grpcSecretMetadataKey carries the shared secret the backend's gRPC interceptor checks.
const grpcSecretMetadataKey = "x-texau-grpc-secret"

// sharedSecretInterceptor attaches the shared secret to every outgoing unary call.
func sharedSecretInterceptor(secret string) grpc.UnaryClientInterceptor {
	return func(ctx context.Context, method string, req, reply any, cc *grpc.ClientConn, invoker grpc.UnaryInvoker, opts ...grpc.CallOption) error {
		return invoker(metadata.AppendToOutgoingContext(ctx, grpcSecretMetadataKey, secret), method, req, reply, cc, opts...)
	}
}

// sharedSecretStreamInterceptor attaches the shared secret to every outgoing stream.
func sharedSecretStreamInterceptor(secret string) grpc.StreamClientInterceptor {
	return func(ctx context.Context, desc *grpc.StreamDesc, cc *grpc.ClientConn, method string, streamer grpc.Streamer, opts ...grpc.CallOption) (grpc.ClientStream, error) {
		return streamer(metadata.AppendToOutgoingContext(ctx, grpcSecretMetadataKey, secret), desc, cc, method, opts...)
	}
}

// GetClient returns the underlying gRPC client for creating service instances
func (c *BackendGRPCClient) GetClient() pb.BackendServiceClient {
	return c.client
}

// Close closes the gRPC connection
func (c *BackendGRPCClient) Close() error {
	if c.conn != nil {
		c.logger.Infof(context.Background(), "Closing backend gRPC client connection")
		return c.conn.Close()
	}
	return nil
}
