package data

import (
	"context"
	"fmt"
	"strings"
)

// WorkspaceFunctionRecord holds the fields needed by the workflow engine to execute a WorkspaceFunction.
type WorkspaceFunctionRecord struct {
	ID            string `gorm:"column:id"`
	WorkspaceID   string `gorm:"column:workspaceId"`
	Name          string `gorm:"column:name"`
	Slug          string `gorm:"column:slug"`
	Steps         []byte `gorm:"column:steps"`
	OutputMapping []byte `gorm:"column:outputMapping"`
	IsActive      bool   `gorm:"column:isActive"`
}

// GetWorkspaceFunction loads an active WorkspaceFunction scoped to workspaceID.
func (pm *PostgresManager) GetWorkspaceFunction(ctx context.Context, workspaceID, functionID string) (*WorkspaceFunctionRecord, error) {
	if pm.DB == nil {
		return nil, fmt.Errorf("postgres DB unavailable for workspace function lookup")
	}
	if strings.TrimSpace(workspaceID) == "" || strings.TrimSpace(functionID) == "" {
		return nil, fmt.Errorf("workspaceID and functionID are required")
	}
	var rec WorkspaceFunctionRecord
	err := pm.DB.WithContext(ctx).
		Table(`"WorkspaceFunction"`).
		Select(`"id", "workspaceId", "name", "slug", "steps", "outputMapping", "isActive"`).
		Where(`"id" = ? AND "workspaceId" = ?`, functionID, workspaceID).
		First(&rec).Error
	if err != nil {
		return nil, fmt.Errorf("failed to load workspace function %s: %w", functionID, err)
	}
	return &rec, nil
}
