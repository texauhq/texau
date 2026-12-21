package notifications

import (
	"context"
	"time"

	"github.com/sirupsen/logrus"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/data"
)

// repoLookup is a narrow RecipientLookup that delegates to the repository. Its
// purpose is to keep notification type descriptors free of repo-shaped imports —
// descriptors only see the small RecipientLookup interface declared in registry.go,
// so they remain trivially unit-testable with a mock.
type repoLookup struct {
	repo   data.RepositoryManager
	logger *clients.Logger
}

// NewRepoLookup adapts the project's RepositoryManager to RecipientLookup.
func NewRepoLookup(repo data.RepositoryManager, logger *clients.Logger) RecipientLookup {
	return &repoLookup{repo: repo, logger: logger}
}

func (l *repoLookup) GetWorkspaceMemberUserIDs(workspaceID string) ([]string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	ids, err := l.repo.GetNotificationWorkspaceMemberUserIDs(ctx, workspaceID)
	if err != nil {
		l.logger.WithError(ctx, err).WithFields(logrus.Fields{
			"workspace_id": workspaceID,
		}).Debug("failed to resolve workspace member user ids for notification dispatch")
		return nil, err
	}
	return ids, nil
}

func (l *repoLookup) GetOrganizationMemberUserIDs(organizationID string) ([]string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	ids, err := l.repo.GetNotificationOrganizationMemberUserIDs(ctx, organizationID)
	if err != nil {
		l.logger.WithError(ctx, err).WithFields(logrus.Fields{
			"organization_id": organizationID,
		}).Debug("failed to resolve organization member user ids for notification dispatch")
		return nil, err
	}
	return ids, nil
}
