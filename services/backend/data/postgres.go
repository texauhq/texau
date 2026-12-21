package data

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/sirupsen/logrus"
	observability_tracing "github.com/texauhq/texau-v3-workflows/pkg/observability/tracing"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	// Cache TTL for action/package data (1 hour, same as workflow service)
	defaultCacheTTL = 1 * time.Hour
)

// postgresRepositoryManager implements RepositoryManager
type postgresRepositoryManager struct {
	db          *gorm.DB
	logger      *clients.Logger
	redisClient clients.RedisClient
}

// NewPostgresRepositoryManager creates a new PostgreSQL repository manager
func NewPostgresRepositoryManager(db *gorm.DB, logger *clients.Logger, redisClient clients.RedisClient, tracingClient observability_tracing.Client) RepositoryManager {
	// Register GORM tracing callbacks for automatic database operation tracing
	RegisterTracingCallbacks(db, tracingClient, logger)

	return &postgresRepositoryManager{
		db:          db,
		logger:      logger,
		redisClient: redisClient,
	}
}

// ==================== TRANSACTION SUPPORT ====================

// txContextKey is the key used to store transaction in context
type txContextKey struct{}

// WithTransaction executes a function within a database transaction.
// If ctx already carries an active transaction, fn runs inside a savepoint on that transaction
// so outer uncommitted writes remain visible.
func (m *postgresRepositoryManager) WithTransaction(ctx context.Context, fn func(txCtx context.Context) error) error {
	if existingTx, ok := ctx.Value(txContextKey{}).(*gorm.DB); ok && existingTx != nil {
		return existingTx.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			txCtx := context.WithValue(ctx, txContextKey{}, tx)
			return fn(txCtx)
		})
	}
	return m.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// Store transaction in context so other methods can use it
		txCtx := context.WithValue(ctx, txContextKey{}, tx)
		return fn(txCtx)
	})
}

// DB exposes the underlying *gorm.DB for service-level repositories (e.g., PostgresCRMSyncRepository).
func (m *postgresRepositoryManager) DB() *gorm.DB {
	return m.db
}

// getDB returns the transaction from context if available, otherwise returns the default db
func (m *postgresRepositoryManager) getDB(ctx context.Context) *gorm.DB {
	if tx, ok := ctx.Value(txContextKey{}).(*gorm.DB); ok {
		return tx.WithContext(ctx)
	}
	return m.db.WithContext(ctx)
}

// IsUniqueViolation reports whether err is a Postgres unique violation (SQLSTATE 23505).
func IsUniqueViolation(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, "23505") || strings.Contains(msg, "duplicate key")
}

func (m *postgresRepositoryManager) hasActiveTx(ctx context.Context) bool {
	tx, ok := ctx.Value(txContextKey{}).(*gorm.DB)
	return ok && tx != nil
}

// ==================== HEALTH CHECK ====================
func (m *postgresRepositoryManager) Ping(ctx context.Context) error {
	sqlDB, err := m.db.DB()
	if err != nil {
		return fmt.Errorf("failed to get sql.DB: %w", err)
	}
	return sqlDB.PingContext(ctx)
}

// SearchTableCells efficiently searches all cell values in a table and returns matching row IDs
func (m *postgresRepositoryManager) SearchTableCells(ctx context.Context, tableID string, workspaceID string, searchQuery string) ([]string, error) {
	if searchQuery == "" || tableID == "" {
		return nil, nil
	}

	// Use ILIKE for case-insensitive search across all value columns
	// Add wildcards for pattern matching
	searchPattern := "%" + searchQuery + "%"

	var rowIDs []string
	query := m.getDB(ctx).Table("\"CellData\" cd").
		Select("DISTINCT cd.\"rowId\"").
		Joins("INNER JOIN \"TableRow\" tr ON tr.id = cd.\"rowId\" AND tr.\"deletedAt\" IS NULL").
		Joins("INNER JOIN \"TableInstance\" ti ON tr.\"tableInstanceId\" = ti.id AND ti.\"deletedAt\" IS NULL").
		Where("tr.\"tableInstanceId\" = ?", tableID)

	if workspaceID != "" {
		query = query.Where("ti.\"workspaceId\" = ?", workspaceID)
	}

	err := query.Where(`(
			cd."valueText" ILIKE ? OR
			CAST(cd."valueNumber" AS TEXT) ILIKE ? OR
			CAST(cd."valueBoolean" AS TEXT) ILIKE ? OR
			CAST(cd."valueJson" AS TEXT) ILIKE ?
		)`, searchPattern, searchPattern, searchPattern, searchPattern).
		Pluck("cd.\"rowId\"", &rowIDs).Error

	if err != nil {
		m.logger.WithError(ctx, err).WithFields(map[string]interface{}{
			"table_id":     tableID,
			"workspace_id": workspaceID,
			"search_query": searchQuery,
		}).Error("Failed to search table cells")
		return nil, fmt.Errorf("failed to search table cells: %w", err)
	}

	return rowIDs, nil
}

// ==================== USER OPERATIONS ====================

func (m *postgresRepositoryManager) GetUserByID(ctx context.Context, id string) (*models.User, error) {
	if id == "" {
		return nil, fmt.Errorf("user ID cannot be empty")
	}
	var user models.User
	if err := m.getDB(ctx).Where("id = ?", id).First(&user).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to get user by ID")
		return nil, fmt.Errorf("failed to get user by ID: %w", err)
	}
	return &user, nil
}

