package services

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/texauhq/texau-v3-workflows/pkg/clients/edition"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"gorm.io/gorm"
)

const selfHostPlanID = "00000000-0000-4000-8000-000000000010"

// selfHostRepo records repository calls during self-host subscription setup.
type selfHostRepo struct {
	nopRepo
	plans       map[string]*models.Plan
	planKeys    []string
	planErr     error
	existing    *models.Subscription
	subLookups  int
	created     *models.Subscription
	creates     int
	linkedSub   interface{}
	creditCalls int
	ent         *models.WorkspaceEntitlement
	upserts     int
	org         *models.Organization
	orgLoads    int

	trialCredits        int
	grantedTrialCredits int
}

func (r *selfHostRepo) GetPlanByKey(ctx context.Context, key string) (*models.Plan, error) {
	r.planKeys = append(r.planKeys, key)
	if r.planErr != nil {
		return nil, r.planErr
	}
	if r.plans == nil {
		return nil, gorm.ErrRecordNotFound
	}
	p := r.plans[key]
	if p == nil {
		return nil, gorm.ErrRecordNotFound
	}
	return p, nil
}

func (r *selfHostRepo) FindSubscriptionByWorkspaceID(ctx context.Context, id string) (*models.Subscription, error) {
	r.subLookups++
	if r.existing != nil {
		return r.existing, nil
	}
	return r.created, nil
}

func (r *selfHostRepo) CreateSubscription(ctx context.Context, s *models.Subscription) error {
	r.creates++
	if s.ID == "" {
		s.ID = "sub-created"
	}
	r.created = s
	return nil
}

func (r *selfHostRepo) UpdateWorkspace(ctx context.Context, id string, u map[string]interface{}) error {
	r.linkedSub = u["subscriptionId"]
	return nil
}

func (r *selfHostRepo) GetPlanWorkspaceEntitlement(ctx context.Context, planID string) (*models.PlanWorkspaceEntitlement, error) {
	return &models.PlanWorkspaceEntitlement{PlanID: planID, TotalLiveTables: 1}, nil
}

func (r *selfHostRepo) UpsertWorkspaceEntitlement(ctx context.Context, e *models.WorkspaceEntitlement) error {
	r.upserts++
	r.ent = e
	return nil
}

func (r *selfHostRepo) AddCreditsToWorkspace(ctx context.Context, workspaceID string, credits int, source string) error {
	r.creditCalls++
	return nil
}

func (r *selfHostRepo) GrantCreditsWithLedger(_ context.Context, _ string, amount int, _, _, _ string) (bool, error) {
	r.grantedTrialCredits = amount
	return true, nil
}

func (r *selfHostRepo) GetWorkspaceEntitlement(ctx context.Context, workspaceID string) (*models.WorkspaceEntitlement, error) {
	if r.ent == nil {
		return nil, nil
	}
	return r.ent, nil
}

func (r *selfHostRepo) GetOrganizationByID(ctx context.Context, id string) (*models.Organization, error) {
	r.orgLoads++
	if r.org == nil {
		return nil, errors.New("organization not found")
	}
	return r.org, nil
}

func (r *selfHostRepo) GetWorkspaceByIDIncludingDeleted(ctx context.Context, workspaceID string) (*models.Workspace, error) {
	return &models.Workspace{ID: workspaceID, UserID: "user-1"}, nil
}

func (r *selfHostRepo) GetUserByID(ctx context.Context, id string) (*models.User, error) {
	return nil, errors.New("user not found")
}

func quietLogger() *clients.Logger {
	logger := clients.NewLogger(&entities.Config{LogLevel: "error"})
	logger.SetOutput(io.Discard)
	return logger
}

func captureLogger() (*clients.Logger, *bytes.Buffer) {
	buf := &bytes.Buffer{}
	logger := clients.NewLogger(&entities.Config{LogLevel: "info"})
	logger.SetOutput(buf)
	return logger, buf
}

func billingOffConfig() *entities.Config {
	return &entities.Config{Features: edition.Defaults(edition.OSS)}
}

func billingOnConfig() *entities.Config {
	return &entities.Config{Features: edition.Defaults(edition.Hosted)}
}

func selfHostPlans() map[string]*models.Plan {
	return map[string]*models.Plan{
		"self_host_plan": {ID: selfHostPlanID, Key: "self_host_plan", Title: "Self-hosted"},
		"trial_plan":     {ID: "plan-trial", Key: "trial_plan", Title: "Trial"},
		"free_plan":      {ID: "plan-free", Key: "free_plan", Title: "Free"},
	}
}

