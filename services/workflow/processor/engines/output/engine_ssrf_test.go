package output

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/texauhq/texau-v3-workflows/services/workflow/clients"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
	"github.com/texauhq/texau-v3-workflows/services/workflow/utils"
)

// TestExecuteOutgoingWebhook_BlocksInternalTargets asserts the outgoing webhook
// delivery refuses user-supplied URLs that point at internal or reserved hosts.
func TestExecuteOutgoingWebhook_BlocksInternalTargets(t *testing.T) {
	logger := clients.NewLogger(&entities.Config{LogLevel: "error"})
	engine := NewEngine(nil, nil, nil, nil, logger, nil, nil)

	tests := []struct {
		name    string
		url     string
		wantErr string
	}{
		{name: "aws metadata", url: "http://169.254.169.254/latest/meta-data/", wantErr: "not allowed"},
		{name: "ecs credentials", url: "http://169.254.170.2/v2/credentials/", wantErr: "not allowed"},
		{name: "loopback", url: "http://127.0.0.1:22/", wantErr: "not allowed"},
		{name: "private range", url: "http://10.0.0.1/", wantErr: "not allowed"},
		{name: "ipv6 loopback", url: "http://[::1]/", wantErr: "not allowed"},
		{name: "file scheme", url: "file:///etc/passwd", wantErr: "only http:// and https:// schemes are allowed"},
		{name: "embedded credentials", url: "http://user:pass@example.com/", wantErr: "embedded credentials are not allowed"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()

			req := &utils.ExecutionRequest{
				RowId: "row-1",
				Node: &entities.Node{
					ID:   "col-1",
					Type: "out",
					ColumnConfig: &entities.ColumnConfig{
						Type:     "OUTGOING",
						IsActive: true,
						URL:      tt.url,
						Method:   "GET",
					},
				},
			}

			_, err := engine.executeOutgoingWebhook(ctx, req, map[string]interface{}{})
			assert.ErrorContains(t, err, tt.wantErr)
		})
	}
}