func (m *postgresRepositoryManager) GetUserByIDWithWorkspaces(ctx context.Context, id string) (*models.User, error) {
	if id == "" {
		return nil, fmt.Errorf("user ID cannot be empty")
	}
	var user models.User
	if err := m.getDB(ctx).
		Preload("Members", func(db *gorm.DB) *gorm.DB {
			return db.Where("\"deletedAt\" IS NULL")
		}).
		Preload("Members.Workspace", func(db *gorm.DB) *gorm.DB {
			return db.Where("\"deletedAt\" IS NULL")
		}).
		Where("id = ?", id).
		First(&user).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, fmt.Errorf("user not found")
		}
		m.logger.WithError(ctx, err).Error("Failed to get user by ID with workspaces")
		return nil, fmt.Errorf("failed to get user by ID: %w", err)
	}
	return &user, nil
}

func (m *postgresRepositoryManager) UpdateUser(ctx context.Context, userID string, firstName string, lastName string, isOnboarded bool, onboardingAnswers map[string]interface{}) error {
	updates := map[string]interface{}{
		"firstName":   firstName,
		"lastName":    lastName,
		"isOnboarded": isOnboarded,
	}
	if onboardingAnswers != nil {
		updates["onboardingAnswers"] = onboardingAnswers
	}
	if err := m.getDB(ctx).Model(&models.User{}).Where("id = ?", userID).Updates(updates).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to update user")
		return fmt.Errorf("failed to update user: %w", err)
	}
	return nil
}

// SetUserPassword stores a new bcrypt hash for the user.
func (m *postgresRepositoryManager) SetUserPassword(ctx context.Context, userID string, hash string) error {
	if err := m.db.WithContext(ctx).Model(&models.User{}).Where("id = ?", userID).Update("password", hash).Error; err != nil {
		return fmt.Errorf("failed to set password: %w", err)
	}
	return nil
}

// MarkUserEmailVerified sets emailVerifiedAt.
func (m *postgresRepositoryManager) MarkUserEmailVerified(ctx context.Context, userID string, at time.Time) error {
	if err := m.db.WithContext(ctx).Model(&models.User{}).Where("id = ?", userID).Update("emailVerifiedAt", at).Error; err != nil {
		return fmt.Errorf("failed to mark email verified: %w", err)
	}
	return nil
}

// ErrUserEmailTaken is returned by UpdateUserEmail when another user row already has the email.
var ErrUserEmailTaken = errors.New("email already in use")

// UpdateUserEmail sets the user's email and emailVerifiedAt. A nil verifiedAt clears it. It also
// drops what Emailable said about the old address.
func (m *postgresRepositoryManager) UpdateUserEmail(ctx context.Context, userID string, email string, verifiedAt *time.Time) error {
	changed, err := updateUserEmail(m.db.WithContext(ctx).Model(&models.User{}).Where("id = ?", userID), email, verifiedAt)
	if err == nil && !changed {
		return fmt.Errorf("failed to update user email: user %s not found", userID)
	}
	return err
}

// UpdateUserEmailFromClerk is UpdateUserEmail for a Clerk user.updated event stamped eventAt. It
// leaves a deleted user alone, and it drops an event older than the last one ApplyClerkBan
// recorded (clerkBanEventAt), so a late or retried delivery cannot bring an old address back. A
// zero eventAt skips the ordering check. A skipped write is not an error.
func (m *postgresRepositoryManager) UpdateUserEmailFromClerk(ctx context.Context, userID string, email string, verifiedAt time.Time, eventAt time.Time) error {
	q := m.db.WithContext(ctx).Model(&models.User{}).Where(`id = ? AND "deletedAt" IS NULL`, userID)
	if !eventAt.IsZero() {
		q = q.Where(`("clerkBanEventAt" IS NULL OR "clerkBanEventAt" <= ?)`, eventAt.UTC())
	}
	_, err := updateUserEmail(q, email, &verifiedAt)
	return err
}

// updateUserEmail runs the email update on the rows q selects and reports whether a row changed.
func updateUserEmail(q *gorm.DB, email string, verifiedAt *time.Time) (bool, error) {
	result := q.Updates(map[string]interface{}{
		"email":           email,
		"emailVerifiedAt": verifiedAt,
		// "-" fails on a number or a string, which old rows can hold.
		"settings": gorm.Expr("CASE WHEN jsonb_typeof(settings) = 'object' THEN settings - ?::text ELSE settings END", models.UserSettingEmailFree),
	})
	if result.Error != nil {
		msg := result.Error.Error()
		if strings.Contains(msg, "23505") || strings.Contains(msg, "duplicate key") {
			return false, ErrUserEmailTaken
		}
		return false, fmt.Errorf("failed to update user email: %w", result.Error)
	}
	return result.RowsAffected > 0, nil
}

// SetUserEmailFree stores what Emailable said about email, unless the user has another address by
// now. Settings that are not an object are replaced.
func (m *postgresRepositoryManager) SetUserEmailFree(ctx context.Context, userID, email string, free bool) error {
	err := m.getDB(ctx).Model(&models.User{}).Where("id = ? AND email = ?", userID, email).Update("settings", gorm.Expr(
		"CASE WHEN jsonb_typeof(settings) = 'object' THEN settings ELSE '{}'::jsonb END || jsonb_build_object(?::text, ?::boolean)",
		models.UserSettingEmailFree, free)).Error
	if err != nil {
		return fmt.Errorf("failed to store the email check: %w", err)
	}
	return nil
}

// emailSpellings returns the address as given and in the trimmed lower-case form that new rows
// use. Matching both with IN keeps the index on email usable.
func emailSpellings(email string) []string {
	return []string{email, strings.ToLower(strings.TrimSpace(email))}
}

