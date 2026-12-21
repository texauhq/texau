package services

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/mail"
	"net/url"
	"reflect"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/events"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	backenderr "github.com/texauhq/texau-v3-workflows/services/backend/errors"
	"gorm.io/gorm"
)

// CreateTableAlertRuleRequest defines the input for creating a zero-credit TableAlertRule.
type CreateTableAlertRuleRequest struct {
	Name            string       `json:"name" binding:"required"`
	Category        string       `json:"category"`
	ConditionType   string       `json:"conditionType" binding:"required"`
	ColumnID        *string      `json:"columnId"`
	ConditionConfig models.JSONB `json:"conditionConfig"`
	Channel         string       `json:"channel"`
	Destination     models.JSONB `json:"destination"`
	Enabled         *bool        `json:"enabled"`
}

// UpdateTableAlertRuleRequest defines mutable fields on a TableAlertRule.
type UpdateTableAlertRuleRequest struct {
	Name            *string      `json:"name"`
	ConditionType   *string      `json:"conditionType"`
	ColumnID        *string      `json:"columnId"`
	ConditionConfig models.JSONB `json:"conditionConfig"`
	Channel         *string      `json:"channel"`
	Destination     models.JSONB `json:"destination"`
	Enabled         *bool        `json:"enabled"`
}

// TableAlertEvent represents an event evaluated against table alert rules at zero credit cost.
type TableAlertEvent struct {
	EventType  string      `json:"eventType"`
	ColumnID   string      `json:"columnId"`
	RowID      string      `json:"rowId"`
	OldValue   interface{} `json:"oldValue"`
	NewValue   interface{} `json:"newValue"`
	ErrorCount int         `json:"errorCount"`
	TotalCount int         `json:"totalCount"`
}

// TableAlertEvaluationResult reports the outcome of evaluating one alert rule.
type TableAlertEvaluationResult struct {
	RuleID         string `json:"ruleId"`
	RuleName       string `json:"ruleName"`
	Channel        string `json:"channel"`
	Triggered      bool   `json:"triggered"`
	CreditsCharged int    `json:"creditsCharged"`
	DispatchError  string `json:"dispatchError,omitempty"`
}

func isValidAlertCondition(c string) bool {
	switch c {
	case models.AlertConditionCellChanged,
		models.AlertConditionValueEquals,
		models.AlertConditionValueContains,
		models.AlertConditionValueGT,
		models.AlertConditionValueLT,
		models.AlertConditionNonEmpty,
		models.AlertConditionRowAdded,
		models.AlertConditionErrorRateExceeded:
		return true
	default:
		return false
	}
}

func isValidAlertChannel(ch string) bool {
	switch ch {
	case models.AlertChannelWebhook,
		models.AlertChannelSlack,
		models.AlertChannelEmail,
		models.AlertChannelInApp:
		return true
	default:
		return false
	}
}

const maxAlertEmailRecipients = 10

func validateAlertEmails(dest models.JSONB) error {
	rawEmails, exists := dest["emails"]
	if !exists || rawEmails == nil {
		return nil
	}

	var emails []string
	switch v := rawEmails.(type) {
	case []interface{}:
		emails = make([]string, 0, len(v))
		for _, item := range v {
			str, ok := item.(string)
			if !ok {
				return backenderr.NewValidationError("destination.emails must contain only strings", nil)
			}
			emails = append(emails, str)
		}
	case []string:
		emails = v
	default:
		return backenderr.NewValidationError("destination.emails must be an array of email addresses", nil)
	}

	if len(emails) > maxAlertEmailRecipients {
		return backenderr.NewValidationError(fmt.Sprintf("destination.emails cannot exceed %d recipients", maxAlertEmailRecipients), nil)
	}

	for _, raw := range emails {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			return backenderr.NewValidationError("destination.emails cannot contain empty email addresses", nil)
		}
		addr, err := mail.ParseAddress(trimmed)
		if err != nil || addr.Address != trimmed {
			return backenderr.NewValidationError(fmt.Sprintf("invalid email address in destination.emails: %q", trimmed), nil)
		}
	}
	return nil
}

func validateAlertDestination(channel string, dest models.JSONB) error {
	if err := validateAlertEmails(dest); err != nil {
		return err
	}
	if channel != models.AlertChannelWebhook && channel != models.AlertChannelSlack {
		return nil
	}
	rawURL, _ := dest["url"].(string)
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" {
		if channel == models.AlertChannelWebhook {
			return backenderr.NewValidationError("webhook alert destination requires a url", nil)
		}
		return nil
	}
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return backenderr.NewValidationError(fmt.Sprintf("invalid alert destination url: %v", err), nil)
	}
	if err := validateURLForSSRF(parsed); err != nil {
		return backenderr.NewValidationError(fmt.Sprintf("invalid alert destination url: %v", err), nil)
	}
	return nil
}

