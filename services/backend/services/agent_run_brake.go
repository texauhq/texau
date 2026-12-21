package services

import (
	"context"
	"errors"
	"net/http"

	backendErrors "github.com/texauhq/texau-v3-workflows/services/backend/errors"
)

// AgentRunBrake charges one run start to the run brake of the token making the request. The
// auth middleware puts it in the request context; the service calls it before a token's cell
// write that can start an auto-triggered run.
type AgentRunBrake func(ctx context.Context) error

type agentRunBrakeKey struct{}

// WithAgentRunBrake returns ctx carrying the run brake of a token request.
func WithAgentRunBrake(ctx context.Context, b AgentRunBrake) context.Context {
	return context.WithValue(ctx, agentRunBrakeKey{}, b)
}

// AgentRunBrakeFrom returns the run brake of a token request, or nil.
func AgentRunBrakeFrom(ctx context.Context) AgentRunBrake {
	b, _ := ctx.Value(agentRunBrakeKey{}).(AgentRunBrake)
	return b
}

// AgentReauthorize checks again, later, that the token behind a request may still act: its
// grant is live (not revoked, not expired) and its owner is still an active member of the
// workspace. The auth middleware puts it in the request context; an auto-triggered run calls
// it when it fires, after the request has ended.
type AgentReauthorize func(ctx context.Context) error

type agentReauthorizeKey struct{}

// WithAgentReauthorize returns ctx carrying the re-check of a token request.
func WithAgentReauthorize(ctx context.Context, f AgentReauthorize) context.Context {
	return context.WithValue(ctx, agentReauthorizeKey{}, f)
}

// AgentReauthorizeFrom returns the re-check of a token request, or nil.
func AgentReauthorizeFrom(ctx context.Context) AgentReauthorize {
	f, _ := ctx.Value(agentReauthorizeKey{}).(AgentReauthorize)
	return f
}

// AgentRunLimitError is the 429 a token gets when it has started too many runs this hour.
// Details carry retryAfterSeconds, which the error handler sends as Retry-After.
func AgentRunLimitError(retryAfterSeconds int) error {
	return backendErrors.NewDomainError("agent_run_limit", "This token has started too many runs this hour",
		http.StatusTooManyRequests, map[string]interface{}{"retryAfterSeconds": retryAfterSeconds})
}

// chargeAgentRuns charges n run starts to the token's brake before they happen. It fails
// closed: a token request without a brake, or a brake that cannot be read, is refused.
func chargeAgentRuns(ctx context.Context, n int) error {
	if n <= 0 || !isAgentCaller(ctx) {
		return nil
	}
	brake := AgentRunBrakeFrom(ctx)
	if brake == nil {
		return ErrAgentAccessUnavailable
	}
	for i := 0; i < n; i++ {
		if err := brake(ctx); err != nil {
			if errors.Is(err, ErrAgentRunScope) {
				return ErrAgentRunScope
			}
			var limit *AgentLimitError
			if errors.As(err, &limit) {
				return AgentRunLimitError(limit.RetryAfterSeconds)
			}
			return ErrAgentAccessUnavailable
		}
	}
	return nil
}