// GetUserByEmail matches the address as given or in lower case. If two rows match, the exact
// spelling wins.
func (m *postgresRepositoryManager) GetUserByEmail(ctx context.Context, email string) (*models.User, error) {
	var user models.User
	if err := m.getDB(ctx).
		Where("email IN ?", emailSpellings(email)).
		Order(clause.OrderBy{Expression: clause.Expr{SQL: "(email = ?) DESC", Vars: []interface{}{email}}}).
		Take(&user).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		m.logger.WithError(ctx, err).Error("Failed to get user by email")
		return nil, fmt.Errorf("failed to get user by email: %w", err)
	}
	return &user, nil
}

func (m *postgresRepositoryManager) GetUserByClerkID(ctx context.Context, clerkUserID string) (*models.User, error) {
	var user models.User
	if err := m.getDB(ctx).Where("\"clerkUserId\" = ?", clerkUserID).First(&user).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		m.logger.WithError(ctx, err).Error("Failed to get user by Clerk ID")
		return nil, fmt.Errorf("failed to get user by clerk ID: %w", err)
	}
	return &user, nil
}

func (m *postgresRepositoryManager) CreateUser(ctx context.Context, user *models.User) error {
	if err := m.getDB(ctx).Create(user).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to create user")
		return fmt.Errorf("failed to create user: %w", err)
	}
	return nil
}

func (m *postgresRepositoryManager) UpdateUserLastLogin(ctx context.Context, clerkUserID string) error {
	now := time.Now()
	if err := m.db.WithContext(ctx).Model(&models.User{}).Where("\"clerkUserId\" = ?", clerkUserID).Update("lastLoginAt", now).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to update user last login")
		return fmt.Errorf("failed to update user last login: %w", err)
	}
	return nil
}

func (m *postgresRepositoryManager) UpdateUserByClerkID(ctx context.Context, clerkUserID string, firstName string, lastName string) error {
	updates := map[string]interface{}{
		"firstName": firstName,
		"lastName":  lastName,
	}
	if err := m.db.WithContext(ctx).Model(&models.User{}).Where("\"clerkUserId\" = ?", clerkUserID).Updates(updates).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to update user by clerk ID")
		return fmt.Errorf("failed to update user by clerk ID: %w", err)
	}
	return nil
}

// ClerkBanSuspensionReason marks a suspension made by mirroring a Clerk ban.
const ClerkBanSuspensionReason = "clerk_ban"

// ApplyClerkBan runs one UPDATE. The WHERE clause drops an event that is not newer than the
// last one applied (clerkBanEventAt), so retried and late deliveries cannot reorder bans. Every
// newer event advances clerkBanEventAt, even when it changes nothing else. The CASE branches
// read the row as it was before the UPDATE.
func (m *postgresRepositoryManager) ApplyClerkBan(ctx context.Context, clerkUserID string, banned bool, eventAt time.Time) error {
	var sql string
	if banned {
		sql = `UPDATE "User" SET
			"statusBeforeSuspension" = CASE WHEN status <> 'SUSPENDED' THEN status ELSE "statusBeforeSuspension" END,
			"suspendedReason" = CASE WHEN status <> 'SUSPENDED' THEN @reason ELSE "suspendedReason" END,
			status = 'SUSPENDED',
			"clerkBanEventAt" = @at
			WHERE "clerkUserId" = @id AND ("clerkBanEventAt" IS NULL OR "clerkBanEventAt" < @at)`
	} else {
		sql = `UPDATE "User" SET
			status = CASE WHEN status = 'SUSPENDED' AND "suspendedReason" = @reason AND "deletedAt" IS NULL
				THEN COALESCE("statusBeforeSuspension", 'ACTIVE') ELSE status END,
			"statusBeforeSuspension" = CASE WHEN status = 'SUSPENDED' AND "suspendedReason" = @reason AND "deletedAt" IS NULL
				THEN NULL ELSE "statusBeforeSuspension" END,
			"suspendedReason" = CASE WHEN status = 'SUSPENDED' AND "suspendedReason" = @reason AND "deletedAt" IS NULL
				THEN NULL ELSE "suspendedReason" END,
			"clerkBanEventAt" = @at
			WHERE "clerkUserId" = @id AND ("clerkBanEventAt" IS NULL OR "clerkBanEventAt" < @at)`
	}
	err := m.getDB(ctx).Exec(sql, map[string]interface{}{"reason": ClerkBanSuspensionReason, "at": eventAt.UTC(), "id": clerkUserID}).Error
	if err != nil {
		return fmt.Errorf("failed to apply clerk ban: %w", err)
	}
	return nil
}

func (m *postgresRepositoryManager) GetPendingInvitesByEmail(ctx context.Context, email string) ([]models.WorkspaceInvite, error) {
	var invites []models.WorkspaceInvite
	if err := m.getDB(ctx).
		Preload("Workspace").
		Where("email IN ? AND \"acceptedAt\" IS NULL AND \"deletedAt\" IS NULL AND \"expiresAt\" > NOW()", emailSpellings(email)).
		Find(&invites).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to get pending invites")
		return nil, fmt.Errorf("failed to get pending invites: %w", err)
	}

	return invites, nil
}

// ==================== JOB QUEUE OPERATIONS ====================

