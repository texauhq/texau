package services

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
)

type existingChildrenRepo struct {
	*webhookRepoFake
	children []models.TableColumn
}

func (r *existingChildrenRepo) GetColumnsByParentColumnID(ctx context.Context, tableID, parentColumnID string) ([]models.TableColumn, error) {
	return r.children, nil
}

// a retry after a partly failed save must map fields whose column was already created
func TestSyncWebhookChildColumns_RetryResolvesExistingColumn(t *testing.T) {
	cfg := newWebhookConfig(nil, nil)
	svc := newWebhookTestService(newWebhookRepo(cfg), &webhookProducerFake{})
	repo := &existingChildrenRepo{webhookRepoFake: newWebhookRepo(cfg)}
	svc.repo = repo
	repo.children = []models.TableColumn{{ID: "col-existing", ColumnName: svc.sanitizeColumnName("first")}}

	mapping := map[string]interface{}{"first": true}
	require.NoError(t, svc.syncWebhookChildColumns(context.Background(), cfg, mapping))
	assert.Equal(t, "{{col-existing}}", mapping["first"])

	// a second field still has to be created; its failure fails the save
	mapping = map[string]interface{}{"first": true, "second": true}
	require.Error(t, svc.syncWebhookChildColumns(context.Background(), cfg, mapping))
}

func TestProcessWebhookEvent_FailedEventMessageHidesInternalError(t *testing.T) {
	repo := newWebhookRepo(newWebhookConfig(nil, nil))
	repo.createCellErr = errors.New("pq: connection refused 10.0.0.5")
	svc := newWebhookTestService(repo, &webhookProducerFake{})
	require.Error(t, svc.ProcessWebhookEvent(context.Background(), newWebhookMessage(map[string]interface{}{}, nil)))
	require.NotNil(t, repo.errorMessages[0])
	assert.NotContains(t, *repo.errorMessages[0], "10.0.0.5")
	assert.Contains(t, *repo.errorMessages[0], "could not be added")
}

func TestAuthenticateWebhook_BearerSchemeIsCaseInsensitive(t *testing.T) {
	auth := models.Base64JSONB{"type": "bearer", "secret": "s3cret"}
	for _, sig := range []string{"Bearer s3cret", "bearer s3cret", "BEARER s3cret", "s3cret"} {
		assert.NoError(t, authenticateWebhook(auth, nil, sig, ""), sig)
	}
	assert.Error(t, authenticateWebhook(auth, nil, "bearer nope", ""))
}
