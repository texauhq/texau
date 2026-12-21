package handlers

import (
	"context"

	pb "github.com/texauhq/texau-v3-workflows/pkg/proto/backend"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/services"
)

// GRPCHandler implements the gRPC server interface
type GRPCHandler struct {
	pb.UnimplementedBackendServiceServer
	service services.Service
	logger  *clients.Logger
}

// NewGRPCHandler creates a new gRPC handler instance
func NewGRPCHandler(
	service services.Service,
	logger *clients.Logger,
) *GRPCHandler {
	return &GRPCHandler{
		service: service,
		logger:  logger,
	}
}

// CheckAndAwardMilestone checks if a milestone is eligible and awards credits
func (h *GRPCHandler) CheckAndAwardMilestone(ctx context.Context, req *pb.CheckMilestoneRequest) (*pb.CheckMilestoneResponse, error) {
	h.logger.Infof(ctx, "Received gRPC request: CheckAndAwardMilestone - workspace_id=%s, milestone_type=%s",
		req.WorkspaceId, req.MilestoneType)

	// Call the service layer to check and award milestone
	result, err := h.service.CheckAndAwardMilestone(ctx, req.WorkspaceId, req.MilestoneType.String(), req.Metadata)
	if err != nil {
		h.logger.WithError(ctx, err).Error("Failed to check and award milestone")
		return &pb.CheckMilestoneResponse{
			Success: false,
			Error:   err.Error(),
		}, nil
	}

	return &pb.CheckMilestoneResponse{
		Success:        result.Success,
		AlreadyAwarded: result.AlreadyAwarded,
		CreditsAwarded: result.CreditsAwarded,
		Message:        result.Message,
	}, nil
}
