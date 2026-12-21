package grpc

import (
	"context"
	"crypto/subtle"
	"fmt"
	"net"
	"os"
	"strings"

	agentpb "github.com/texauhq/texau-v3-workflows/pkg/proto/agent"
	pb "github.com/texauhq/texau-v3-workflows/pkg/proto/backend"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/data"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/gateway"
	gatewayInterfaces "github.com/texauhq/texau-v3-workflows/services/backend/gateway/interfaces"
	"github.com/texauhq/texau-v3-workflows/services/backend/handlers"
	"github.com/texauhq/texau-v3-workflows/services/backend/services"
	"github.com/texauhq/texau-v3-workflows/services/backend/storage"
	"go.uber.org/fx"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

// ServerParams defines the dependencies for the gRPC server
type ServerParams struct {
	fx.In
	Service        services.Service
	FormulaService services.FormulaService
	Repo           data.RepositoryManager
	Gateway        *gateway.Gateway
	Logger         *clients.Logger
	Storage        storage.StorageManager
	Config         *entities.Config
}

// ServerResult defines what the gRPC server provides
type ServerResult struct {
	fx.Out
	Server *grpc.Server
}

// NewGRPCServer creates and configures a new gRPC server
func NewGRPCServer(params ServerParams) (ServerResult, error) {
	// Create gRPC server with options
	opts := []grpc.ServerOption{
		grpc.MaxRecvMsgSize(10 * 1024 * 1024), // 10MB
		grpc.MaxSendMsgSize(10 * 1024 * 1024), // 10MB
	}

	tlsOption, err := backendGRPCTLSOption()
	if err != nil {
		return ServerResult{}, err
	}
	if tlsOption != nil {
		opts = append(opts, tlsOption)
	}

	// Always authenticate: with no secret configured every call is refused (fail closed).
	if params.Config.GRPCSharedSecret == "" {
		params.Logger.Warnf(context.Background(), "GRPC_SHARED_SECRET is empty: the gRPC server will refuse every call")
	}
	opts = append(opts,
		grpc.ChainUnaryInterceptor(
			unarySecretInterceptor(params.Config.GRPCSharedSecret),
			handlers.CopilotIdentityInterceptor(os.Getenv("COPILOT_GRPC_ALLOW_SYSTEM_OVERRIDE") == "true"),
		),
		grpc.ChainStreamInterceptor(streamSecretInterceptor(params.Config.GRPCSharedSecret)),
	)

	server := grpc.NewServer(opts...)

	// Create and register the backend gRPC handler
	grpcHandler := handlers.NewGRPCHandler(params.Service, params.Logger)
	pb.RegisterBackendServiceServer(server, grpcHandler)

	// The Copilot agent services are only served when the Copilot switch is on.
	if params.Config.Features.CopilotEnabled {
		registerCopilotServices(server, params)
	}

	params.Logger.Infof(context.Background(), "gRPC server created successfully")

	return ServerResult{Server: server}, nil
}

func backendGRPCTLSOption() (grpc.ServerOption, error) {
	certFile := strings.TrimSpace(os.Getenv("GRPC_TLS_CERT_FILE"))
	keyFile := strings.TrimSpace(os.Getenv("GRPC_TLS_KEY_FILE"))
	if certFile == "" && keyFile == "" {
		return nil, nil
	}
	if certFile == "" || keyFile == "" {
		return nil, fmt.Errorf("GRPC_TLS_CERT_FILE and GRPC_TLS_KEY_FILE must both be configured")
	}
	creds, err := credentials.NewServerTLSFromFile(certFile, keyFile)
	if err != nil {
		return nil, fmt.Errorf("load backend gRPC TLS certificate: %w", err)
	}
	return grpc.Creds(creds), nil
}

// registerCopilotServices registers the services the Copilot agent calls: TemplateService,
// FormulaService, ActionService, WaterfallService, IntegrationService, PromptService,
// ImportService, CreditsService, BillingService and CsvService.
func registerCopilotServices(server *grpc.Server, params ServerParams) {
	var quotaService gatewayInterfaces.QuotaService
	if params.Gateway != nil {
		quotaService = params.Gateway.QuotaService
	}
	copilotHandler := handlers.NewCopilotGRPCHandler(params.Service, params.FormulaService, params.Repo, quotaService, params.Logger, params.Storage)
	agentpb.RegisterTemplateServiceServer(server, copilotHandler)
	agentpb.RegisterFormulaServiceServer(server, copilotHandler)
	agentpb.RegisterActionServiceServer(server, copilotHandler)
	agentpb.RegisterWaterfallServiceServer(server, copilotHandler)
	agentpb.RegisterIntegrationServiceServer(server, copilotHandler)
	agentpb.RegisterPromptServiceServer(server, copilotHandler)
	agentpb.RegisterImportServiceServer(server, copilotHandler)
	agentpb.RegisterCreditsServiceServer(server, copilotHandler)
	agentpb.RegisterBillingServiceServer(server, copilotHandler)
	agentpb.RegisterCsvServiceServer(server, copilotHandler)
}

// StartGRPCServer starts the gRPC server on a separate port from HTTP
func StartGRPCServer(lc fx.Lifecycle, server *grpc.Server, config *entities.Config, logger *clients.Logger) {
	lc.Append(fx.Hook{
		OnStart: func(ctx context.Context) error {
			address, err := grpcListenAddress(config.GRPCBindHost, config.GRPCPort)
			if err != nil {
				return err
			}
			if err := validateGRPCSecret(address, config.GRPCSharedSecret); err != nil {
				return err
			}
			listener, err := net.Listen("tcp", address)
			if err != nil {
				return fmt.Errorf("failed to listen on %s: %w", address, err)
			}

			logger.Infof(ctx, "gRPC server listening on %s (HTTP server on :%s)", address, config.ServerPort)

			// Start server in a goroutine
			go func() {
				logger.Infof(context.Background(), "gRPC server started and accepting connections on %s", address)
				if err := server.Serve(listener); err != nil {
					logger.WithError(context.Background(), err).Error("gRPC server failed")
				}
			}()

			return nil
		},
		OnStop: func(ctx context.Context) error {
			logger.Infof(ctx, "Stopping gRPC server")
			server.GracefulStop()
			logger.Infof(ctx, "gRPC server stopped")
			return nil
		},
	})
}

// grpcListenAddress returns the address the gRPC server may bind.
// An empty host means loopback. Only loopback and RFC1918 (or IPv6 unique-local)
// addresses are accepted, so the port is not open on a public interface.
// "private" binds the first private IPv4 address of this host.
func grpcListenAddress(host, port string) (string, error) {
	if port == "" {
		port = "5050"
	}
	if host == "" {
		host = "127.0.0.1"
	}
	if strings.EqualFold(host, "private") {
		ip, err := firstPrivateInterfaceIP()
		if err != nil {
			return "", err
		}
		return net.JoinHostPort(ip.String(), port), nil
	}
	if strings.EqualFold(host, "localhost") {
		return net.JoinHostPort(host, port), nil
	}
	ip := net.ParseIP(host)
	if ip == nil || (!ip.IsLoopback() && !ip.IsPrivate()) {
		return "", fmt.Errorf("gRPC bind host %q is not a loopback or private address", host)
	}
	return net.JoinHostPort(ip.String(), port), nil
}

// grpcSecretMetadataKey carries the shared secret on every gRPC call.
const grpcSecretMetadataKey = "x-texau-grpc-secret"

// minGRPCSecretLength is the shortest shared secret accepted when gRPC is reachable off-host.
const minGRPCSecretLength = 32

// validateGRPCSecret requires a shared secret of at least minGRPCSecretLength characters when the
// listen address is not loopback, because other hosts on the network can then reach the port.
func validateGRPCSecret(address, secret string) error {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return fmt.Errorf("parse gRPC listen address %q: %w", address, err)
	}
	if strings.EqualFold(host, "localhost") {
		return nil
	}
	if ip := net.ParseIP(host); ip != nil && ip.IsLoopback() {
		return nil
	}
	if len(secret) < minGRPCSecretLength {
		return fmt.Errorf("GRPC_SHARED_SECRET must be at least %d characters when gRPC binds %s", minGRPCSecretLength, address)
	}
	return nil
}