var alertWebhookClient = newSSRFGuardedClient(5 * time.Second)

// CreateTableAlertRule creates a zero-credit monitoring alert rule scoped to workspaceID and tableID.
func (s *service) CreateTableAlertRule(ctx context.Context, workspaceID, tableID, userID string, req *CreateTableAlertRuleRequest) (*models.TableAlertRule, error) {
	if req == nil || strings.TrimSpace(req.Name) == "" {
		return nil, backenderr.NewValidationError("alert rule name is required", nil)
	}
	if tbl, err := s.repo.GetTableByID(ctx, tableID, workspaceID); err != nil || tbl == nil {
		return nil, backenderr.NewNotFoundError("Table not found")
	}

	var normalizedColumnID *string
	if req.ColumnID != nil {
		colID := strings.TrimSpace(*req.ColumnID)
		if colID != "" {
			if _, err := uuid.Parse(colID); err != nil {
				return nil, backenderr.NewValidationError("columnId must be a valid UUID", nil)
			}
			if col, err := s.repo.GetColumnByTableIDAndColumnID(ctx, tableID, colID); err != nil || col == nil {
				return nil, backenderr.NewValidationError("columnId does not belong to table", nil)
			}
			normalizedColumnID = &colID
		}
	}

	condType := strings.TrimSpace(req.ConditionType)
	if !isValidAlertCondition(condType) {
		return nil, backenderr.NewValidationError("unsupported alert conditionType", nil)
	}

	channel := strings.TrimSpace(req.Channel)
	if channel == "" {
		channel = models.AlertChannelInApp
	}
	if !isValidAlertChannel(channel) {
		return nil, backenderr.NewValidationError("unsupported alert channel", nil)
	}

	dest := req.Destination
	if dest == nil {
		dest = models.JSONB{}
	}
	if err := validateAlertDestination(channel, dest); err != nil {
		return nil, err
	}

	condCfg := req.ConditionConfig
	if condCfg == nil {
		condCfg = models.JSONB{}
	}

	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}

	var createdBy *string
	if strings.TrimSpace(userID) != "" {
		u := strings.TrimSpace(userID)
		createdBy = &u
	}

	rule := &models.TableAlertRule{
		WorkspaceID:     workspaceID,
		TableInstanceID: tableID,
		Name:            strings.TrimSpace(req.Name),
		Category:        models.ActionCategoryMonitors,
		ConditionType:   condType,
		ColumnID:        normalizedColumnID,
		ConditionConfig: condCfg,
		Channel:         channel,
		Destination:     dest,
		Enabled:         enabled,
		CreditsCost:     0, // Zero-credit invariant
		CreatedByUserID: createdBy,
	}

	if err := s.repo.CreateTableAlertRule(ctx, rule); err != nil {
		return nil, fmt.Errorf("failed to create table alert rule: %w", err)
	}
	return rule, nil
}

// ListTableAlertRules returns all alert rules for a table within the workspace.
func (s *service) ListTableAlertRules(ctx context.Context, workspaceID, tableID string) ([]models.TableAlertRule, error) {
	if tbl, err := s.repo.GetTableByID(ctx, tableID, workspaceID); err != nil || tbl == nil {
		return nil, backenderr.NewNotFoundError("Table not found")
	}
	return s.repo.ListTableAlertRules(ctx, workspaceID, tableID)
}

