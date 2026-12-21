package workflow

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/workflow/clients"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
	"github.com/texauhq/texau-v3-workflows/services/workflow/mocks"
)

func TestGetTotalCreditsUsedForJob(t *testing.T) {
	logger := clients.NewLogger(&entities.Config{LogLevel: "error"})

	t.Run("returns total credits from data manager", func(t *testing.T) {
		mockData := mocks.NewMockDataManager(t)
		mockData.EXPECT().GetTotalCreditsUsedByJobID(mock.Anything, "job-123").Return(1500, nil)

		executor := &WorkflowExecutor{
			dataManager: mockData,
			logger:      logger,
		}

		total := executor.getTotalCreditsUsedForJob(context.Background(), "job-123")
		require.Equal(t, 1500, total)
	})

	t.Run("returns zero on error", func(t *testing.T) {
		mockData := mocks.NewMockDataManager(t)
		mockData.EXPECT().GetTotalCreditsUsedByJobID(mock.Anything, "job-err").Return(0, errors.New("boom"))

		executor := &WorkflowExecutor{
			dataManager: mockData,
			logger:      logger,
		}

		total := executor.getTotalCreditsUsedForJob(context.Background(), "job-err")
		require.Equal(t, 0, total)
	})
}
