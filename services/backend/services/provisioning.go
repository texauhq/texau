package services

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/texauhq/texau-v3-workflows/services/backend/data"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	backendErrors "github.com/texauhq/texau-v3-workflows/services/backend/errors"
)

// Sign-up has two stages, and both can be repeated. ensureUser makes the user row.
// ensureWorkspace makes the organization, workspace, owner membership and starter subscription
// in one transaction. If the second stage fails, sign-up still succeeds and the next /users/me
// runs it again (see repairMissingWorkspace).
//
// The onboarding lock is not re-entrant. Functions whose name ends in Locked run inside it and
// never take it. External service calls run outside the lock and transaction.

// Steps reported in the "Onboarding Step Failed" event.
const (
	onboardingStepCreateUser         = "create_user"
	onboardingStepEnsureWorkspace    = "ensure_workspace"
	onboardingStepRepairSubscription = "repair_subscription"
)

// emailableTimeout bounds the Emailable check, which is the only optional call in sign-up.
const emailableTimeout = 3 * time.Second

// provisionAttempts is how often the transaction runs when another sign-up takes the
// organization slug first.
const provisionAttempts = 3

// errOrganizationTaken means another request created the organization after we looked.
var errOrganizationTaken = errors.New("organization was created by another request")

// emailVerdict is Emailable's answer for an address. It is asked for at sign-up, and again while a
// user without a workspace has none (see askEmailableAgain). The free flag is then stored with the
// user, and everything the domain decides reads it from there.
type emailVerdict struct {
	disposable bool
	free       bool // a mailbox provider, so the domain says nothing about a company
}

// workspaceOptions changes how ensureWorkspace picks or creates the workspace.
type workspaceOptions struct {
	Name string  // empty: a default made from the user's first name
	Slug *string // nil: picked from the name
	// ForceOwn creates the user's own workspace even while an invite or a joinable workspace is
	// waiting. A membership in someone else's workspace does not count either.
	ForceOwn bool

	description *string
	settings    map[string]interface{}
}

// provisioned is what one ensureWorkspace call found or did.
type provisioned struct {
	workspace *models.Workspace // nil when the user still has to choose an invite or a workspace
	planTier  string
	created   bool // workspace was created here
	adopted   bool // the user's own workspace had no members and got its owner back
	grant     *starterGrant
}

// starterGrant is the follow-up to attaching a subscription. finishStarterGrant runs it after
// the transaction has committed and the lock is released.
type starterGrant struct {
}

