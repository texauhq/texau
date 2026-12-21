package requests

// QuestionURI represents URL parameters for onboarding question routes
type QuestionURI struct {
	QuestionID string `uri:"questionId" binding:"required,uuid"`
}

// SubmitAnswerRequest represents the request to submit an onboarding answer
// Exactly one answer field must be populated
type SubmitAnswerRequest struct {
	AnswerText      *string                `json:"answerText,omitempty"`
	AnswerTextArray []string               `json:"answerTextArray,omitempty"`
	AnswerBoolean   *bool                  `json:"answerBoolean,omitempty"`
	AnswerNumber    *int                   `json:"answerNumber,omitempty"`
	AnswerJson      map[string]interface{} `json:"answerJson,omitempty"`
}

// OnboardingMemoryQA is one question/answer pair forwarded to the agent service
// for persistence as a long-lived Mem0 fact.
type OnboardingMemoryQA struct {
	Question string `json:"question" binding:"required"`
	Answer   string `json:"answer"   binding:"required"`
}

// OnboardingMemoryRequest is the body of POST /api/v1/onboarding/memory.
// The FE sends all Discovery answers in one batch after the questionnaire is
// complete; on skip it sends nothing.
type OnboardingMemoryRequest struct {
	QAPairs []OnboardingMemoryQA `json:"qaPairs" binding:"required,min=1,dive"`
}
