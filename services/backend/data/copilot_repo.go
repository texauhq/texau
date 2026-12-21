package data

import (
	"context"
	"errors"
	"strings"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"gorm.io/gorm"
)

// CreateCopilotChat creates a new copilot chat session
func (r *postgresRepositoryManager) CreateCopilotChat(ctx context.Context, chat *models.CopilotChat) error {
	return r.db.WithContext(ctx).Create(chat).Error
}

// AdminGetCopilotChats retrieves chats with admin filters and pagination.
func (r *postgresRepositoryManager) AdminGetCopilotChats(
	ctx context.Context,
	page int,
	limit int,
	order string,
	search string,
	workspaceID string,
	organizationID string,
	userID string,
	includeDeleted bool,
) ([]models.CopilotChat, int, error) {
	var chats []models.CopilotChat
	var total int64

	query := r.db.WithContext(ctx).Model(&models.CopilotChat{})
	if !includeDeleted {
		query = query.Where("\"deletedAt\" IS NULL")
	}
	if workspaceID != "" {
		query = query.Where("\"workspaceId\" = ?", workspaceID)
	}
	if organizationID != "" {
		query = query.Where("\"organizationId\" = ?", organizationID)
	}
	if userID != "" {
		query = query.Where("\"userId\" = ?", userID)
	}
	if search != "" {
		s := "%" + search + "%"
		query = query.Where("\"title\" ILIKE ? OR \"userId\"::text ILIKE ? OR \"workspaceId\"::text ILIKE ? OR \"organizationId\"::text ILIKE ?", s, s, s, s)
	}

	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	offset := (page - 1) * limit
	order = strings.ToUpper(order)
	if order != "ASC" {
		order = "DESC"
	}

	err := query.Order("\"createdAt\" " + order).Limit(limit).Offset(offset).Find(&chats).Error
	return chats, int(total), err
}

// AdminGetCopilotMessagesByChatID retrieves chat messages with admin filters and pagination.
func (r *postgresRepositoryManager) AdminGetCopilotMessagesByChatID(
	ctx context.Context,
	chatID string,
	page int,
	limit int,
	order string,
	messageTypes []string,
	role string,
	isError *bool,
	isFinal *bool,
	includeDeleted bool,
	search string,
	metadataSearch string,
) ([]models.CopilotMessage, int, error) {
	var messages []models.CopilotMessage
	var total int64

	query := r.db.WithContext(ctx).Model(&models.CopilotMessage{}).Where("\"chatId\" = ?", chatID)
	if !includeDeleted {
		query = query.Where("\"deletedAt\" IS NULL")
	}
	if len(messageTypes) > 0 {
		query = query.Where("\"messageType\" IN ?", messageTypes)
	}
	if role != "" {
		query = query.Where("role = ?", role)
	}
	if isError != nil {
		query = query.Where("\"isError\" = ?", *isError)
	}
	if isFinal != nil {
		query = query.Where("\"isFinal\" = ?", *isFinal)
	}
	if search != "" {
		query = query.Where("content ILIKE ?", "%"+search+"%")
	}
	if metadataSearch != "" {
		query = query.Where("metadata ILIKE ?", "%"+metadataSearch+"%")
	}

	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	offset := (page - 1) * limit
	order = strings.ToUpper(order)
	if order != "DESC" {
		order = "ASC"
	}

	err := query.Order("\"createdAt\" " + order).Limit(limit).Offset(offset).Find(&messages).Error
	return messages, int(total), err
}

// GetCopilotChatByID retrieves a copilot chat by ID
func (r *postgresRepositoryManager) GetCopilotChatByID(ctx context.Context, chatID string) (*models.CopilotChat, error) {
	var chat models.CopilotChat
	err := r.db.WithContext(ctx).
		Preload("Messages").
		Where("id = ? AND \"deletedAt\" IS NULL", chatID).
		First(&chat).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &chat, nil
}

// GetCopilotChatsByWorkspaceID retrieves all copilot chats for a workspace with pagination
func (r *postgresRepositoryManager) GetCopilotChatsByWorkspaceID(ctx context.Context, workspaceID string, page int, limit int) ([]models.CopilotChat, int, error) {
	var chats []models.CopilotChat
	var total int64

	query := r.db.WithContext(ctx).
		Where("\"workspaceId\" = ? AND \"deletedAt\" IS NULL", workspaceID)

	// Count total records
	if err := query.Model(&models.CopilotChat{}).Count(&total).Error; err != nil {
		return nil, 0, err
	}

	// Get paginated results
	offset := (page - 1) * limit
	err := query.
		Order("\"createdAt\" DESC").
		Limit(limit).
		Offset(offset).
		Find(&chats).Error

	return chats, int(total), err
}