func (m *postgresRepositoryManager) CreateJobQueue(ctx context.Context, job *models.JobQueue) error {
	err := m.WithTransaction(ctx, func(txCtx context.Context) error {
		var table models.TableInstance
		if err := m.getDB(txCtx).Clauses(clause.Locking{Strength: "UPDATE"}).
			Select("id").First(&table, "id = ?", job.TableInstanceID).Error; err != nil {
			return fmt.Errorf("cannot enqueue job for unavailable table: %w", err)
		}
		return m.getDB(txCtx).Create(job).Error
	})
	if err != nil {
		m.logger.WithError(ctx, err).Error("Failed to create job queue entry")
		return fmt.Errorf("failed to create job: %w", err)
	}
	return nil
}

func (m *postgresRepositoryManager) GetJobByID(ctx context.Context, jobID string) (*models.JobQueue, error) {
	var job models.JobQueue
	if err := m.db.WithContext(ctx).Where("id = ?", jobID).First(&job).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, fmt.Errorf("job not found")
		}
		m.logger.WithError(ctx, err).Error("Failed to get job by ID")
		return nil, fmt.Errorf("failed to get job by ID: %w", err)
	}
	return &job, nil
}

func (m *postgresRepositoryManager) GetJobQueueByScheduledJobID(ctx context.Context, scheduledJobID string, page int, limit int) ([]models.JobQueue, int, error) {
	var jobs []models.JobQueue
	var total int64

	offset := (page - 1) * limit

	// Count total matching jobs
	if err := m.db.WithContext(ctx).
		Model(&models.JobQueue{}).
		Where("\"scheduledJobId\" = ?", scheduledJobID).
		Count(&total).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to count job queue entries by scheduled job ID")
		return nil, 0, fmt.Errorf("failed to count jobs: %w", err)
	}

	// Fetch paginated jobs ordered by creation time (newest first)
	if err := m.db.WithContext(ctx).
		Where("\"scheduledJobId\" = ?", scheduledJobID).
		Order("\"createdAt\" DESC").
		Offset(offset).
		Limit(limit).
		Find(&jobs).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to get job queue entries by scheduled job ID")
		return nil, 0, fmt.Errorf("failed to get jobs: %w", err)
	}

	return jobs, int(total), nil
}

func (m *postgresRepositoryManager) GetJobsByTableInstanceID(ctx context.Context, tableInstanceID string, statuses []string) ([]models.JobQueue, error) {
	var jobs []models.JobQueue

	query := m.db.WithContext(ctx).Where("\"tableInstanceId\" = ?", tableInstanceID)

	if len(statuses) > 0 {
		query = query.Where("status IN ?", statuses)
	}

	if err := query.Find(&jobs).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to get jobs by table instance ID")
		return nil, fmt.Errorf("failed to get jobs: %w", err)
	}

	return jobs, nil
}

// BulkUpdateJobStatus ends the given jobs that are still queued or running; a job that already
// ended (completed, failed, cancelled) keeps its status.
func (m *postgresRepositoryManager) BulkUpdateJobStatus(ctx context.Context, jobIDs []string, status string) error {
	if len(jobIDs) == 0 {
		return nil
	}

	if err := m.db.WithContext(ctx).
		Model(&models.JobQueue{}).
		Where("id IN ? AND status IN ?", jobIDs, []string{"queued", "running"}).
		Update("status", status).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to bulk update job status")
		return fmt.Errorf("failed to bulk update job status: %w", err)
	}
	return nil
}

// ==================== ONBOARDING OPERATIONS ====================

func (m *postgresRepositoryManager) GetUserOnboardingAnswers(ctx context.Context, userID string) ([]models.UserOnboardingAnswer, error) {
	var answers []models.UserOnboardingAnswer
	if err := m.db.WithContext(ctx).
		Where("\"userId\" = ?", userID).
		Order("\"createdAt\" ASC").
		Find(&answers).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to get user onboarding answers")
		return nil, fmt.Errorf("failed to get user onboarding answers: %w", err)
	}
	return answers, nil
}

func (m *postgresRepositoryManager) UpsertOnboardingAnswer(ctx context.Context, answer *models.UserOnboardingAnswer) error {
	// Check if answer exists
	var existing models.UserOnboardingAnswer
	err := m.db.WithContext(ctx).
		Where("\"userId\" = ? AND \"questionId\" = ?", answer.UserID, answer.QuestionID).
		First(&existing).Error

	if err == nil {
		// Update existing answer
		answer.ID = existing.ID
		answer.CreatedAt = existing.CreatedAt
		if err := m.db.WithContext(ctx).Save(answer).Error; err != nil {
			m.logger.WithError(ctx, err).Error("Failed to update onboarding answer")
			return fmt.Errorf("failed to update onboarding answer: %w", err)
		}
	} else {
		// Create new answer
		if err := m.db.WithContext(ctx).Create(answer).Error; err != nil {
			m.logger.WithError(ctx, err).Error("Failed to create onboarding answer")
			return fmt.Errorf("failed to create onboarding answer: %w", err)
		}
	}

	return nil
}

// (Action registry and package repo methods moved to action_registry_repo.go and action_package_repo.go)

// ==================== TEMPLATE OPERATIONS ====================

