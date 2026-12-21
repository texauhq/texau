package clients

import (
	"context"
	"fmt"
	"time"

	pb "github.com/texauhq/texau-v3-workflows/pkg/proto/backend"
)

// BackendService provides methods for calling backend gRPC service
// This file centralizes all backend gRPC calls for easy maintenance and extension
type BackendService struct {
	client pb.BackendServiceClient
	logger *Logger
}

// NewBackendService creates a new backend service instance
func NewBackendService(client pb.BackendServiceClient, logger *Logger) *BackendService {
	return &BackendService{
		client: client,
		logger: logger,
	}
}

// CheckAndAwardMilestone checks if a milestone is eligible and awards credits
func (s *BackendService) CheckAndAwardMilestone(ctx context.Context, workspaceID, milestoneType string, metadata map[string]string) (*pb.CheckMilestoneResponse, error) {
	s.logger.Infof(ctx, "Calling CheckAndAwardMilestone - workspace_id=%s, milestone_type=%s", workspaceID, milestoneType)

	// Convert string milestone type to enum
	milestoneEnum, ok := pb.MilestoneType_value[milestoneType]
	if !ok {
		return nil, fmt.Errorf("invalid milestone type: %s", milestoneType)
	}

	// Create request using builder pattern for protogen:"open.v1" compatibility
	req := &pb.CheckMilestoneRequest{}
	req.WorkspaceId = workspaceID
	req.MilestoneType = pb.MilestoneType(milestoneEnum)
	req.Metadata = metadata

	// Set a timeout for the gRPC call
	callCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	resp, err := s.client.CheckAndAwardMilestone(callCtx, req)
	if err != nil {
		s.logger.WithError(ctx, err).Error("Failed to call CheckAndAwardMilestone")
		return nil, fmt.Errorf("failed to call CheckAndAwardMilestone: %w", err)
	}

	if resp.Error != "" {
		s.logger.Errorf(ctx, "CheckAndAwardMilestone returned error: %s", resp.Error)
	} else {
		s.logger.Infof(ctx, "CheckAndAwardMilestone completed - success=%t, already_awarded=%t, credits_awarded=%d",
			resp.Success, resp.AlreadyAwarded, resp.CreditsAwarded)
	}

	return resp, nil
}

// Add more backend gRPC service methods here as needed
// Example:
// func (s *BackendService) AnotherBackendCall(ctx context.Context, ...) (*pb.AnotherResponse, error) {
//     ...
// }
