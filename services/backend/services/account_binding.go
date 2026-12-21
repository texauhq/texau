package services

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"

	"gorm.io/gorm"

	"github.com/texauhq/texau-v3-workflows/services/backend/data"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	backenderr "github.com/texauhq/texau-v3-workflows/services/backend/errors"
)

// errAccountNotInWorkspace is returned for an accountId that is not a usable connection of
// the workspace. It is the same answer for a missing id and for another tenant's id, so a
// caller cannot probe which connection ids exist.
func errAccountNotInWorkspace() error {
	return backenderr.NewValidationError("The selected connection was not found in this workspace", nil)
}

// texauProvidersFor reports whether platform provider keys are enabled for a workspace.
// The instance flag applies to every workspace regardless of its plan.
func (s *service) texauProvidersFor(_ context.Context, workspaceID string) bool {
	return s.config != nil && s.config.Features.PlatformProvidersEnabled && workspaceID != ""
}

// errTexauAccountMissing is returned when a hosted run needs the TexAu account of a package and
// none is stored. Only TexAu can fix it, so the message does not ask for a key.
func errTexauAccountMissing(pkg *models.ActionPackage) error {
	return backenderr.NewDomainError(
		backenderr.CodeUnavailable,
		fmt.Sprintf("%s is not available right now. Contact TexAu support.", pkg.DisplayName),
		http.StatusServiceUnavailable,
		map[string]interface{}{"packageKey": pkg.PackageKey},
	)
}

// texauAccountFor returns the TexAu account of a TexAu-provided package, or the error to show
// when TexAu has no usable key for it. The worker resolves the account again at execution
// (engines.ResolveActionAccount).
func (s *service) texauAccountFor(ctx context.Context, pkg *models.ActionPackage, packageID string) (string, error) {
	fields := map[string]interface{}{"package_id": packageID, "package_key": pkg.PackageKey}
	if s.config.TexauWorkspaceID == "" {
		s.logger.WithFields(ctx, fields).Error("TexauWorkspaceID not configured; there is no TexAu account to use")
		return "", errTexauAccountMissing(pkg)
	}
	key, err := s.repo.GetTexauProviderApiKey(ctx, s.config.TexauWorkspaceID, packageID)
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return "", fmt.Errorf("failed to get the TexAu account for %s: %w", pkg.DisplayName, err)
	}
	if err != nil || key == nil || key.ID == "" {
		s.logger.WithFields(ctx, fields).Error("No active TexAu key stored for a TexAu-provided package")
		return "", errTexauAccountMissing(pkg)
	}
	return key.ID, nil
}

// runsOnTexauAccount reports whether hosted runs the package on TexAu's account.
func runsOnTexauAccount(pkg *models.ActionPackage) bool {
	return pkg != nil && (pkg.IsTexauProvided || pkg.PackageKey == richAPIPackageKey)
}

// refuseUnservableWaterfalls refuses a hosted run that executes a waterfall for which TexAu has no
// key, when no other provider of it can run. One provider that can run is enough, because the
// worker falls through to it. A waterfall that only lacks the customer's own connections is left
// to the worker.
func (s *service) refuseUnservableWaterfalls(ctx context.Context, table *models.TableInstance, plan runPlan) error {
	if !s.texauProvidersFor(ctx, table.WorkspaceID) {
		return nil
	}
	canRun := map[string]bool{} // by waterfall parent
	blocked := map[string]error{}
	var parents []string
	for i := range table.Columns {
		col := &table.Columns[i]
		if !isWaterfallProviderColumn(col) || (!plan.All && !slices.Contains(plan.Columns, col.ID)) {
			continue
		}
		parent := *col.ParentColumnID
		if canRun[parent] {
			continue
		}
		ok, err := s.waterfallProviderCanRun(ctx, table.WorkspaceID, col)
		if err != nil {
			if _, missing := backenderr.IsDomainError(err); !missing {
				s.logger.WithError(ctx, err).WithFields(map[string]interface{}{"column_id": col.ID}).
					Error("Failed to check whether a waterfall provider can run")
			}
			if blocked[parent] == nil {
				blocked[parent] = err
				parents = append(parents, parent)
			}
		}
		canRun[parent] = ok
	}
	for _, parent := range parents {
		if !canRun[parent] {
			return blocked[parent]
		}
	}
	return nil
}

