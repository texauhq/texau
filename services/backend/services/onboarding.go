package services

import (
	"context"
	"fmt"
	"sync"

	"github.com/sirupsen/logrus"
	agentpb "github.com/texauhq/texau-v3-workflows/pkg/proto/agent"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
)

// OnboardingMemoryClient pushes onboarding QA pairs to the agent service so they
// become long-lived Mem0 facts. Implemented by *grpc.AgentGRPCClient.
type OnboardingMemoryClient interface {
	AddOnboardingMemory(ctx context.Context, req *agentpb.AddOnboardingMemoryRequest) (*agentpb.AddOnboardingMemoryResponse, error)
}

// onboardingMemoryClient is set once at startup from main.go (mirroring the
// SetNotificationRegistry pattern) so NewService's signature stays small.
var (
	onboardingMemoryClient   OnboardingMemoryClient
	onboardingMemoryClientMu sync.RWMutex
)

// SetOnboardingMemoryClient wires the agent client used to persist onboarding
// answers as Mem0 facts. Called from main.go via fx.Invoke after FX wiring.
func SetOnboardingMemoryClient(c OnboardingMemoryClient) {
	onboardingMemoryClientMu.Lock()
	onboardingMemoryClient = c
	onboardingMemoryClientMu.Unlock()
}

func getOnboardingMemoryClient() OnboardingMemoryClient {
	onboardingMemoryClientMu.RLock()
	defer onboardingMemoryClientMu.RUnlock()
	return onboardingMemoryClient
}

// GetUserOnboardingAnswers retrieves all onboarding answers for a user
func (s *service) GetUserOnboardingAnswers(ctx context.Context, userID string) ([]models.UserOnboardingAnswer, error) {
	answers, err := s.repo.GetUserOnboardingAnswers(ctx, userID)
	if err != nil {
		s.logger.WithError(ctx, err).Error("Failed to get user onboarding answers")
		return nil, fmt.Errorf("failed to get user onboarding answers: %w", err)
	}

	return answers, nil
}

// SubmitOnboardingAnswer submits or updates an answer to an onboarding question
func (s *service) SubmitOnboardingAnswer(ctx context.Context, userID string, questionID string, req *requests.SubmitAnswerRequest) (*models.UserOnboardingAnswer, error) {
	// Validate that exactly one answer field is provided
	if err := validateExactlyOneAnswer(req); err != nil {
		return nil, err
	}

	// Check if an answer already exists (used for PostHog tracking)
	existing, _ := s.repo.GetUserOnboardingAnswers(ctx, userID)
	isUpdate := false
	for _, a := range existing {
		if a.QuestionID == questionID {
			isUpdate = true
			break
		}
	}

	// Create answer model
	answer := &models.UserOnboardingAnswer{
		UserID:          userID,
		QuestionID:      questionID,
		AnswerText:      req.AnswerText,
		AnswerTextArray: req.AnswerTextArray,
		AnswerBoolean:   req.AnswerBoolean,
		AnswerNumber:    req.AnswerNumber,
		AnswerJson:      req.AnswerJson,
	}

	// Ensure empty arrays are initialized
	if answer.AnswerTextArray == nil {
		answer.AnswerTextArray = []string{}
	}

	// Upsert the answer
	if err := s.repo.UpsertOnboardingAnswer(ctx, answer); err != nil {
		s.logger.WithError(ctx, err).Error("Failed to upsert onboarding answer")
		return nil, fmt.Errorf("failed to submit onboarding answer: %w", err)
	}

	// Track PostHog event (non-blocking — log error but don't fail the request)
	answerType := onboardingAnswerType(req)
	workspaceID := ""
	if user, err := s.repo.GetUserByIDWithWorkspaces(ctx, userID); err == nil && len(user.Members) > 0 {
		workspaceID = user.Members[0].WorkspaceID
	}
	if err := s.TrackOnboardingAnswerSubmitted(ctx, userID, workspaceID, questionID, answerType, isUpdate); err != nil {
		s.logger.WithError(ctx, err).Warn("Failed to track onboarding answer submitted event")
	}

	return answer, nil
}

// PushOnboardingMemory forwards the Discovery QA batch to the agent service so
// Mem0 has them as long-lived facts available to future Copilot turns.
// Best-effort by contract: gRPC failures and a `success=false` response are
// logged and surface to the caller as (false, nil) — never as an error. The
// recommender works without these memories; they only sharpen ranking.
func (s *service) PushOnboardingMemory(ctx context.Context, userID, workspaceID string, req *requests.OnboardingMemoryRequest) (bool, error) {
	client := getOnboardingMemoryClient()
	if client == nil {
		s.logger.WithFields(ctx, logrus.Fields{
			"user_id":      userID,
			"workspace_id": workspaceID,
		}).Warn("Onboarding memory client not configured; skipping push")
		return false, nil
	}

	pairs := make([]*agentpb.OnboardingQA, 0, len(req.QAPairs))
	for _, p := range req.QAPairs {
		pairs = append(pairs, &agentpb.OnboardingQA{Question: p.Question, Answer: p.Answer})
	}

	resp, err := client.AddOnboardingMemory(ctx, &agentpb.AddOnboardingMemoryRequest{
		WorkspaceId: workspaceID,
		UserId:      userID,
		Source:      "onboarding",
		QaPairs:     pairs,
	})
	if err != nil {
		s.logger.WithError(ctx, err).WithFields(logrus.Fields{
			"user_id":      userID,
			"workspace_id": workspaceID,
		}).Warn("Failed to push onboarding memory to agent service")
		return false, nil
	}
	if resp == nil || !resp.GetSuccess() {
		errMsg := ""
		if resp != nil {
			errMsg = resp.GetError()
		}
		s.logger.WithFields(ctx, logrus.Fields{
			"user_id":      userID,
			"workspace_id": workspaceID,
			"error":        errMsg,
		}).Warn("Agent service rejected onboarding memory push")
		return false, nil
	}
	s.logger.WithFields(ctx, logrus.Fields{
		"user_id":      userID,
		"workspace_id": workspaceID,
		"accepted":     resp.GetAccepted(),
	}).Info("Onboarding memory pushed to agent service")
	return true, nil
}

// onboardingAnswerType returns a string identifying which answer field is populated
func onboardingAnswerType(req *requests.SubmitAnswerRequest) string {
	if req.AnswerText != nil {
		return "text"
	}
	if len(req.AnswerTextArray) > 0 {
		return "text_array"
	}
	if req.AnswerBoolean != nil {
		return "boolean"
	}
	if req.AnswerNumber != nil {
		return "number"
	}
	if len(req.AnswerJson) > 0 {
		return "json"
	}
	return "unknown"
}

// validateExactlyOneAnswer validates that exactly one answer field is populated
func validateExactlyOneAnswer(req *requests.SubmitAnswerRequest) error {
	populatedFields := 0

	if req.AnswerText != nil {
		populatedFields++
	}
	if len(req.AnswerTextArray) > 0 {
		populatedFields++
	}
	if req.AnswerBoolean != nil {
		populatedFields++
	}
	if req.AnswerNumber != nil {
		populatedFields++
	}
	if len(req.AnswerJson) > 0 {
		populatedFields++
	}

	if populatedFields == 0 {
		return fmt.Errorf("at least one answer field must be provided")
	}

	if populatedFields > 1 {
		return fmt.Errorf("only one answer field should be provided")
	}

	return nil
}