// GetTemplates retrieves templates with filtering, pagination, and sorting
func (m *postgresRepositoryManager) GetTemplates(ctx context.Context, filters map[string]interface{}, limit int, offset int, sortBy string, sortOrder string, selectFields ...string) ([]models.TableTemplate, int, error) {
	var templates []models.TableTemplate
	var total int64

	// Build base query
	query := m.db.WithContext(ctx).Model(&models.TableTemplate{})

	// Apply field selection if specified (for minimal responses)
	if len(selectFields) > 0 {
		query = query.Select(selectFields)
	}

	// Always filter by isPublic = true
	query = query.Where("\"isActive\" = ?", true)
	query = query.Where("\"isDeleted\" = ?", false)

	// Apply filters
	if search, ok := filters["search"].(string); ok && search != "" {
		searchLower := strings.ToLower(strings.TrimSpace(search))
		if searchLower != "" {
			searchPattern := "%" + searchLower + "%"
			escapedSearch := regexp.QuoteMeta(searchLower)

			// Handle singular/plural forms
			var regexPattern string
			if strings.HasSuffix(searchLower, "s") && len(searchLower) > 1 {
				singular := strings.TrimSuffix(searchLower, "s")
				escapedSingular := regexp.QuoteMeta(singular)
				regexPattern = fmt.Sprintf("\\m(%s|%ss?)\\M", escapedSingular, escapedSingular)
			} else {
				regexPattern = fmt.Sprintf("\\m(%s|%ss?)\\M", escapedSearch, escapedSearch)
			}

			// Fuzzy search for queries with 3+ characters
			if len(searchLower) >= 3 {
				query = query.Where(
					"LOWER(\"templateKey\") ILIKE ? OR LOWER(\"templateName\") ILIKE ? OR LOWER(description) ILIKE ? OR "+
						"LOWER(\"templateKey\") ~* ? OR LOWER(\"templateName\") ~* ? OR LOWER(description) ~* ? OR "+
						"word_similarity(?, LOWER(\"templateKey\")) > 0.3 OR word_similarity(?, LOWER(\"templateName\")) > 0.3 OR word_similarity(?, LOWER(description)) > 0.3 OR "+
						"similarity(LOWER(\"templateKey\"), ?) > 0.3 OR similarity(LOWER(\"templateName\"), ?) > 0.3 OR similarity(LOWER(description), ?) > 0.3",
					searchPattern, searchPattern, searchPattern,
					regexPattern, regexPattern, regexPattern,
					searchLower, searchLower, searchLower,
					searchLower, searchLower, searchLower,
				)
			} else {
				// For short queries, use only exact and regex matching
				query = query.Where(
					"LOWER(\"templateKey\") ILIKE ? OR LOWER(\"templateName\") ILIKE ? OR LOWER(description) ILIKE ? OR "+
						"LOWER(\"templateKey\") ~* ? OR LOWER(\"templateName\") ~* ? OR LOWER(description) ~* ?",
					searchPattern, searchPattern, searchPattern,
					regexPattern, regexPattern, regexPattern,
				)
			}
		}
	}

	if tags, ok := filters["tags"].([]string); ok && len(tags) > 0 {
		query = query.Where("tags && ?", tags)
	}

	if category, ok := filters["category"].(string); ok && category != "" {
		query = query.Where("category = ?", category)
	}

	if orgID, ok := filters["organizationId"].(string); ok && orgID != "" {
		query = query.Where("\"organizationId\" = ?", orgID)
	}

	if workspaceID, ok := filters["workspaceId"].(string); ok && workspaceID != "" {
		query = query.Where("\"workspaceId\" = ?", workspaceID)
	}

	if isSystemTemplate, ok := filters["isSystemTemplate"].(bool); ok {
		query = query.Where("\"isSystemTemplate\" = ?", isSystemTemplate)
	}

	if isPublic, ok := filters["isPublic"].(bool); ok {
		query = query.Where("\"isPublic\" = ?", isPublic)
	}

	if isFeatured, ok := filters["isFeatured"].(bool); ok {
		query = query.Where("\"isFeatured\" = ?", isFeatured)
	}

	// Filter by favorite IDs
	if favoriteIDs, ok := filters["favoriteIds"].([]string); ok && len(favoriteIDs) > 0 {
		query = query.Where("id IN ?", favoriteIDs)
	}

	// Fuzzy search on targetPersona JSONB field for role
	if role, ok := filters["role"].(string); ok && role != "" {
		rolePattern := "%" + role + "%"
		// Search in targetPersona.roles array - use jsonb_array_elements_text for array search with ILIKE
		query = query.Where(
			`EXISTS (SELECT 1 FROM jsonb_array_elements_text("targetPersona"->'roles') AS r WHERE r ILIKE ?)`,
			rolePattern,
		)
	}

	// Fuzzy search on targetPersona JSONB field for goal
	// Accepts an array of goal strings and matches if ANY goal matches (OR logic)
	if goals, ok := filters["goal"].([]string); ok && len(goals) > 0 {
		var conditions []string
		var args []interface{}
		for _, goal := range goals {
			goal = strings.TrimSpace(goal)
			if goal != "" {
				conditions = append(conditions, `"targetPersona"->>'goals' ILIKE ?`)
				args = append(args, "%"+goal+"%")
			}
		}
		if len(conditions) > 0 {
			query = query.Where("("+strings.Join(conditions, " OR ")+")", args...)
		}
	}

	// Count total matching records
	if err := query.Count(&total).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to count templates")
		return nil, 0, fmt.Errorf("failed to count templates: %w", err)
	}

	// Apply sorting
	// If search is present (and 3+ chars), prioritize results by relevance
	if search, ok := filters["search"].(string); ok && search != "" {
		searchLower := strings.ToLower(strings.TrimSpace(search))
		if searchLower != "" && len(searchLower) >= 3 {
			// Sort by relevance: use GREATEST across templateKey, templateName, and description
			query = query.Order(gorm.Expr(
				"GREATEST("+
					"word_similarity(?, LOWER(\"templateKey\")), word_similarity(?, LOWER(\"templateName\")), word_similarity(?, LOWER(description)), "+
					"similarity(LOWER(\"templateKey\"), ?), similarity(LOWER(\"templateName\"), ?), similarity(LOWER(description), ?)"+
					") DESC",
				searchLower, searchLower, searchLower,
				searchLower, searchLower, searchLower,
			))
		}
	}
	// Map sortBy to column names
	sortColumn := sortBy
	switch sortBy {
	case "popular", "usedCount":
		sortColumn = "usageCount"
	case "name":
		sortColumn = "templateName"
	}
	orderClause := fmt.Sprintf("\"%s\" %s", sortColumn, sortOrder)
	// templateKey breaks ties: most rows share one createdAt, so without it the order shifts between calls.
	query = query.Order(orderClause).Order("\"templateKey\" ASC")

	// Apply pagination
	query = query.Limit(limit).Offset(offset)

	// Execute query
	if err := query.Find(&templates).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to get templates")
		return nil, 0, fmt.Errorf("failed to get templates: %w", err)
	}

	// If getDefault is true and no templates found, fetch top 5 by usage count
	if getDefault, ok := filters["getDefault"].(bool); ok && getDefault && len(templates) == 0 {
		m.logger.WithFields(ctx, map[string]interface{}{
			"original_filters": filters,
		}).Info("No templates found with filters, fetching top 5 default templates")

		// Build fallback query for top 5 templates by usage count
		fallbackQuery := m.db.WithContext(ctx).Model(&models.TableTemplate{})
		fallbackQuery = fallbackQuery.Where("\"isPublic\" = ? AND \"isActive\" = ?", true, true)
		fallbackQuery = fallbackQuery.Order("\"usageCount\" DESC").Limit(5)

		if err := fallbackQuery.Find(&templates).Error; err != nil {
			m.logger.WithError(ctx, err).Error("Failed to get default templates")
			return nil, 0, fmt.Errorf("failed to get default templates: %w", err)
		}

		// Update total to reflect the default templates count
		total = int64(len(templates))
	}

	return templates, int(total), nil
}