// UpdateCopilotChat updates a copilot chat
func (r *postgresRepositoryManager) UpdateCopilotChat(ctx context.Context, chatID string, updates map[string]interface{}) error {
	return r.db.WithContext(ctx).
		Model(&models.CopilotChat{}).
		Where("id = ?", chatID).
		Updates(updates).Error
}

// DeleteCopilotChat soft deletes a copilot chat
func (r *postgresRepositoryManager) DeleteCopilotChat(ctx context.Context, chatID string) error {
	return r.db.WithContext(ctx).
		Delete(&models.CopilotChat{}, "id = ?", chatID).Error
}

// CreateCopilotMessage creates a new copilot message
func (r *postgresRepositoryManager) CreateCopilotMessage(ctx context.Context, message *models.CopilotMessage) error {
	return r.db.WithContext(ctx).Create(message).Error
}

// GetCopilotMessagesByChatID retrieves all messages for a chat with pagination
func (r *postgresRepositoryManager) GetCopilotMessagesByChatID(ctx context.Context, chatID string, page int, limit int) ([]models.CopilotMessage, int, error) {
	var messages []models.CopilotMessage
	var total int64

	query := r.db.WithContext(ctx).
		Where("\"chatId\" = ? AND \"deletedAt\" IS NULL", chatID).
		// Internal snapshot-carrier rows hold resume state only; never show them in history.
		Where("\"messageType\" <> ?", models.CopilotMessageTypeStateSnapshot)

	// Count total records
	if err := query.Model(&models.CopilotMessage{}).Count(&total).Error; err != nil {
		return nil, 0, err
	}

	// Get paginated results
	offset := (page - 1) * limit
	err := query.
		Order("\"createdAt\" ASC").
		Limit(limit).
		Offset(offset).
		Find(&messages).Error

	return messages, int(total), err
}

// BulkCreateCopilotMessages creates multiple copilot messages in a single transaction
func (r *postgresRepositoryManager) BulkCreateCopilotMessages(ctx context.Context, messages []models.CopilotMessage) error {
	if len(messages) == 0 {
		return nil
	}
	return r.db.WithContext(ctx).Create(&messages).Error
}

// SaveStateSnapshot persists the state blob on the AI CopilotMessage rows for this chat.
//
//   - snapshot != "" → attach to the single most recent AI row. The agents service's
//     load_snapshot reads the latest AI row whose state_snapshot IS NOT NULL, so this
//     is the row that will be restored on the next turn.
//   - snapshot == "" → clear on ALL AI rows. Used when the pipeline is finalized:
//     clearing only the latest row would leave a stale snapshot on an older row,
//     which load_snapshot would then incorrectly resume. Real AI rows have their
//     snapshot set to NULL; internal carrier rows (which exist only to hold a
//     snapshot) are deleted outright so they don't linger once finalized.
//
// Postgres does not support ORDER BY / LIMIT on UPDATE, so the "latest" row is resolved
// with a SELECT and then updated by id — keeping the write deterministic to a single row.
func (r *postgresRepositoryManager) SaveStateSnapshot(ctx context.Context, chatID string, snapshot string) error {
	if snapshot == "" {
		// Drop carrier rows entirely — they carry no user-visible content and are
		// useless once the snapshot is cleared.
		if err := r.db.WithContext(ctx).
			Where(`"chatId" = ? AND "messageType" = ?`, chatID, models.CopilotMessageTypeStateSnapshot).
			Delete(&models.CopilotMessage{}).Error; err != nil {
			return err
		}
		return r.db.WithContext(ctx).
			Model(&models.CopilotMessage{}).
			Where(`"chatId" = ? AND role = 'ai' AND "deletedAt" IS NULL`, chatID).
			Update("state_snapshot", nil).Error
	}

	var latest models.CopilotMessage
	err := r.db.WithContext(ctx).
		Select("id").
		Where(`"chatId" = ? AND role = 'ai' AND "deletedAt" IS NULL`, chatID).
		Order(`"createdAt" DESC`).
		First(&latest).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			// The turn produced no AI row to carry the snapshot (e.g. a kickoff turn that
			// emitted only a state_snapshot frame). Drop nothing: persist a minimal carrier
			// AI row so the blob survives. The agents service resumes by reading the most
			// recent AI row's state_snapshot, so that row must exist. The carrier uses an
			// internal message type and is filtered out of the chat history read.
			carrier := &models.CopilotMessage{
				ChatID:        chatID,
				Role:          models.CopilotMessageRoleAI,
				MessageType:   models.CopilotMessageTypeStateSnapshot,
				Content:       "",
				StateSnapshot: &snapshot,
			}
			return r.db.WithContext(ctx).Create(carrier).Error
		}
		return err
	}

	return r.db.WithContext(ctx).
		Model(&models.CopilotMessage{}).
		Where("id = ?", latest.ID).
		Update("state_snapshot", &snapshot).Error
}