// waterfallProviderCanRun reports whether the worker has an account to run the provider with. The
// error is errTexauAccountMissing when only TexAu's key is missing, or that of a failed lookup.
func (s *service) waterfallProviderCanRun(ctx context.Context, workspaceID string, col *models.TableColumn) (bool, error) {
	actionID := s.providerActionID(ctx, col)
	if actionID == "" {
		return true, nil // Not a provider that this check can judge.
	}
	action, err := s.repo.GetActionByID(ctx, actionID)
	if errors.Is(err, data.ErrActionNotFound) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("failed to get the action of a waterfall provider: %w", err)
	}
	if action == nil || action.PackageID == nil || *action.PackageID == "" {
		return true, nil
	}
	pkg, err := s.repo.GetPackageByID(ctx, *action.PackageID)
	if err != nil {
		return false, fmt.Errorf("failed to get the package of a waterfall provider: %w", err)
	}
	if runsOnTexauAccount(pkg) {
		_, err := s.texauAccountFor(ctx, pkg, *action.PackageID)
		return err == nil, err
	}
	if pkg != nil {
		if auth, err := s.parseJSONConfig(pkg.AuthConfig); err == nil && auth["type"] == "none" {
			return true, nil
		}
	}
	if col.AccountID != nil && *col.AccountID != "" {
		if usable, err := s.accountUsableInWorkspace(ctx, workspaceID, *col.AccountID); usable || err != nil {
			return usable, err
		}
	}
	connection, err := s.repo.GetWorkspaceIntegrationConnection(ctx, workspaceID, *action.PackageID)
	if err != nil {
		return false, fmt.Errorf("failed to check the connection of a waterfall provider: %w", err)
	}
	return connection != nil, nil
}

// accountUsableInWorkspace reports whether accountID is a connection the workspace may run
// with: a connection saved in that workspace, or, when platform providers are enabled, an
// active key of the platform workspace that is marked isTexauProvider and belongs to a
// package hosted runs on TexAu's account (runsOnTexauAccount; the workflow service refuses any other). A failed lookup is an
// error, not "no": callers replace or refuse an account that is not usable.
func (s *service) accountUsableInWorkspace(ctx context.Context, workspaceID, accountID string) (bool, error) {
	if workspaceID == "" || accountID == "" {
		return false, nil
	}
	key, err := s.repo.GetWorkspaceApiKeyByIDAndWorkspace(ctx, accountID, workspaceID)
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return false, fmt.Errorf("failed to check the connection: %w", err)
	}
	if err == nil && key != nil {
		return true, nil
	}
	platformWorkspaceID := s.config.TexauWorkspaceID
	if platformWorkspaceID == "" || !s.texauProvidersFor(ctx, workspaceID) {
		return false, nil
	}
	key, err = s.repo.GetWorkspaceApiKeyByIDAndWorkspace(ctx, accountID, platformWorkspaceID)
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return false, fmt.Errorf("failed to check the TexAu connection: %w", err)
	}
	if err != nil || key == nil || !key.IsActive || !key.IsTexauProvider {
		return false, nil
	}
	pkg := key.Package
	if pkg == nil {
		if pkg, err = s.repo.GetPackageByID(ctx, key.PackageID); err != nil {
			return false, fmt.Errorf("failed to get the package of the connection: %w", err)
		}
	}
	return runsOnTexauAccount(pkg), nil
}

// requireAccountInWorkspace validates a client-supplied accountId. A nil or empty id is
// accepted: the column then has no explicit connection.
func (s *service) requireAccountInWorkspace(ctx context.Context, workspaceID string, accountID *string) error {
	if accountID == nil || *accountID == "" {
		return nil
	}
	usable, err := s.accountUsableInWorkspace(ctx, workspaceID, *accountID)
	if err != nil {
		return err
	}
	if !usable {
		return errAccountNotInWorkspace()
	}
	return nil
}

// requireWaterfallAccountsInWorkspace validates the accountId of every action in a
// waterfall request against the workspace.
func (s *service) requireWaterfallAccountsInWorkspace(ctx context.Context, workspaceID string, sequences []requests.WaterfallActionSequence) error {
	for i := range sequences {
		if err := s.requireAccountInWorkspace(ctx, workspaceID, sequences[i].AccountID); err != nil {
			return err
		}
	}
	return nil
}