// GetTemplateByID retrieves a single template by ID
func (m *postgresRepositoryManager) GetTemplateByID(ctx context.Context, id string) (*models.TableTemplate, error) {
	var template models.TableTemplate
	if err := m.db.WithContext(ctx).Where("id = ?", id).First(&template).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, fmt.Errorf("template not found")
		}
		m.logger.WithError(ctx, err).Error("Failed to get template by ID")
		return nil, fmt.Errorf("failed to get template by ID: %w", err)
	}
	return &template, nil
}

// UpdateTemplate updates a template with the provided updates.
//
// Parameters:
//   - ctx: Context for the database operation
//   - templateID: UUID of the template to update
//   - updates: Map of field names to new values. Keys should match the database column names
//     (e.g., "templateName", "description", "category", "isPublic", "metadata", etc.).
//     Values should be the actual values to set (not pointers), as GORM's Updates method
//     will handle type conversion automatically. For nullable fields, use nil to set NULL.
//
// Behavior:
//   - First verifies the template exists by querying the database
//   - Uses GORM's Updates() method to apply the changes. Updates() only updates non-zero
//     fields and ignores zero values (0, false, "", nil) unless explicitly set
//   - After updating, reloads the template from the database to ensure all relations
//     and computed fields are current
//
// Returns:
//   - *models.TableTemplate: The updated template with all current values
//   - error: Returns an error if:
//   - Template not found (gorm.ErrRecordNotFound) - returns "template not found"
//   - Database query fails during existence check - returns wrapped error
//   - Update operation fails (e.g., constraint violation, invalid data) - returns wrapped error
//   - Reload operation fails after update - returns wrapped error
//
// Example:
//
//	updates := map[string]interface{}{
//	    "templateName": "New Name",
//	    "description": "New description",
//	    "isPublic": true,
//	}
//	template, err := repo.UpdateTemplate(ctx, templateID, updates)
func (m *postgresRepositoryManager) UpdateTemplate(ctx context.Context, templateID string, updates map[string]interface{}) (*models.TableTemplate, error) {
	// First, check if template exists
	var template models.TableTemplate
	if err := m.db.WithContext(ctx).Where("id = ?", templateID).First(&template).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, fmt.Errorf("template not found")
		}
		m.logger.WithError(ctx, err).WithFields(logrus.Fields{
			"template_id": templateID,
		}).Error("Failed to find template for update")
		return nil, fmt.Errorf("failed to find template: %w", err)
	}

	// Update the template
	if err := m.db.WithContext(ctx).Model(&template).Updates(updates).Error; err != nil {
		m.logger.WithError(ctx, err).WithFields(logrus.Fields{
			"template_id": templateID,
			"updates":     updates,
		}).Error("Failed to update template")
		return nil, fmt.Errorf("failed to update template: %w", err)
	}

	// Reload the template to get updated values
	if err := m.db.WithContext(ctx).Where("id = ?", templateID).First(&template).Error; err != nil {
		m.logger.WithError(ctx, err).WithFields(logrus.Fields{
			"template_id": templateID,
		}).Error("Failed to reload template after update")
		return nil, fmt.Errorf("failed to reload template: %w", err)
	}

	return &template, nil
}