// UpdateTableAlertRule updates an existing alert rule while preserving zero-credit cost.
func (s *service) UpdateTableAlertRule(ctx context.Context, workspaceID, tableID, ruleID string, req *UpdateTableAlertRuleRequest) (*models.TableAlertRule, error) {
	if req == nil {
		return nil, backenderr.NewValidationError("update payload is required", nil)
	}
	existing, err := s.repo.GetTableAlertRule(ctx, workspaceID, tableID, ruleID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) || strings.Contains(strings.ToLower(err.Error()), "not found") {
			return nil, backenderr.NewNotFoundError("Alert rule not found")
		}
		return nil, fmt.Errorf("failed to load alert rule: %w", err)
	}
	if existing == nil {
		return nil, backenderr.NewNotFoundError("Alert rule not found")
	}

	updates := map[string]interface{}{
		"creditsCost": 0,
	}
	if req.Name != nil {
		trimmed := strings.TrimSpace(*req.Name)
		if trimmed == "" {
			return nil, backenderr.NewValidationError("alert rule name cannot be empty", nil)
		}
		updates["name"] = trimmed
	}
	if req.ConditionType != nil {
		if !isValidAlertCondition(*req.ConditionType) {
			return nil, backenderr.NewValidationError("unsupported alert conditionType", nil)
		}
		updates["conditionType"] = *req.ConditionType
	}
	if req.ColumnID != nil {
		colID := strings.TrimSpace(*req.ColumnID)
		if colID == "" {
			updates["columnId"] = nil
		} else {
			if _, err := uuid.Parse(colID); err != nil {
				return nil, backenderr.NewValidationError("columnId must be a valid UUID", nil)
			}
			if col, err := s.repo.GetColumnByTableIDAndColumnID(ctx, tableID, colID); err != nil || col == nil {
				return nil, backenderr.NewValidationError("columnId does not belong to table", nil)
			}
			updates["columnId"] = &colID
		}
	}
	if req.ConditionConfig != nil {
		updates["conditionConfig"] = req.ConditionConfig
	}

	targetChannel := existing.Channel
	if req.Channel != nil {
		if !isValidAlertChannel(*req.Channel) {
			return nil, backenderr.NewValidationError("unsupported alert channel", nil)
		}
		targetChannel = *req.Channel
		updates["channel"] = targetChannel
	}
	targetDest := existing.Destination
	if req.Destination != nil {
		targetDest = req.Destination
		updates["destination"] = targetDest
	}
	if err := validateAlertDestination(targetChannel, targetDest); err != nil {
		return nil, err
	}
	if req.Enabled != nil {
		updates["enabled"] = *req.Enabled
	}

	return s.repo.UpdateTableAlertRule(ctx, workspaceID, tableID, ruleID, updates)
}

// DeleteTableAlertRule removes an alert rule scoped to workspaceID and tableID.
func (s *service) DeleteTableAlertRule(ctx context.Context, workspaceID, tableID, ruleID string) error {
	if err := s.repo.DeleteTableAlertRule(ctx, workspaceID, tableID, ruleID); err != nil {
		return backenderr.NewNotFoundError("Alert rule not found")
	}
	return nil
}

// EvaluateTableAlertRules evaluates all enabled rules for a table event at zero credit cost.
// It never reserves or deducts workspace credits.
func (s *service) EvaluateTableAlertRules(ctx context.Context, workspaceID, tableID string, event TableAlertEvent) ([]TableAlertEvaluationResult, error) {
	if tbl, err := s.repo.GetTableByID(ctx, tableID, workspaceID); err != nil || tbl == nil {
		return nil, backenderr.NewNotFoundError("Table not found")
	}
	rules, err := s.repo.ListTableAlertRules(ctx, workspaceID, tableID)
	if err != nil {
		return nil, err
	}

	var results []TableAlertEvaluationResult
	now := time.Now().UTC()
	for _, rule := range rules {
		if !rule.Enabled {
			continue
		}
		if rule.ColumnID != nil && *rule.ColumnID != "" && *rule.ColumnID != event.ColumnID {
			continue
		}
		if !matchesAlertCondition(rule, event) {
			continue
		}

		res := TableAlertEvaluationResult{
			RuleID:         rule.ID,
			RuleName:       rule.Name,
			Channel:        rule.Channel,
			Triggered:      true,
			CreditsCharged: 0, // Zero-credit invariant
		}
		if err := s.dispatchTableAlert(ctx, rule, event); err != nil {
			res.DispatchError = err.Error()
		}
		if err := s.repo.RecordTableAlertRuleTrigger(ctx, workspaceID, rule.ID, now); err != nil && s.logger != nil {
			s.logger.WithError(ctx, err).WithFields(map[string]interface{}{
				"workspace_id": workspaceID,
				"rule_id":      rule.ID,
			}).Warn("Failed to record TableAlertRule trigger")
		}
		results = append(results, res)
	}
	return results, nil
}