func TestAttachStarterSubscription_BillingOff_UsesSelfHostPlan(t *testing.T) {
	repo := &selfHostRepo{plans: selfHostPlans()}
	s := &service{config: billingOffConfig(), repo: repo, logger: quietLogger()}

	_, err := s.attachStarterSubscriptionLocked(context.Background(), "ws-1", "org-1")
	if err != nil {
		t.Fatalf("attachStarterSubscriptionLocked: %v", err)
	}
	sub := repo.created
	if sub == nil || sub.PlanId == nil || *sub.PlanId != selfHostPlanID {
		t.Fatalf("subscription plan = %v, want %s", sub, selfHostPlanID)
	}
	if sub.Status != "active" {
		t.Fatalf("status = %q, want active", sub.Status)
	}
	if sub.CurrentPeriodEnd != nil {
		t.Fatalf("self-host subscription must not carry a period end: %+v", sub)
	}
	if sub.Term != models.SubscriptionTermMonthly || sub.CurrentPeriodStart == nil {
		t.Fatalf("term/period start = %q / %v", sub.Term, sub.CurrentPeriodStart)
	}
	if repo.creditCalls != 0 {
		t.Fatalf("credits granted %d times, want 0", repo.creditCalls)
	}
	if repo.ent == nil || repo.ent.WorkspaceID != "ws-1" {
		t.Fatalf("entitlement snapshot not written: %+v", repo.ent)
	}
	if repo.linkedSub != sub.ID {
		t.Fatalf("workspace not linked to subscription: %v", repo.linkedSub)
	}
}

func TestEnsureSelfHostSubscription_Idempotent(t *testing.T) {
	existing := &models.Subscription{ID: "sub-existing", WorkspaceId: "ws-1", Status: "trialing"}
	repo := &selfHostRepo{plans: selfHostPlans(), existing: existing}
	s := &service{config: billingOffConfig(), repo: repo, logger: quietLogger()}

	got, err := s.ensureSelfHostSubscription(context.Background(), "ws-1")
	if err != nil {
		t.Fatalf("ensureSelfHostSubscription: %v", err)
	}
	if got != existing {
		t.Fatalf("got %+v, want existing subscription as is", got)
	}
	if repo.creates != 0 {
		t.Fatalf("CreateSubscription called %d times, want 0", repo.creates)
	}
}

func TestEnsureSelfHostSubscription_PlanMissing(t *testing.T) {
	repo := &selfHostRepo{}
	s := &service{config: billingOffConfig(), repo: repo, logger: quietLogger()}

	_, err := s.ensureSelfHostSubscription(context.Background(), "ws-1")
	if err == nil || !strings.Contains(err.Error(), "0008_self_host_plan.sql") {
		t.Fatalf("err = %v, want it to mention 0008_self_host_plan.sql", err)
	}
	if repo.creates != 0 {
		t.Fatalf("missing plan created %d subscriptions", repo.creates)
	}
}

func TestEnsureSelfHostSubscription_DBErrorIsNotSeedMissing(t *testing.T) {
	repo := &selfHostRepo{planErr: errors.New("connection refused")}
	s := &service{config: billingOffConfig(), repo: repo, logger: quietLogger()}

	_, err := s.ensureSelfHostSubscription(context.Background(), "ws-1")
	if err == nil || !errors.Is(err, repo.planErr) {
		t.Fatalf("err = %v, want wrapped connection refused", err)
	}
	if strings.Contains(err.Error(), "0008_self_host_plan.sql") {
		t.Fatalf("db error reported as a missing seed: %v", err)
	}
}

func TestAssignFreePlan_BillingOff_PlanMissing_DoesNotPanic(t *testing.T) {
	repo := &selfHostRepo{}
	logger, buf := captureLogger()
	s := &service{config: billingOffConfig(), repo: repo, logger: logger}

	s.assignFreePlan(context.Background(), "ws-1", "org-1")

	if repo.creates != 0 || repo.created != nil {
		t.Fatalf("missing seed created a subscription: %+v", repo.created)
	}
	if !strings.Contains(buf.String(), "0008_self_host_plan.sql") {
		t.Fatalf("log %q does not name 0008_self_host_plan.sql", buf.String())
	}
}