// GetPreviewTableByTemplateID retrieves the preview table instance for a given template ID
func (m *postgresRepositoryManager) GetPreviewTableByTemplateID(ctx context.Context, templateID string) (*models.TableInstance, error) {
	var previewTable models.TableInstance
	if err := m.db.WithContext(ctx).
		Preload("Columns", func(db *gorm.DB) *gorm.DB {
			return db.Where("\"deletedAt\" IS NULL").Order("\"columnOrder\" ASC")
		}).
		Where("\"templateId\" = ? AND \"isPreview\" = ? AND \"deletedAt\" IS NULL", templateID, true).
		First(&previewTable).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, fmt.Errorf("preview table not found for template")
		}
		m.logger.WithError(ctx, err).Error("Failed to get preview table by template ID")
		return nil, fmt.Errorf("failed to get preview table: %w", err)
	}
	return &previewTable, nil
}

// CreateTableTemplate creates a new TableTemplate record and returns the generated ID
func (m *postgresRepositoryManager) CreateTableTemplate(ctx context.Context, template *models.TableTemplate) (string, error) {
	if err := m.db.WithContext(ctx).Create(template).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to create TableTemplate record")
		return "", fmt.Errorf("failed to create table template: %w", err)
	}

	m.logger.WithFields(ctx, map[string]interface{}{
		"template_id":   template.ID,
		"template_key":  template.TemplateKey,
		"template_name": template.TemplateName,
	}).Info("TableTemplate created successfully")

	return template.ID, nil
}

func (m *postgresRepositoryManager) DeleteTemplate(ctx context.Context, templateID string, userID string, workspaceID string) error {
	result := m.getDB(ctx).
		Model(&models.TableTemplate{}).
		Where("id = ? AND \"workspaceId\" = ? AND \"isSystemTemplate\" = ?", templateID, workspaceID, false).
		Updates(map[string]interface{}{
			"isDeleted": true,
			"deletedAt": time.Now(),
		})
	if result.Error != nil {
		m.logger.WithError(ctx, result.Error).Error("Failed to soft-delete TableTemplate")
		return fmt.Errorf("failed to soft-delete table template: %w", result.Error)
	}
	if result.RowsAffected == 0 {
		return fmt.Errorf("template not found")
	}

	m.logger.WithFields(ctx, map[string]interface{}{
		"template_id": templateID,
	}).Info("TableTemplate deleted successfully")

	return nil
}

// SetTableInstanceIsPreview updates the isPreview flag for a table instance
func (m *postgresRepositoryManager) SetTableInstanceIsPreview(ctx context.Context, tableInstanceID string, isPreview bool) error {
	if err := m.db.WithContext(ctx).
		Model(&models.TableInstance{}).
		Where("id = ?", tableInstanceID).
		Update("\"isPreview\"", isPreview).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to update isPreview flag")
		return fmt.Errorf("failed to set isPreview: %w", err)
	}

	m.logger.WithFields(ctx, map[string]interface{}{
		"table_instance_id": tableInstanceID,
		"is_preview":        isPreview,
	}).Info("TableInstance isPreview flag updated successfully")

	return nil
}

// GetLegacyUserPlanByEmail retrieves a legacy user plan by email. It ignores case: the imported
// rows keep the old spelling, while new users are stored in lower case.
func (m *postgresRepositoryManager) GetLegacyUserPlanByEmail(ctx context.Context, email string) (*models.LegacyUserPlan, error) {
	var legacyUserPlan models.LegacyUserPlan
	if err := m.getDB(ctx).
		Where("lower(email) = lower(?)", strings.TrimSpace(email)).
		First(&legacyUserPlan).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil // Return nil if not found (no error)
		}
		m.logger.WithError(ctx, err).Error("Failed to get legacy user plan by email")
		return nil, fmt.Errorf("failed to get legacy user plan: %w", err)
	}
	return &legacyUserPlan, nil
}

// ==================== WATERFALL TEMPLATE OPERATIONS ====================