func matchesAlertCondition(rule models.TableAlertRule, ev TableAlertEvent) bool {
	switch rule.ConditionType {
	case models.AlertConditionRowAdded:
		return strings.EqualFold(ev.EventType, "row_added")
	case models.AlertConditionCellChanged:
		return !reflect.DeepEqual(ev.OldValue, ev.NewValue)
	case models.AlertConditionNonEmpty:
		return strings.TrimSpace(stringifyAlertValue(ev.NewValue)) != ""
	case models.AlertConditionValueEquals:
		expected := stringifyAlertValue(rule.ConditionConfig["value"])
		return strings.EqualFold(strings.TrimSpace(stringifyAlertValue(ev.NewValue)), strings.TrimSpace(expected))
	case models.AlertConditionValueContains:
		needle := strings.ToLower(strings.TrimSpace(stringifyAlertValue(rule.ConditionConfig["value"])))
		if needle == "" {
			return false
		}
		return strings.Contains(strings.ToLower(stringifyAlertValue(ev.NewValue)), needle)
	case models.AlertConditionValueGT:
		val, ok1 := toFloat64Alert(ev.NewValue)
		thresh, ok2 := toFloat64Alert(rule.ConditionConfig["threshold"])
		return ok1 && ok2 && val > thresh
	case models.AlertConditionValueLT:
		val, ok1 := toFloat64Alert(ev.NewValue)
		thresh, ok2 := toFloat64Alert(rule.ConditionConfig["threshold"])
		return ok1 && ok2 && val < thresh
	case models.AlertConditionErrorRateExceeded:
		if ev.TotalCount <= 0 {
			return false
		}
		rate := float64(ev.ErrorCount) / float64(ev.TotalCount) * 100.0
		thresh, ok := toFloat64Alert(rule.ConditionConfig["maxErrorRatePct"])
		if !ok {
			thresh = 10.0
		}
		return rate > thresh
	default:
		return false
	}
}

func stringifyAlertValue(v interface{}) string {
	if v == nil {
		return ""
	}
	return fmt.Sprintf("%v", v)
}

func toFloat64Alert(v interface{}) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, true
	case float32:
		return float64(n), true
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(n), 64)
		return f, err == nil
	default:
		return 0, false
	}
}

func (s *service) dispatchTableAlert(ctx context.Context, rule models.TableAlertRule, ev TableAlertEvent) error {
	switch rule.Channel {
	case models.AlertChannelWebhook, models.AlertChannelSlack:
		rawURL, _ := rule.Destination["url"].(string)
		rawURL = strings.TrimSpace(rawURL)
		if rawURL == "" {
			return nil
		}
		parsed, err := url.Parse(rawURL)
		if err != nil {
			return fmt.Errorf("blocked unsafe alert url: %w", err)
		}
		if err := validateURLForSSRF(parsed); err != nil {
			return fmt.Errorf("blocked unsafe alert url: %w", err)
		}
		body, err := json.Marshal(map[string]interface{}{
			"ruleId":    rule.ID,
			"ruleName":  rule.Name,
			"tableId":   rule.TableInstanceID,
			"condition": rule.ConditionType,
			"event":     ev,
			"timestamp": time.Now().UTC().Format(time.RFC3339),
		})
		if err != nil {
			return err
		}
		reqCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, rawURL, bytes.NewReader(body))
		if err != nil {
			return err
		}
		req.Header.Set("Content-Type", "application/json")
		resp, err := alertWebhookClient.Do(req)
		if err != nil {
			return err
		}
		_ = resp.Body.Close()
		if resp.StatusCode >= 400 {
			return fmt.Errorf("alert webhook returned status %d", resp.StatusCode)
		}
		return nil
	case models.AlertChannelEmail, models.AlertChannelInApp:
		if s.eventProducer == nil {
			return nil
		}
		var recipients []string
		if rawList, ok := rule.Destination["emails"].([]interface{}); ok {
			for _, item := range rawList {
				if str, ok := item.(string); ok && strings.TrimSpace(str) != "" {
					recipients = append(recipients, strings.TrimSpace(str))
				}
			}
		}
		var ch events.NotificationChannel
		if rule.Channel == models.AlertChannelEmail {
			ch = events.NotificationChannelEmail
		}
		payload := &events.NotificationPayload{
			NotificationID: uuid.New().String(),
			WorkspaceID:    rule.WorkspaceID,
			RecipientIDs:   recipients,
			Type:           "table_alert_triggered",
			Channel:        ch,
			Message:        fmt.Sprintf("Alert rule %q (%s) triggered on table %s (row %s, value %v)", rule.Name, rule.ConditionType, rule.TableInstanceID, ev.RowID, ev.NewValue),
		}
		return s.eventProducer.PublishNotification(ctx, payload)
	default:
		return nil
	}
}