// checkEmail asks Emailable about the address. It returns an error when there is no usable
// answer, so a missing flag is never read as "not free".
func (s *service) checkEmail(ctx context.Context, email string) (*emailVerdict, error) {
	ctx, cancel := context.WithTimeout(ctx, emailableTimeout)
	defer cancel()
	reqURL := fmt.Sprintf("https://api.emailable.com/v1/verify?email=%s&api_key=%s", url.QueryEscape(email), url.QueryEscape(s.config.EmailableAPIKey))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, reqURL, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to build emailable request: %w", withoutURL(err))
	}
	resp, err := s.adminHTTPClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("emailable request failed: %w", withoutURL(err))
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("emailable returned status %d", resp.StatusCode)
	}

	var result struct {
		Disposable *bool `json:"disposable"`
		Free       *bool `json:"free"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("failed to decode emailable response: %w", err)
	}
	if result.Disposable == nil || result.Free == nil {
		return nil, errors.New("emailable response has no verdict")
	}
	return &emailVerdict{disposable: *result.Disposable, free: *result.Free}, nil
}

// withoutURL drops the request URL from an HTTP error: it holds the address and the API key.
func withoutURL(err error) error {
	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		return urlErr.Err
	}
	return err
}

// AuthWithClerk signs a Clerk user in to TexAu, creating the account on the first call. Calling
// it again returns the same account.
func (s *service) AuthWithClerk(ctx context.Context, token string, firstName, lastName string) (map[string]interface{}, error) {
	clerkUserID, err := s.VerifyClerkToken(ctx, token)
	if err != nil {
		if errors.Is(err, errClerkKeysUnavailable) {
			return nil, unavailableError(err)
		}
		unauthorized := backendErrors.NewUnauthorizedError("Invalid or expired token")
		unauthorized.Cause = err
		return nil, unauthorized
	}

	user, err := s.clerkAccount(ctx, clerkUserID, firstName, lastName)
	if err == nil {
		var body map[string]interface{}
		if body, err = s.registerUser(ctx, user); err == nil {
			return body, nil
		}
	}
	err = temporaryError(err)
	s.reportOnboardingFailure(ctx, clerkUserID, onboardingStepCreateUser, err)
	return nil, err
}

// temporaryError keeps errors that already have a code and turns everything else into a 503,
// which tells the browser to try again.
func temporaryError(err error) error {
	if domainErr, ok := backendErrors.IsDomainError(err); ok {
		return domainErr
	}
	return unavailableError(err)
}

// unavailableError is the 503 SERVICE_UNAVAILABLE for a temporary failure.
func unavailableError(err error) error {
	unavailable := backendErrors.ServiceUnavailable()
	unavailable.Cause = err
	return unavailable
}

// clerkAccount returns the stored user for a Clerk ID, or a new unsaved one built from Clerk.
// Only a new user goes through the address checks, and keeps Emailable's answer.
func (s *service) clerkAccount(ctx context.Context, clerkUserID, firstName, lastName string) (*models.User, error) {
	existing, err := s.repo.GetUserByClerkID(ctx, clerkUserID)
	if err != nil || existing != nil {
		return existing, err
	}

	clerkUser, err := s.clerkClient.GetUser(ctx, clerkUserID)
	if err != nil {
		return nil, fmt.Errorf("failed to get clerk user: %w", err)
	}
	email, ok := clerkUser.VerifiedPrimaryEmail()
	if !ok {
		return nil, backendErrors.EmailNotVerified()
	}

	if clerkUser.FirstName != "" {
		firstName = clerkUser.FirstName
	}
	if clerkUser.LastName != "" {
		lastName = clerkUser.LastName
	}
	user := &models.User{
		Email:       email,
		ClerkUserID: clerkUserID,
		FirstName:   firstName,
		LastName:    lastName,
		Status:      "ACTIVE",
	}
	if s.config.EmailableAPIKey != "" {
		verdict, err := s.checkEmail(ctx, email)
		switch {
		case err != nil:
			s.logger.WithError(ctx, err).Warn("Failed to check the email address, continuing without a verdict")
		case verdict.disposable:
			return nil, backendErrors.DisposableEmail()
		default:
			user.SetEmailFree(verdict.free)
		}
	}
	return user, nil
}

// ensureUser returns the stored user for u.ClerkUserID, or stores u. An address that belongs to
// another Clerk ID is refused and never relinked.
func (s *service) ensureUser(ctx context.Context, u *models.User) (user *models.User, created bool, err error) {
	if user, err = s.userByClerkID(ctx, u.ClerkUserID); err != nil || user != nil {
		return user, false, err
	}
	holder, err := s.repo.GetUserByEmail(ctx, u.Email)
	if err != nil {
		return nil, false, fmt.Errorf("get user by email: %w", err)
	}
	if holder != nil && holder.ClerkUserID != u.ClerkUserID {
		return nil, false, backendErrors.EmailAlreadyRegistered()
	}

	u.Email = strings.ToLower(strings.TrimSpace(u.Email))
	createErr := s.repo.CreateUser(ctx, u)
	if createErr == nil {
		return u, true, nil
	}
	if !data.IsUniqueViolation(createErr) {
		return nil, false, fmt.Errorf("create user: %w", createErr)
	}
	// A parallel request stored the same Clerk ID, or someone else the same address.
	if user, err = s.userByClerkID(ctx, u.ClerkUserID); err != nil || user != nil {
		return user, false, err
	}
	return nil, false, backendErrors.EmailAlreadyRegistered()
}

// userByClerkID returns nil when there is no such user and ACCOUNT_INACTIVE when it may not sign in.
func (s *service) userByClerkID(ctx context.Context, clerkUserID string) (*models.User, error) {
	user, err := s.repo.GetUserByClerkID(ctx, clerkUserID)
	if err != nil {
		return nil, fmt.Errorf("get user by clerk id: %w", err)
	}
	if user != nil && (user.DeletedAt != nil || user.Status == "SUSPENDED") {
		return nil, backendErrors.AccountInactive()
	}
	return user, nil
}

// registerUser makes sure the user and their workspace exist and returns the sign-up response.
// AuthWithClerk and local sign-up both call it. For hosted users a failed workspace is logged
// and left to the next /users/me. Local sign-up reports it.
func (s *service) registerUser(ctx context.Context, u *models.User) (map[string]interface{}, error) {
	user, created, err := s.ensureUser(ctx, u)
	if err != nil {
		return nil, err
	}
	if created {
		user.Name = strings.TrimSpace(user.FirstName + " " + user.LastName)
		if err := s.TrackSignedUp(ctx, user.ID, user.Email, user.Name, user.FirstName, user.LastName); err != nil {
			s.logger.WithError(ctx, err).Warn("Failed to track Signed Up event")
		}
	}

	result, err := s.provisionWorkspace(ctx, user, workspaceOptions{})
	if err != nil {
		if s.unverifiedLocalEmail() {
			return nil, err
		}
		s.reportOnboardingFailure(ctx, user.ID, onboardingStepEnsureWorkspace, err)
	}
	return map[string]interface{}{
		"message": "User was registered successfully.",
		"data":    s.signupBody(ctx, user, result.workspace),
	}, nil
}

// signupBody is data in the POST /auth/clerk response. The two counts tell the browser whether
// the user has to choose a workspace. They are best effort: /users/me answers the same question.
func (s *service) signupBody(ctx context.Context, user *models.User, workspace *models.Workspace) map[string]interface{} {
	invites, err := s.GetPendingInvites(ctx, user.Email)
	if err != nil {
		s.logger.WithError(ctx, err).WithField("user_id", user.ID).Warn("Failed to list invites for the sign-up response")
	}
	body := map[string]interface{}{
		"id":                 user.ID,
		"firstName":          user.FirstName,
		"lastName":           user.LastName,
		"email":              user.Email,
		"pendingInvites":     len(invites),
		"joinableWorkspaces": 0,
	}
	if len(invites) > 0 {
		body["workspaces"] = invitedWorkspaces(invites)
	}
	if workspace != nil {
		body["workspaceId"] = workspace.ID
		body["orgId"] = workspace.OrgID
		return body
	}

	// Joining needs zero memberships, so colleagues' workspaces are only listed without one.
	joinable, err := s.joinableWorkspaces(ctx, user)
	if err != nil {
		s.logger.WithError(ctx, err).WithField("user_id", user.ID).Warn("Failed to list joinable workspaces for the sign-up response")
	}
	body["joinableWorkspaces"] = len(joinable)
	if len(invites) == 0 && len(joinable) > 0 {
		body["orgId"] = joinable[0].OrgID
		body["workspaces"] = joinable
	}
	return body
}

// invitedWorkspaces lists the workspaces behind the invites, each with its invite.
func invitedWorkspaces(invites []models.WorkspaceInvite) []map[string]interface{} {
	listed := make([]map[string]interface{}, 0, len(invites))
	for _, invite := range invites {
		name := ""
		if invite.Workspace != nil {
			name = invite.Workspace.Name
		}
		listed = append(listed, map[string]interface{}{
			"id":       invite.WorkspaceID,
			"name":     name,
			"inviteId": invite.ID,
			"role":     invite.Role,
		})
	}
	return listed
}

// workspacesWithPlan reports which workspaces have a subscription whose plan has entitlements.
// /users/me hides all others.
func (s *service) workspacesWithPlan(ctx context.Context, workspaceIDs []string) (map[string]bool, error) {
	subscriptions, err := s.repo.GetSubscriptionsByWorkspaceIDs(ctx, workspaceIDs)
	if err != nil {
		return nil, fmt.Errorf("get subscriptions: %w", err)
	}
	planIDs := make([]string, 0, len(subscriptions))
	for _, sub := range subscriptions {
		if sub != nil && sub.PlanId != nil {
			planIDs = append(planIDs, *sub.PlanId)
		}
	}
	entitlements, err := s.repo.GetPlanWorkspaceEntitlementsByPlanIDs(ctx, planIDs)
	if err != nil {
		return nil, fmt.Errorf("get plan entitlements: %w", err)
	}
	usable := make(map[string]bool, len(subscriptions))
	for id, sub := range subscriptions {
		usable[id] = sub != nil && sub.PlanId != nil && entitlements[*sub.PlanId] != nil
	}
	return usable, nil
}

// companyDomain returns the domain of the user's address when it can stand for a company. It is empty
// for a mail provider: one on our lists, or one that Emailable named.
func (s *service) companyDomain(ctx context.Context, user *models.User) string {
	if free, _ := user.EmailFree(); free {
		return ""
	}
	personal, domain := s.classifyEmailDomain(ctx, user.Email)
	if personal {
		return ""
	}
	return domain
}

// domainUnproven reports that only Emailable can tell whether the user's domain is a company, and
// that it has not answered yet. The domain then gives no access to an organization.
func (s *service) domainUnproven(user *models.User) bool {
	_, checked := user.EmailFree()
	return s.config != nil && s.config.EmailableAPIKey != "" && !checked
}

// askEmailableAgain is for a user whose sign-up got no answer from Emailable, or who signed up
// before the answer was stored. Without one, a colleague could never join the company workspace.
// No answer is not an error: the user then gets a workspace of their own.
func (s *service) askEmailableAgain(ctx context.Context, user *models.User) error {
	if s.unverifiedLocalEmail() || !s.domainUnproven(user) || s.companyDomain(ctx, user) == "" {
		return nil
	}
	verdict, err := s.checkEmail(ctx, user.Email)
	if err != nil || verdict.disposable {
		s.logger.WithError(ctx, err).WithField("user_id", user.ID).Warn("Still no usable answer about the email address")
		return nil
	}
	if err := s.repo.SetUserEmailFree(ctx, user.ID, user.Email, verdict.free); err != nil {
		return err
	}
	user.SetEmailFree(verdict.free)
	return nil
}

// joinableWorkspaces is the one rule for joining through the company domain: the workspaces of
// domainWorkspaces that have a free seat. Pending invites take a seat. The caller has checked that
// the user belongs to no workspace.
func (s *service) joinableWorkspaces(ctx context.Context, user *models.User) ([]models.Workspace, error) {
	workspaces, err := s.domainWorkspaces(ctx, user)
	if err != nil || len(workspaces) == 0 {
		return nil, err
	}
	withSeat, err := s.repo.GetWorkspaceIDsWithFreeSeat(ctx, workspaceIDs(workspaces))
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(workspaces, func(ws models.Workspace) bool {
		return !slices.Contains(withSeat, ws.ID)
	}), nil
}

// domainWorkspaces lists the workspaces of the company domain's organization that have a plan and
// are not read-only, without those the user created or was removed from: a removal sticks until
// somebody invites the user again.
func (s *service) domainWorkspaces(ctx context.Context, user *models.User) ([]models.Workspace, error) {
	if s.unverifiedLocalEmail() || s.domainUnproven(user) {
		return nil, nil
	}
	domain := s.companyDomain(ctx, user)
	if domain == "" {
		return nil, nil
	}
	org, err := s.organizationBySlug(ctx, domain)
	if err != nil || org == nil {
		return nil, err
	}
	workspaces, err := s.GetWorkspacesByOrganization(ctx, org.ID)
	if err != nil || len(workspaces) == 0 {
		return nil, err
	}
	removed, err := s.repo.GetRemovedWorkspaceIDs(ctx, user.ID)
	if err != nil {
		return nil, err
	}
	usable, err := s.workspacesWithPlan(ctx, workspaceIDs(workspaces))
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(workspaces, func(ws models.Workspace) bool {
		return !usable[ws.ID] || ws.IsReadOnly || ws.UserID == user.ID || slices.Contains(removed, ws.ID)
	}), nil
}

func workspaceIDs(workspaces []models.Workspace) []string {
	ids := make([]string, 0, len(workspaces))
	for _, ws := range workspaces {
		ids = append(ids, ws.ID)
	}
	return ids
}

// hasOpenChoice reports whether the user can accept an invite or join a colleague's workspace.
// Creating a workspace first would block the join, which needs zero memberships.
func (s *service) hasOpenChoice(ctx context.Context, user *models.User, opts workspaceOptions) (bool, error) {
	if opts.ForceOwn {
		return false, nil
	}
	invites, err := s.GetPendingInvites(ctx, user.Email)
	if err != nil || len(invites) > 0 {
		return len(invites) > 0, err
	}
	joinable, err := s.joinableWorkspaces(ctx, user)
	return len(joinable) > 0, err
}

// findWorkspace returns the oldest live workspace the user belongs to. Without one it returns
// the oldest workspace the user created that has no members, which is what an interrupted sign-up
// leaves behind. A workspace the user was removed from is never returned as orphan.
func (s *service) findWorkspace(ctx context.Context, userID string, forceOwn bool) (live, orphan *models.Workspace, err error) {
	workspaces, err := s.repo.GetAllWorkspacesByUserId(ctx, userID) // created or joined, newest first
	if err != nil {
		return nil, nil, fmt.Errorf("get user workspaces: %w", err)
	}
	for i := len(workspaces) - 1; i >= 0; i-- {
		workspace := &workspaces[i]
		if workspace.UserID != userID && !forceOwn {
			return workspace, nil, nil
		}
		member, err := s.repo.GetWorkspaceMember(ctx, workspace.ID, userID)
		if err != nil {
			return nil, nil, fmt.Errorf("get workspace member: %w", err)
		}
		if member != nil {
			if forceOwn && member.Role != models.WorkspaceRoleOwner {
				continue
			}
			return workspace, nil, nil
		}
		if orphan != nil || workspace.UserID != userID {
			continue
		}
		members, err := s.repo.GetWorkspaceMemberCount(ctx, workspace.ID)
		if err != nil {
			return nil, nil, fmt.Errorf("count workspace members: %w", err)
		}
		if members > 0 {
			continue
		}
		removed, err := s.repo.GetRemovedWorkspaceIDs(ctx, userID)
		if err != nil {
			return nil, nil, err
		}
		if !slices.Contains(removed, workspace.ID) {
			orphan = workspace
		}
	}
	return nil, orphan, nil
}

// ensureWorkspace gives the user a workspace if they have none. It returns an empty ID when an
// invite or a joinable workspace is waiting for the user's choice.
func (s *service) ensureWorkspace(ctx context.Context, user *models.User, opts workspaceOptions) (workspaceID string, created bool, err error) {
	result, err := s.provisionWorkspace(ctx, user, opts)
	if err != nil || result.workspace == nil {
		return "", false, err
	}
	return result.workspace.ID, result.created, nil
}

// provisionWorkspace is ensureWorkspace with the details. It first decides without the lock,
// so a user who needs nothing never waits for it.
func (s *service) provisionWorkspace(ctx context.Context, user *models.User, opts workspaceOptions) (provisioned, error) {
	live, orphan, err := s.findWorkspace(ctx, user.ID, opts.ForceOwn)
	if err != nil || live != nil {
		return provisioned{workspace: live}, err
	}
	if orphan == nil {
		if err := s.askEmailableAgain(ctx, user); err != nil {
			return provisioned{}, err
		}
		if waiting, err := s.hasOpenChoice(ctx, user, opts); err != nil || waiting {
			return provisioned{}, err
		}
	}

	var result provisioned
	if err := s.withWorkspaceOnboardingLock(ctx, user.ID, func(lockCtx context.Context) error {
		var err error
		result, err = s.ensureWorkspaceLocked(lockCtx, user, opts)
		return err
	}); err != nil {
		return provisioned{}, err
	}

	if result.created {
		if err := s.TrackWorkspaceCreated(ctx, user.ID, result.workspace.ID, result.workspace.Name, "signup", result.planTier); err != nil {
			s.logger.WithError(ctx, err).Warn("Failed to track Workspace Created event")
		}
		if err := s.TrackUserAddedToWorkspace(ctx, user.ID, result.workspace.ID, "signup", string(models.WorkspaceRoleOwner), 1); err != nil {
			s.logger.WithError(ctx, err).Warn("Failed to track User Added to Workspace event")
		}
	}
	if err := s.finishStarterGrant(ctx, result.grant); err != nil {
		// The workspace exists. The next /users/me finds it without a subscription and retries.
		s.reportOnboardingFailure(ctx, user.ID, onboardingStepRepairSubscription, err)
	}
	return result, nil
}

// ensureWorkspaceLocked does all writes in one transaction. The caller holds the onboarding lock
// and calls finishStarterGrant after releasing it. When another sign-up creates the same
// organization first, the whole transaction runs again and sees that organization.
func (s *service) ensureWorkspaceLocked(ctx context.Context, user *models.User, opts workspaceOptions) (provisioned, error) {
	for attempt := 1; ; attempt++ {
		var result provisioned
		err := s.repo.WithTransaction(ctx, func(txCtx context.Context) error {
			var err error
			result, err = s.provisionInTransaction(txCtx, user, opts)
			return err
		})
		if err == nil {
			return result, nil
		}
		if !errors.Is(err, errOrganizationTaken) || attempt == provisionAttempts {
			return provisioned{}, fmt.Errorf("provision workspace: %w", err)
		}
	}
}

func (s *service) provisionInTransaction(ctx context.Context, user *models.User, opts workspaceOptions) (provisioned, error) {
	live, orphan, err := s.findWorkspace(ctx, user.ID, opts.ForceOwn)
	if err != nil || live != nil {
		return provisioned{workspace: live}, err
	}

	// The organization is locked before any insert that references it. Locking it afterwards, in
	// attachStarterSubscriptionLocked, would deadlock with a parallel CreateWorkspace.
	result := provisioned{workspace: orphan, adopted: orphan != nil}
	if orphan != nil {
		if _, err := s.repo.GetOrganizationByIDForUpdate(ctx, orphan.OrgID); err != nil {
			return provisioned{}, err
		}
		if err := s.renameAdopted(ctx, orphan, opts); err != nil {
			return provisioned{}, err
		}
	} else {
		if waiting, err := s.hasOpenChoice(ctx, user, opts); err != nil || waiting {
			return provisioned{}, err
		}
		org, err := s.organizationFor(ctx, user)
		if err != nil {
			return provisioned{}, err
		}
		if _, err := s.repo.GetOrganizationByIDForUpdate(ctx, org.ID); err != nil {
			return provisioned{}, err
		}
		name := opts.Name
		if name == "" {
			name = defaultName(user, "'s Workspace", "My workspace")
		}
		result.workspace = &models.Workspace{
			Name: name, Slug: opts.Slug, Description: opts.description, Settings: opts.settings,
			OrgID: org.ID, UserID: user.ID, IsActive: true,
		}
		if err := s.repo.CreateWorkspace(ctx, result.workspace); err != nil {
			return provisioned{}, fmt.Errorf("create workspace: %w", err)
		}
		result.created, result.planTier = true, org.PlanTier
	}

	if err := s.repo.CreateWorkspaceMember(ctx, &models.WorkspaceMember{
		WorkspaceID: result.workspace.ID,
		UserID:      user.ID,
		Role:        models.WorkspaceRoleOwner,
	}); err != nil {
		return provisioned{}, fmt.Errorf("create workspace owner: %w", err)
	}

	result.grant, err = s.attachStarterSubscriptionLocked(ctx, result.workspace.ID, result.workspace.OrgID)
	if err != nil {
		if s.config.Features.BillingEnabled {
			return provisioned{}, err
		}
		// Self-host without the plan seed: keep the workspace, as before.
		s.logger.WithError(ctx, err).WithField("workspace_id", result.workspace.ID).Error("Failed to assign self-host plan; workspace created without a subscription")
	}
	return result, nil
}

// renameAdopted gives a workspace left over from an interrupted sign-up what the user asked for
// in "New workspace". Without a name nobody asked, and the workspace stays as it is.
func (s *service) renameAdopted(ctx context.Context, workspace *models.Workspace, opts workspaceOptions) error {
	if opts.Name == "" {
		return nil
	}
	updates := map[string]interface{}{"name": opts.Name}
	workspace.Name = opts.Name
	if opts.Slug != nil {
		updates["slug"] = *opts.Slug
		workspace.Slug = opts.Slug
	}
	if opts.description != nil {
		updates["description"] = *opts.description
		workspace.Description = opts.description
	}
	if opts.settings != nil {
		workspace.Settings = opts.settings
		updates["settings"] = workspace.Settings
	}
	return s.repo.UpdateWorkspace(ctx, workspace.ID, updates)
}

// organizationFor finds or creates the organization for a user's own workspace. A company
// address uses the organization of its domain only for the company's first workspace: when the
// user creates that organization, or owns it and it has no live workspace. In all other cases
// the organization is keyed by the address. That keeps colleagues' admin rights apart, and
// nobody can join the workspace through the domain. So an owner who was removed from the company
// workspace does not get their colleagues into the new one.
func (s *service) organizationFor(ctx context.Context, user *models.User) (*models.Organization, error) {
	if domain := s.companyDomain(ctx, user); domain != "" && !s.unverifiedLocalEmail() {
		org, err := s.organizationBySlug(ctx, domain)
		if err != nil {
			return nil, err
		}
		switch {
		case org != nil && org.UserID == user.ID:
			workspaces, err := s.repo.GetWorkspacesByOrganization(ctx, org.ID)
			if err != nil {
				return nil, fmt.Errorf("get workspaces of the domain organization: %w", err)
			}
			if len(workspaces) == 0 {
				return org, nil
			}
		case org == nil && !s.domainUnproven(user):
			return s.createOrganization(ctx, user, domain)
		}
	}

	org, err := s.organizationBySlug(ctx, user.Email)
	if err != nil || org != nil {
		return org, err
	}
	return s.createOrganization(ctx, user, user.Email)
}

// organizationBySlug looks for the slug as given, which is how old rows are stored, and then in
// lower case. It returns nil when there is none.
func (s *service) organizationBySlug(ctx context.Context, slug string) (*models.Organization, error) {
	slugs := []string{slug}
	if lower := strings.ToLower(slug); lower != slug {
		slugs = append(slugs, lower)
	}
	for _, candidate := range slugs {
		org, err := s.repo.GetOrganizationBySlug(ctx, candidate)
		if err != nil && err.Error() != "organization not found" {
			return nil, fmt.Errorf("get organization by slug: %w", err)
		}
		if err == nil && org != nil {
			return org, nil
		}
	}
	return nil, nil
}

func (s *service) createOrganization(ctx context.Context, user *models.User, slug string) (*models.Organization, error) {
	org := &models.Organization{
		Name:     defaultName(user, "'s org", "My organization"),
		Slug:     strings.ToLower(slug),
		UserID:   user.ID,
		PlanTier: "free",
		IsActive: true,
	}
	if err := s.repo.CreateOrganization(ctx, org); err != nil {
		if data.IsUniqueViolation(err) {
			return nil, errOrganizationTaken
		}
		return nil, fmt.Errorf("create organization: %w", err)
	}
	return org, nil
}

// defaultName is "<First name><suffix>", or nameless when the user gave no first name.
func defaultName(user *models.User, suffix, nameless string) string {
	if first := strings.TrimSpace(user.FirstName); first != "" {
		return first + suffix
	}
	return nameless
}

// attachStarterSubscription gives a workspace that has no subscription the one it should have
// got when it was created, and reports the repair. It does nothing when there is one already.
func (s *service) attachStarterSubscription(ctx context.Context, workspaceID, orgID string) error {
	workspace, err := s.workspaceByID(ctx, workspaceID)
	if err != nil {
		return err
	}
	lockKey := workspace.UserID
	if lockKey == "" { // the creator's account is gone
		lockKey = workspaceID
	}
	var grant *starterGrant
	if err := s.withWorkspaceOnboardingLock(ctx, lockKey, func(lockCtx context.Context) error {
		var err error
		grant, err = s.attachStarterSubscriptionLocked(lockCtx, workspaceID, orgID)
		return err
	}); err != nil {
		return err
	}
	if err := s.finishStarterGrant(ctx, grant); err != nil {
		return err
	}
	return nil
}

// attachStarterSubscriptionLocked sets up a new workspace plan under the onboarding lock.
func (s *service) attachStarterSubscriptionLocked(ctx context.Context, workspaceID, orgID string) (*starterGrant, error) {
	return nil, s.repo.WithTransaction(ctx, func(txCtx context.Context) error {
		_, err := s.ensureSelfHostSubscription(txCtx, workspaceID)
		return err
	})
}

// workspaceByID returns an error, never nil, when the workspace does not exist.
func (s *service) workspaceByID(ctx context.Context, workspaceID string) (*models.Workspace, error) {
	workspace, err := s.repo.GetWorkspaceByIDIncludingDeleted(ctx, workspaceID)
	if err != nil {
		return nil, fmt.Errorf("get workspace: %w", err)
	}
	if workspace == nil {
		return nil, fmt.Errorf("workspace %s not found", workspaceID)
	}
	return workspace, nil
}

// finishStarterGrant runs any follow-up work after the transaction commits.
func (s *service) finishStarterGrant(ctx context.Context, grant *starterGrant) error {
	return nil
}

// repairMissingWorkspace retries provisioning on /users/me for users without a live workspace.
func (s *service) repairMissingWorkspace(ctx context.Context, user *models.User) (*models.User, error) {
	if s.unverifiedLocalEmail() {
		if len(user.Members) > 0 {
			return user, nil
		}
	} else {
		for _, member := range user.Members {
			if member.Workspace != nil {
				return user, nil
			}
		}
	}

	result, err := s.provisionWorkspace(ctx, user, workspaceOptions{})
	if err != nil {
		s.reportOnboardingFailure(ctx, user.ID, onboardingStepEnsureWorkspace, err)
		return user, nil
	}
	if result.workspace == nil {
		return user, nil
	}
	if result.created || result.adopted {
		s.trackWorkspaceRepaired(ctx, user.ID, "workspace")
	}
	refreshed, err := s.repo.GetUserByIDWithWorkspaces(ctx, user.ID)
	if err != nil || refreshed == nil {
		s.logger.WithError(ctx, err).WithField("user_id", user.ID).Warn("Failed to reload user after workspace repair")
		return user, nil
	}
	return refreshed, nil
}

// repairMissingSubscriptions runs on /users/me and attaches a subscription to every live
// workspace the user owns that has none. Such a workspace is hidden from the user otherwise.
// It returns the subscriptions to use. Self-hosted installs are left as they are.
func (s *service) repairMissingSubscriptions(ctx context.Context, user *models.User, subscriptions map[string]*models.Subscription) map[string]*models.Subscription {
	if s.unverifiedLocalEmail() {
		return subscriptions
	}
	repaired := make([]string, 0)
	for _, member := range user.Members {
		if member.Workspace == nil || member.Role != models.WorkspaceRoleOwner || subscriptions[member.Workspace.ID] != nil {
			continue
		}
		if err := s.attachStarterSubscription(ctx, member.Workspace.ID, member.Workspace.OrgID); err != nil {
			s.reportOnboardingFailure(ctx, user.ID, onboardingStepRepairSubscription, err)
			if isOnboardingLockBusy(err) {
				break // the other workspaces use the same lock
			}
			continue
		}
		repaired = append(repaired, member.Workspace.ID)
	}
	if len(repaired) == 0 {
		return subscriptions
	}
	added, err := s.repo.GetSubscriptionsByWorkspaceIDs(ctx, repaired)
	if err != nil {
		s.logger.WithError(ctx, err).WithField("user_id", user.ID).Warn("Failed to load repaired subscriptions")
		return subscriptions
	}
	for id, sub := range added {
		subscriptions[id] = sub
	}
	return subscriptions
}

func (s *service) trackWorkspaceRepaired(ctx context.Context, userID, repair string) {
	s.logger.WithFields(ctx, map[string]interface{}{"user_id": userID, "repair": repair}).Info("Workspace repaired")
	if err := s.TrackWorkspaceRepaired(ctx, userID, repair); err != nil {
		s.logger.WithError(ctx, err).Warn("Failed to track Workspace Repaired event")
	}
}

// isOnboardingLockBusy reports that the onboarding lock could not be taken in time.
func isOnboardingLockBusy(err error) bool {
	if errors.Is(err, data.ErrTableLockTimeout) || errors.Is(err, data.ErrTableLockUnavailable) {
		return true
	}
	domainErr, ok := backendErrors.IsDomainError(err)
	return ok && domainErr.StatusCode == http.StatusServiceUnavailable
}

// reportOnboardingFailure logs a failed step and sends the analytics event. Neither contains the
// email address. distinctID is the user ID, or the Clerk ID before the user exists.
func (s *service) reportOnboardingFailure(ctx context.Context, distinctID, step string, err error) {
	code := string(backendErrors.Transform(err).Code)
	if isOnboardingLockBusy(err) {
		code = string(backendErrors.CodeUnavailable)
	}
	s.logger.WithError(ctx, err).WithFields(map[string]interface{}{
		"user_id":    distinctID,
		"step":       step,
		"error_code": code,
	}).Error("Onboarding step failed")
	if trackErr := s.TrackOnboardingStepFailed(ctx, distinctID, step, code); trackErr != nil {
		s.logger.WithError(ctx, trackErr).Warn("Failed to track Onboarding Step Failed event")
	}
}