// checkGRPCSecret compares the caller's secret with the configured one in constant time.
func checkGRPCSecret(ctx context.Context, secret string) error {
	if secret == "" {
		return status.Error(codes.Unauthenticated, "gRPC shared secret is not configured")
	}
	md, _ := metadata.FromIncomingContext(ctx)
	for _, got := range md.Get(grpcSecretMetadataKey) {
		if subtle.ConstantTimeCompare([]byte(got), []byte(secret)) == 1 {
			return nil
		}
	}
	return status.Error(codes.Unauthenticated, "missing or invalid gRPC credentials")
}

func unarySecretInterceptor(secret string) grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req any, _ *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
		if err := checkGRPCSecret(ctx, secret); err != nil {
			return nil, err
		}
		return handler(ctx, req)
	}
}

func streamSecretInterceptor(secret string) grpc.StreamServerInterceptor {
	return func(srv any, ss grpc.ServerStream, _ *grpc.StreamServerInfo, handler grpc.StreamHandler) error {
		if err := checkGRPCSecret(ss.Context(), secret); err != nil {
			return err
		}
		return handler(srv, ss)
	}
}

// Module exports the gRPC module for fx
var Module = fx.Options(
	fx.Provide(NewGRPCServer),
	fx.Invoke(StartGRPCServer),
)

// interfaceAddrs is a variable so tests can supply fixed interfaces.
var interfaceAddrs = net.InterfaceAddrs

// firstPrivateInterfaceIP returns the first private IPv4 address on this host.
// It serves GRPC_BIND_HOST=private on platforms such as ECS awsvpc, where the
// task IP changes on every deploy and cannot be written into the configuration.
func firstPrivateInterfaceIP() (net.IP, error) {
	addrs, err := interfaceAddrs()
	if err != nil {
		return nil, fmt.Errorf("list network interfaces: %w", err)
	}
	for _, addr := range addrs {
		ipNet, ok := addr.(*net.IPNet)
		if !ok {
			continue
		}
		if ip := ipNet.IP.To4(); ip != nil && ip.IsPrivate() {
			return ip, nil
		}
	}
	return nil, fmt.Errorf("GRPC_BIND_HOST=private but no private IPv4 interface address was found")
}
