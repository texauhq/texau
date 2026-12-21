package responses

import (
	"time"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
)

// OnboardingAnswerResponse represents the response for an onboarding answer
type OnboardingAnswerResponse struct {
	ID              string                 `json:"id"`
	QuestionID      string                 `json:"questionId"`
	AnswerText      *string                `json:"answerText,omitempty"`
	AnswerTextArray []string               `json:"answerTextArray,omitempty"`
	AnswerBoolean   *bool                  `json:"answerBoolean,omitempty"`
	AnswerNumber    *int                   `json:"answerNumber,omitempty"`
	AnswerJson      map[string]interface{} `json:"answerJson,omitempty"`
	CreatedAt       time.Time              `json:"createdAt"`
	UpdatedAt       time.Time              `json:"updatedAt"`
}

// ToOnboardingAnswerResponse converts a UserOnboardingAnswer model to OnboardingAnswerResponse
func ToOnboardingAnswerResponse(answer *models.UserOnboardingAnswer) *OnboardingAnswerResponse {
	response := &OnboardingAnswerResponse{
		ID:              answer.ID,
		QuestionID:      answer.QuestionID,
		AnswerText:      answer.AnswerText,
		AnswerTextArray: answer.AnswerTextArray,
		AnswerBoolean:   answer.AnswerBoolean,
		AnswerNumber:    answer.AnswerNumber,
		CreatedAt:       answer.CreatedAt,
		UpdatedAt:       answer.UpdatedAt,
	}

	// Convert answerJson if present
	if answer.AnswerJson != nil {
		if jsonMap, ok := answer.AnswerJson.(map[string]interface{}); ok {
			response.AnswerJson = jsonMap
		}
	}

	return response
}
