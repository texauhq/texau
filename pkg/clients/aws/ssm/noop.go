package ssm

import (
	"context"
	"fmt"

	"github.com/texauhq/texau-v3-workflows/pkg/observability/logging"
)

// noopClient is a no-op implementation for when SSM is not configured
type noopClient struct {
	logger *logging.Logger
}

func (n *noopClient) GetParameter(ctx context.Context, name string) (string, error) {
	n.logger.Warn(ctx, "SSM GetParameter called but SSM is not configured")
	return "", fmt.Errorf("SSM not configured")
}

func (n *noopClient) PutParameter(ctx context.Context, name string, value string, overwrite bool) error {
	n.logger.Warn(ctx, "SSM PutParameter called but SSM is not configured")
	return fmt.Errorf("SSM not configured")
}

func (n *noopClient) DeleteParameter(ctx context.Context, name string) error {
	n.logger.Warn(ctx, "SSM DeleteParameter called but SSM is not configured")
	return fmt.Errorf("SSM not configured")
}

func (n *noopClient) GetCrmCredentials(ctx context.Context, path string) (*CrmCredentials, error) {
	n.logger.Warn(ctx, "SSM GetCrmCredentials called but SSM is not configured")
	return nil, fmt.Errorf("SSM not configured")
}

func (n *noopClient) StoreCrmCredentials(ctx context.Context, path string, creds *CrmCredentials) error {
	n.logger.Warn(ctx, "SSM StoreCrmCredentials called but SSM is not configured")
	return fmt.Errorf("SSM not configured")
}

func (n *noopClient) BuildCrmSecretPath(workspaceID, provider string) string {
	return fmt.Sprintf("/%s/%s", workspaceID, provider)
}
