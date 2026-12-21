package data

import (
	"context"
	"errors"
	"fmt"
	"time"

	"gorm.io/gorm"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
)

// ErrAgentTokenLimit is returned when a user already holds the maximum number of live personal tokens.
var ErrAgentTokenLimit = errors.New("personal access token limit reached")

type agentAccessRepository struct {
	db *gorm.DB
}

// NewAgentAccessRepository returns the Postgres store for agent grants and tokens.
func NewAgentAccessRepository(db *gorm.DB) AgentAccessRepository {
	return &agentAccessRepository{db: db}
}

func (r *agentAccessRepository) CreatePersonalToken(ctx context.Context, grant *models.AgentGrant, token *models.AgentToken, maxLive int, now time.Time) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// Serialise creations per user so two parallel requests cannot both pass the limit.
		if err := tx.Exec(`SELECT pg_advisory_xact_lock(hashtextextended('agent_personal_token:' || ?::text, 0))`, grant.UserID).Error; err != nil {
			return fmt.Errorf("failed to lock personal tokens of user: %w", err)
		}
		var live int64
		if err := tx.Model(&models.AgentGrant{}).
			Where(`"userId" = ? AND "clientKind" = ? AND "revokedAt" IS NULL AND ("expiresAt" IS NULL OR "expiresAt" > ?)`,
				grant.UserID, models.AgentClientKindPersonal, now).
			Count(&live).Error; err != nil {
			return fmt.Errorf("failed to count live personal tokens: %w", err)
		}
		if live >= int64(maxLive) {
			return ErrAgentTokenLimit
		}
		if err := tx.Create(grant).Error; err != nil {
			return fmt.Errorf("failed to create agent grant: %w", err)
		}
		token.GrantID = grant.ID
		if err := tx.Create(token).Error; err != nil {
			return fmt.Errorf("failed to create agent token: %w", err)
		}
		return nil
	})
}

func (r *agentAccessRepository) listPersonal(ctx context.Context, column, value string) ([]models.PersonalAgentToken, error) {
	var grants []models.AgentGrant
	if err := r.db.WithContext(ctx).
		Where(fmt.Sprintf(`%q = ? AND "clientKind" = ?`, column), value, models.AgentClientKindPersonal).
		Order(`"createdAt" DESC`).
		Find(&grants).Error; err != nil {
		return nil, fmt.Errorf("failed to list agent grants: %w", err)
	}
	return r.attachTokens(ctx, grants)
}

func (r *agentAccessRepository) attachTokens(ctx context.Context, grants []models.AgentGrant) ([]models.PersonalAgentToken, error) {
	if len(grants) == 0 {
		return []models.PersonalAgentToken{}, nil
	}
	ids := make([]string, len(grants))
	for i := range grants {
		ids[i] = grants[i].ID
	}
	var tokens []models.AgentToken
	if err := r.db.WithContext(ctx).
		Where(`"grantId" IN ? AND kind = ?`, ids, models.AgentTokenKindPersonal).
		Find(&tokens).Error; err != nil {
		return nil, fmt.Errorf("failed to list agent tokens: %w", err)
	}
	byGrant := make(map[string]models.AgentToken, len(tokens))
	for _, t := range tokens {
		byGrant[t.GrantID] = t
	}
	out := make([]models.PersonalAgentToken, 0, len(grants))
	for _, g := range grants {
		t, ok := byGrant[g.ID]
		if !ok {
			continue
		}
		out = append(out, models.PersonalAgentToken{Grant: g, Token: t})
	}
	return out, nil
}

func (r *agentAccessRepository) ListPersonalTokensByUser(ctx context.Context, userID string) ([]models.PersonalAgentToken, error) {
	return r.listPersonal(ctx, "userId", userID)
}

func (r *agentAccessRepository) ListPersonalTokensByWorkspace(ctx context.Context, workspaceID string) ([]models.PersonalAgentToken, error) {
	return r.listPersonal(ctx, "workspaceId", workspaceID)
}

func (r *agentAccessRepository) GetPersonalToken(ctx context.Context, grantID string) (*models.PersonalAgentToken, error) {
	var grant models.AgentGrant
	if err := r.db.WithContext(ctx).
		Where(`id = ? AND "clientKind" = ?`, grantID, models.AgentClientKindPersonal).
		First(&grant).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get agent grant: %w", err)
	}
	list, err := r.attachTokens(ctx, []models.AgentGrant{grant})
	if err != nil || len(list) == 0 {
		return nil, err
	}
	return &list[0], nil
}

func (r *agentAccessRepository) GetTokenByHash(ctx context.Context, tokenHash string) (*models.PersonalAgentToken, error) {
	var token models.AgentToken
	if err := r.db.WithContext(ctx).Where(`"tokenHash" = ?`, tokenHash).First(&token).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get agent token: %w", err)
	}
	var grant models.AgentGrant
	if err := r.db.WithContext(ctx).Where("id = ?", token.GrantID).First(&grant).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get agent grant: %w", err)
	}
	return &models.PersonalAgentToken{Grant: grant, Token: token}, nil
}

func (r *agentAccessRepository) IsGrantLive(ctx context.Context, grantID string, now time.Time) (bool, error) {
	var n int64
	err := r.db.WithContext(ctx).Model(&models.AgentGrant{}).
		Where(`id = ? AND "revokedAt" IS NULL AND ("expiresAt" IS NULL OR "expiresAt" > ?)`, grantID, now).
		Count(&n).Error
	if err != nil {
		return false, fmt.Errorf("failed to check agent grant: %w", err)
	}
	return n == 1, nil
}

func (r *agentAccessRepository) RevokeGrant(ctx context.Context, grantID, revokedBy, reason string, now time.Time) (bool, error) {
	res := r.db.WithContext(ctx).Model(&models.AgentGrant{}).
		Where(`id = ? AND "revokedAt" IS NULL`, grantID).
		Updates(map[string]interface{}{"revokedAt": now, "revokedBy": revokedBy, "revokeReason": reason})
	if res.Error != nil {
		return false, fmt.Errorf("failed to revoke agent grant: %w", res.Error)
	}
	return res.RowsAffected == 1, nil
}

func (r *agentAccessRepository) TouchTokenUsage(ctx context.Context, tokenID, grantID, ip string, now time.Time) (bool, error) {
	firstUse := false
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		first := tx.Model(&models.AgentToken{}).
			Where(`id = ? AND "lastUsedAt" IS NULL`, tokenID).
			Updates(map[string]interface{}{"lastUsedAt": now, "lastUsedIp": ip})
		if first.Error != nil {
			return first.Error
		}
		if first.RowsAffected == 1 {
			firstUse = true
		} else if err := tx.Model(&models.AgentToken{}).
			Where("id = ?", tokenID).
			Updates(map[string]interface{}{"lastUsedAt": now, "lastUsedIp": ip}).Error; err != nil {
			return err
		}
		return tx.Model(&models.AgentGrant{}).Where("id = ?", grantID).Update("lastUsedAt", now).Error
	})
	if err != nil {
		return false, fmt.Errorf("failed to record agent token use: %w", err)
	}
	return firstUse, nil
}
