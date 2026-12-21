package scheduler

import (
	"context"
	"testing"

	"github.com/hibiken/asynq"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/services/backend/data/mocks"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
)

func TestTask10DripResumePropagatesRestrictedIdentity(t *testing.T) {
	ctx := context.Background()
	repo := &mocks.RepositoryManager{}
	repo.On("GetWorkspaceByID", ctx, "ws").Return(&models.Workspace{ID: "ws", OrgID: "org"}, nil)
	svc := &dripWorkerServiceFake{}
	worker := &Worker{repo: repo, service: svc}
	pending := `{"tableInstanceId":"table","workspaceId":"ws","userId":"user","rowId":"row","columnId":"column","agentRestricted":true,"agentApprovedColumnIds":["column"],"agentGrantId":"grant"}`
	worker.drainDripResumePendingWith(ctx, &fakeDripZSet{members: []string{pending}}, func(ctx context.Context, task *asynq.Task) error {
		return worker.handleWorkflowDripResume(ctx, task)
	})
	require.NotNil(t, svc.lastReq)
	require.True(t, svc.lastReq.AgentRestricted)
	require.Equal(t, []string{"column"}, svc.lastReq.AgentApprovedColumnIDs)
	require.Equal(t, "grant", svc.lastReq.AgentGrantID)
}

func TestTask10DripResumeRejectsUnapprovedCell(t *testing.T) {
	worker := &Worker{service: &dripWorkerServiceFake{}}
	task := asynq.NewTask(TypeWorkflowDripResume, []byte(`{"tableInstanceId":"table","workspaceId":"ws","userId":"user","rowId":"row","columnId":"unapproved","agentRestricted":true,"agentApprovedColumnIds":["approved"],"agentGrantId":"grant"}`))
	require.ErrorIs(t, worker.handleWorkflowDripResume(context.Background(), task), asynq.SkipRetry)
}
