package mcpbridge

import (
	"fmt"
	"sync"
)

// sessionBudget is the credit and run budget of this process: every paid start (run_table,
// test_column, and cell writes or imports that start a paid auto-run) reserves its estimate
// before the call. It lives in memory, so a restart resets it and a second texau-mcp process
// has its own.
type sessionBudget struct {
	mu          sync.Mutex
	credits     float64
	runs        int
	creditsUsed float64
	runsUsed    int
}

func newSessionBudget(cfg Config) *sessionBudget {
	b := &sessionBudget{credits: defaultMaxCreditsPerSession, runs: defaultMaxRunsPerSession}
	if cfg.MaxCreditsPerSession != nil {
		b.credits = *cfg.MaxCreditsPerSession
	}
	if cfg.MaxRunsPerSession > 0 {
		b.runs = cfg.MaxRunsPerSession
	}
	return b
}

// reservation is credits and one run taken from the budget for one paid start.
type reservation struct {
	b       *sessionBudget
	credits float64
	runs    int
}

// reserve takes credits and one run from the budget, or refuses with session_budget_exceeded.
// A budget of 0 credits refuses every paid start, whatever its estimate.
func (b *sessionBudget) reserve(credits float64) (*reservation, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.credits <= 0 {
		return nil, &ToolError{Code: "session_budget_exceeded", Message: "TEXAU_MCP_MAX_CREDITS_PER_SESSION is 0, so this " +
			"texau-mcp session starts no paid runs. A person can raise it in the MCP config and restart texau-mcp."}
	}
	if b.runsUsed+1 > b.runs {
		return nil, &ToolError{Code: "session_budget_exceeded", Message: fmt.Sprintf("this texau-mcp session has already started "+
			"%d paid runs, the most TEXAU_MCP_MAX_RUNS_PER_SESSION allows. A person can raise it in the MCP config and restart "+
			"texau-mcp; do not work around it.", b.runsUsed)}
	}
	if b.creditsUsed+credits > b.credits {
		return nil, &ToolError{Code: "session_budget_exceeded", Message: fmt.Sprintf("this start is estimated at %.4g credits, "+
			"but this texau-mcp session has %.4g of its %.4g credits left (TEXAU_MCP_MAX_CREDITS_PER_SESSION). A person can raise "+
			"it in the MCP config and restart texau-mcp; do not work around it.", credits, b.credits-b.creditsUsed, b.credits)}
	}
	b.creditsUsed += credits
	b.runsUsed++
	return &reservation{b: b, credits: credits, runs: 1}, nil
}

// release gives the reservation back: the server definitely did not take the run. It is safe
// on nil and does nothing the second time.
func (r *reservation) release() {
	if r == nil || r.b == nil {
		return
	}
	r.b.mu.Lock()
	r.b.creditsUsed -= r.credits
	r.b.runsUsed -= r.runs
	r.b.mu.Unlock()
	r.b = nil
}

// settle keeps the reservation when the server took the call or may have (outcome unknown),
// and releases it when err is a definite failure.
func (r *reservation) settle(err error) {
	if err != nil && !isOutcomeUnknown(err) {
		r.release()
	}
}

// summary is the budget for whoami and get_credit_balance.
func (b *sessionBudget) summary() map[string]any {
	b.mu.Lock()
	defer b.mu.Unlock()
	return map[string]any{
		"credits":     b.credits,
		"creditsUsed": b.creditsUsed,
		"creditsLeft": max(b.credits-b.creditsUsed, 0),
		"runs":        b.runs,
		"runsUsed":    b.runsUsed,
		"runsLeft":    max(b.runs-b.runsUsed, 0),
		"note": "This budget is for this texau-mcp process only: a restart resets it, and another texau-mcp process has " +
			"its own. Auto-run columns also spend when other people edit, or schedules and webhooks run, outside it.",
	}
}
