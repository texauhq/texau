package engines

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"gorm.io/gorm"

	"github.com/texauhq/texau-v3-workflows/services/workflow/mocks"
)

func TestGetVerifiedRichAPIAccountID_RedisHit(t *testing.T) {
	tests := []struct {
		name       string
		redisValue string
		redisErr   error
		expectOK   bool
		expectID   string
	}{
		{"verified with account id", "wsapikey-123", nil, true, "wsapikey-123"},
		{"negative cache - explicitly not connected", "false", nil, false, ""},
		{"redis error treated as not verified", "", errors.New("connection refused"), false, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			redisClient := mocks.NewMockClientsRedisClient(t)
			redisClient.EXPECT().
				Get(mock.Anything, "richapi:verified:workspace-1", mock.Anything).
				Run(func(_ context.Context, _ string, dest *string) {
					*dest = tt.redisValue
				}).
				Return(tt.redisErr)
			dataManager := mocks.NewMockDataManager(t) // no calls expected - redis alone decided

			id, ok := GetVerifiedRichAPIAccountID(context.Background(), redisClient, dataManager, "workspace-1")
			assert.Equal(t, tt.expectOK, ok)
			assert.Equal(t, tt.expectID, id)
		})
	}
}

func TestGetVerifiedRichAPIAccountID_RedisMissFallsBackToDB(t *testing.T) {
	t.Run("DB has a verified connection - caches positive result", func(t *testing.T) {
		redisClient := mocks.NewMockClientsRedisClient(t)
		redisClient.EXPECT().
			Get(mock.Anything, "richapi:verified:workspace-1", mock.Anything).
			Return(nil)
		redisClient.EXPECT().
			Set(mock.Anything, "richapi:verified:workspace-1", "wsapikey-123", mock.Anything).
			Return(nil)
		dataManager := mocks.NewMockDataManager(t)
		dataManager.EXPECT().
			GetVerifiedRichAPIWorkspaceKeyID(mock.Anything, "workspace-1").
			Return("wsapikey-123", nil)

		id, ok := GetVerifiedRichAPIAccountID(context.Background(), redisClient, dataManager, "workspace-1")
		assert.True(t, ok)
		assert.Equal(t, "wsapikey-123", id)
	})

	t.Run("DB has no connection - caches negative result", func(t *testing.T) {
		redisClient := mocks.NewMockClientsRedisClient(t)
		redisClient.EXPECT().
			Get(mock.Anything, "richapi:verified:workspace-1", mock.Anything).
			Return(nil)
		redisClient.EXPECT().
			Set(mock.Anything, "richapi:verified:workspace-1", "false", mock.Anything).
			Return(nil)
		dataManager := mocks.NewMockDataManager(t)
		dataManager.EXPECT().
			GetVerifiedRichAPIWorkspaceKeyID(mock.Anything, "workspace-1").
			Return("", gorm.ErrRecordNotFound)

		id, ok := GetVerifiedRichAPIAccountID(context.Background(), redisClient, dataManager, "workspace-1")
		assert.False(t, ok)
		assert.Equal(t, "", id)
	})

	t.Run("DB error (transient) - fails closed without negative-caching", func(t *testing.T) {
		redisClient := mocks.NewMockClientsRedisClient(t)
		redisClient.EXPECT().
			Get(mock.Anything, "richapi:verified:workspace-1", mock.Anything).
			Return(nil)
		// No Set(...) expectation - a transient DB error must NOT write the
		// no-TTL negative-cache value, since that would permanently mark a
		// possibly-connected workspace as disconnected until manually cleared.
		dataManager := mocks.NewMockDataManager(t)
		dataManager.EXPECT().
			GetVerifiedRichAPIWorkspaceKeyID(mock.Anything, "workspace-1").
			Return("", errors.New("connection timeout"))

		id, ok := GetVerifiedRichAPIAccountID(context.Background(), redisClient, dataManager, "workspace-1")
		assert.False(t, ok)
		assert.Equal(t, "", id)
	})
}

func TestGetVerifiedRichAPIAccountID_FailsClosedOnNilOrEmptyInputs(t *testing.T) {
	redisClient := mocks.NewMockClientsRedisClient(t)
	dataManager := mocks.NewMockDataManager(t)

	id, ok := GetVerifiedRichAPIAccountID(context.Background(), nil, dataManager, "workspace-1")
	assert.False(t, ok)
	assert.Equal(t, "", id)

	id, ok = GetVerifiedRichAPIAccountID(context.Background(), redisClient, nil, "workspace-1")
	assert.False(t, ok)
	assert.Equal(t, "", id)

	id, ok = GetVerifiedRichAPIAccountID(context.Background(), redisClient, dataManager, "")
	assert.False(t, ok)
	assert.Equal(t, "", id)
}

func TestIsRichAPIVerified(t *testing.T) {
	redisClient := mocks.NewMockClientsRedisClient(t)
	redisClient.EXPECT().
		Get(mock.Anything, "richapi:verified:workspace-1", mock.Anything).
		Run(func(_ context.Context, _ string, dest *string) {
			*dest = "wsapikey-123"
		}).
		Return(nil)
	dataManager := mocks.NewMockDataManager(t)

	assert.True(t, IsRichAPIVerified(context.Background(), redisClient, dataManager, "workspace-1"))
}