// GetWaterfallTemplates retrieves waterfall templates with filtering, pagination, and sorting
func (m *postgresRepositoryManager) GetWaterfallTemplates(ctx context.Context, filters map[string]interface{}, limit int, offset int, sortBy string, sortOrder string) ([]models.WaterfallTemplate, int, error) {
	var templates []models.WaterfallTemplate
	var total int64

	query := m.db.WithContext(ctx).Model(&models.WaterfallTemplate{})

	// Apply filters
	if search, ok := filters["search"].(string); ok && search != "" {
		searchLower := strings.ToLower(strings.TrimSpace(search))
		if searchLower != "" {
			searchPattern := "%" + searchLower + "%"
			escapedSearch := regexp.QuoteMeta(searchLower)

			// Handle singular/plural forms
			var regexPattern string
			if strings.HasSuffix(searchLower, "s") && len(searchLower) > 1 {
				singular := strings.TrimSuffix(searchLower, "s")
				escapedSingular := regexp.QuoteMeta(singular)
				regexPattern = fmt.Sprintf("\\m(%s|%ss?)\\M", escapedSingular, escapedSingular)
			} else {
				regexPattern = fmt.Sprintf("\\m(%s|%ss?)\\M", escapedSearch, escapedSearch)
			}

			// Fuzzy search for queries with 3+ characters
			if len(searchLower) >= 3 {
				query = query.Where(
					"LOWER(\"templateName\") ILIKE ? OR LOWER(\"description\") ILIKE ? OR "+
						"LOWER(\"templateName\") ~* ? OR LOWER(\"description\") ~* ? OR "+
						"word_similarity(?, LOWER(\"templateName\")) > 0.3 OR word_similarity(?, LOWER(\"description\")) > 0.3 OR "+
						"similarity(LOWER(\"templateName\"), ?) > 0.3 OR similarity(LOWER(\"description\"), ?) > 0.3",
					searchPattern, searchPattern,
					regexPattern, regexPattern,
					searchLower, searchLower,
					searchLower, searchLower,
				)
			} else {
				// For short queries, use only exact and regex matching
				query = query.Where(
					"LOWER(\"templateName\") ILIKE ? OR LOWER(\"description\") ILIKE ? OR "+
						"LOWER(\"templateName\") ~* ? OR LOWER(\"description\") ~* ?",
					searchPattern, searchPattern,
					regexPattern, regexPattern,
				)
			}
		}
	}

	if tags, ok := filters["tags"].([]string); ok && len(tags) > 0 {
		for _, tag := range tags {
			query = query.Where("\"tags\" @> ARRAY[?]::text[]", tag)
		}
	}

	if category, ok := filters["category"].(string); ok && category != "" {
		query = query.Where("\"category\" = ?", category)
	}

	if organizationID, ok := filters["organizationId"].(string); ok && organizationID != "" {
		query = query.Where("\"organizationId\" = ?", organizationID)
	}

	if isSystemTemplate, ok := filters["isSystemTemplate"].(bool); ok {
		query = query.Where("\"isSystemTemplate\" = ?", isSystemTemplate)
	}

	if isPublic, ok := filters["isPublic"].(bool); ok {
		query = query.Where("\"isPublic\" = ?", isPublic)
	}

	if isFeatured, ok := filters["isFeatured"].(bool); ok {
		query = query.Where("\"isFeatured\" = ?", isFeatured)
	}

	if isActive, ok := filters["isActive"].(bool); ok {
		query = query.Where("\"isActive\" = ?", isActive)
	}

	if isPremium, ok := filters["isPremium"].(bool); ok {
		query = query.Where("\"isPremium\" = ?", isPremium)
	}

	// Count total records
	if err := query.Count(&total).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to count waterfall templates")
		return nil, 0, fmt.Errorf("failed to count waterfall templates: %w", err)
	}

	// Apply sorting
	// If search is present (and 3+ chars), prioritize results by relevance
	if search, ok := filters["search"].(string); ok && search != "" {
		searchLower := strings.ToLower(strings.TrimSpace(search))
		if searchLower != "" && len(searchLower) >= 3 {
			// Sort by relevance: use GREATEST across templateName and description
			query = query.Order(gorm.Expr(
				"GREATEST("+
					"word_similarity(?, LOWER(\"templateName\")), word_similarity(?, LOWER(\"description\")), "+
					"similarity(LOWER(\"templateName\"), ?), similarity(LOWER(\"description\"), ?)"+
					") DESC",
				searchLower, searchLower,
				searchLower, searchLower,
			))
		}
	}

	orderBy := "\"createdAt\" DESC"
	if sortBy != "" {
		validColumns := map[string]string{
			"name":         "\"templateName\"",
			"createdAt":    "\"createdAt\"",
			"updatedAt":    "\"updatedAt\"",
			"usageCount":   "\"usageCount\"",
			"templateName": "\"templateName\"",
			"category":     "\"category\"",
		}
		if column, ok := validColumns[sortBy]; ok {
			direction := "DESC"
			if sortOrder == "asc" {
				direction = "ASC"
			}
			orderBy = column + " " + direction
		}
	}

	// Apply pagination and fetch results
	if err := query.Order(orderBy).Order("\"templateKey\" ASC").Limit(limit).Offset(offset).Find(&templates).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to get waterfall templates")
		return nil, 0, fmt.Errorf("failed to get waterfall templates: %w", err)
	}

	return templates, int(total), nil
}

// GetWaterfallTemplateByID retrieves a single waterfall template by ID
func (m *postgresRepositoryManager) GetWaterfallTemplateByID(ctx context.Context, id string) (*models.WaterfallTemplate, error) {
	var template models.WaterfallTemplate
	if err := m.db.WithContext(ctx).Where("id = ?", id).First(&template).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, fmt.Errorf("waterfall template not found")
		}
		m.logger.WithError(ctx, err).Error("Failed to get waterfall template by ID")
		return nil, fmt.Errorf("failed to get waterfall template by ID: %w", err)
	}
	return &template, nil
}

// GetWaterfallTemplateByKey retrieves a single waterfall template by templateKey
func (m *postgresRepositoryManager) GetWaterfallTemplateByKey(ctx context.Context, templateKey string) (*models.WaterfallTemplate, error) {
	var template models.WaterfallTemplate
	if err := m.getDB(ctx).Where("\"templateKey\" = ?", templateKey).First(&template).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		m.logger.WithError(ctx, err).Error("Failed to get waterfall template by key")
		return nil, fmt.Errorf("failed to get waterfall template by key: %w", err)
	}
	return &template, nil
}

// CreateWaterfallTemplate creates a new waterfall template
func (m *postgresRepositoryManager) CreateWaterfallTemplate(ctx context.Context, template *models.WaterfallTemplate) error {
	if err := m.getDB(ctx).Create(template).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to create waterfall template")
		return fmt.Errorf("failed to create waterfall template: %w", err)
	}
	return nil
}

// UpdateWaterfallTemplate updates an existing waterfall template
func (m *postgresRepositoryManager) UpdateWaterfallTemplate(ctx context.Context, template *models.WaterfallTemplate) error {
	if err := m.getDB(ctx).Save(template).Error; err != nil {
		m.logger.WithError(ctx, err).Error("Failed to update waterfall template")
		return fmt.Errorf("failed to update waterfall template: %w", err)
	}
	return nil
}
