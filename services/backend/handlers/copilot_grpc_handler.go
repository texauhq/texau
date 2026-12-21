package handlers

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	stdErrors "errors"
	"fmt"
	"math"
	"strings"

	agentpb "github.com/texauhq/texau-v3-workflows/pkg/proto/agent"
	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/data"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	backendErrors "github.com/texauhq/texau-v3-workflows/services/backend/errors"
	"github.com/texauhq/texau-v3-workflows/services/backend/gateway/interfaces"
	"github.com/texauhq/texau-v3-workflows/services/backend/services"
	storageManager "github.com/texauhq/texau-v3-workflows/services/backend/storage"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// AgentCreditMetricKey is the quota metric used for copilot agent credit reservations.
// Matches the metric used by the workflow path so usage rolls up to the same Redis window.
const AgentCreditMetricKey = "credits"

// CopilotGRPCHandler implements the copilot gRPC services
// (TemplateService, FormulaService, ActionService, WaterfallService, IntegrationService, PromptService, ImportService, BillingService, CreditsService, CsvService).
type CopilotGRPCHandler struct {
	agentpb.UnimplementedTemplateServiceServer
	agentpb.UnimplementedFormulaServiceServer
	agentpb.UnimplementedActionServiceServer
	agentpb.UnimplementedWaterfallServiceServer
	agentpb.UnimplementedIntegrationServiceServer
	agentpb.UnimplementedPromptServiceServer
	agentpb.UnimplementedImportServiceServer
	agentpb.UnimplementedBillingServiceServer
	agentpb.UnimplementedCreditsServiceServer
	agentpb.UnimplementedCsvServiceServer
	service        services.Service
	formulaService services.FormulaService
	repo           data.RepositoryManager
	quota          interfaces.QuotaService
	logger         *clients.Logger
	storage        storageManager.StorageManager
}

// NewCopilotGRPCHandler creates a new copilot gRPC handler.
func NewCopilotGRPCHandler(
	service services.Service,
	formulaService services.FormulaService,
	repo data.RepositoryManager,
	quota interfaces.QuotaService,
	logger *clients.Logger,
	storage storageManager.StorageManager,
) *CopilotGRPCHandler {
	return &CopilotGRPCHandler{
		service:        service,
		formulaService: formulaService,
		repo:           repo,
		quota:          quota,
		logger:         logger,
		storage:        storage,
	}
}

// ---------------------------------------------------------------------------
// TemplateService
// ---------------------------------------------------------------------------

// ValidateTemplate validates a node structure before creation.
func (h *CopilotGRPCHandler) ValidateTemplate(ctx context.Context, req *agentpb.ValidateTemplateRequest) (*agentpb.ValidateTemplateResponse, error) {
	h.logger.Infof(ctx, "Copilot gRPC: ValidateTemplate (nodes=%d)", len(req.Nodes))

	nodes := pbNodesToDataNodes(req.Nodes)
	err := h.repo.ValidateTemplateOnSave(ctx, nodes)

	if err != nil {
		if vr, ok := err.(*data.ValidationResult); ok {
			pbErrors := make([]*agentpb.ValidationError, 0, len(vr.Errors))
			for _, e := range vr.Errors {
				pbErrors = append(pbErrors, &agentpb.ValidationError{
					Field:   e.Field,
					Message: e.Message,
				})
			}
			pbWarnings := make([]*agentpb.ValidationError, 0, len(vr.Warnings))
			for _, w := range vr.Warnings {
				pbWarnings = append(pbWarnings, &agentpb.ValidationError{
					Field:   w.Field,
					Message: w.Message,
				})
			}
			return &agentpb.ValidateTemplateResponse{
				IsValid:  false,
				Errors:   pbErrors,
				Warnings: pbWarnings,
			}, nil
		}
		h.logger.WithError(ctx, err).Error("ValidateTemplate failed")
		return &agentpb.ValidateTemplateResponse{
			IsValid: false,
			Errors: []*agentpb.ValidationError{
				{Field: "template", Message: err.Error()},
			},
		}, nil
	}

	return &agentpb.ValidateTemplateResponse{IsValid: true}, nil
}

// CreateTemplate creates a template from the copilot node structure.
// If any node has an inline prompt_config (no prompt_id), the prompt is created
// in the DB first and its ID is substituted before template creation.
func (h *CopilotGRPCHandler) CreateTemplate(ctx context.Context, req *agentpb.CreateTemplateRequest) (*agentpb.CreateTemplateResponse, error) {
	h.logger.Infof(ctx, "Copilot gRPC: CreateTemplate workspace=%s user=%s", req.WorkspaceId, req.UserId)
	if err := h.authorizeWorkspaceUser(ctx, req.WorkspaceId, req.OrganizationId, req.UserId, models.WorkspaceRoleEditor); err != nil {
		return nil, err
	}

	if err := h.repo.ValidateTemplateOnSave(ctx, pbNodesToDataNodes(req.Nodes)); err != nil {
		return &agentpb.CreateTemplateResponse{Success: false, Error: err.Error()}, nil
	}

	// Resolve inline prompt_config → prompt_id for AI nodes that have no prompt_id yet.
	if err := h.resolveInlinePrompts(ctx, req.Nodes, req.WorkspaceId, req.UserId); err != nil {
		h.logger.WithError(ctx, err).Warn("resolveInlinePrompts partial failure (continuing)")
	}

	// Convert protobuf nodes + metadata → JSON string for CreateTemplateWithPreview.
	yamlContent, err := nodesToYAML(req.Nodes, req.Metadata)
	if err != nil {
		h.logger.WithError(ctx, err).Error("Failed to convert nodes to YAML")
		return &agentpb.CreateTemplateResponse{Success: false, Error: err.Error()}, nil
	}

	createReq := &requests.CreateTemplateRequest{
		YAMLContent: yamlContent,
		WorkspaceID: req.WorkspaceId,
	}

	resp, err := h.service.CreateTemplateWithPreview(ctx, req.UserId, req.OrganizationId, createReq)
	if err != nil {
		h.logger.WithError(ctx, err).Error("CreateTemplateWithPreview failed")
		return &agentpb.CreateTemplateResponse{Success: false, Error: err.Error()}, nil
	}

	return &agentpb.CreateTemplateResponse{
		TemplateId: resp.TemplateID,
		Success:    true,
	}, nil
}

// resolveInlinePrompts iterates nodes and, for any processor node that carries
// a PromptConfig but no PromptId, creates the prompt in the DB and patches the node.
func (h *CopilotGRPCHandler) resolveInlinePrompts(ctx context.Context, nodes []*agentpb.NodeStructure, workspaceID, userID string) error {
	for _, n := range nodes {
		if n.ColumnConfig == nil {
			continue
		}
		cc := n.ColumnConfig
		if cc.PromptId != "" || cc.PromptConfig == nil {
			continue
		}
		pc := cc.PromptConfig

		// Build a CreatePromptRequest from the inline config.
		outputFormat := json.RawMessage(nil)
		if pc.OutputFormat != "" {
			outputFormat = json.RawMessage(pc.OutputFormat)
		}
		createReq := &requests.CreatePromptRequest{
			Name:               fmt.Sprintf("copilot-generated-%s", n.Id),
			ModelID:            pc.ModelId,
			UserPrompt:         pc.UserPrompt,
			SystemPrompt:       pc.SystemPrompt,
			OutputType:         pc.OutputType,
			OutputColumnFormat: outputFormat,
			Temperature:        pc.Temperature,
			MaxOutputTokens:    int(pc.MaxOutputTokens),
			MaxInputCharacter:  int(pc.MaxInputCharacter),
			IsPublic:           nil, // not set for copilot-generated prompts
		}

		promptResp, err := h.service.CreatePrompt(ctx, workspaceID, userID, createReq)
		if err != nil {
			h.logger.WithError(ctx, err).Warnf("Failed to create inline prompt for node %s", n.Id)
			continue
		}

		// Patch: set prompt_id and clear prompt_config so the template stores only the ID.
		cc.PromptId = promptResp.ID
		cc.PromptConfig = nil
		h.logger.Infof(ctx, "Created prompt %s for inline node %s", promptResp.ID, n.Id)
	}
	return nil
}

// GetTemplatePreview returns mock data preview for a template.
func (h *CopilotGRPCHandler) GetTemplatePreview(ctx context.Context, req *agentpb.GetTemplatePreviewRequest) (*agentpb.GetTemplatePreviewResponse, error) {
	h.logger.Infof(ctx, "Copilot gRPC: GetTemplatePreview template=%s", req.TemplateId)
	if err := h.authorizeWorkspace(ctx, req.WorkspaceId, "", "", models.WorkspaceRoleViewer); err != nil {
		return nil, err
	}

	resp, err := h.service.GetTemplatePreview(ctx, "", req.WorkspaceId, req.TemplateId)
	if err != nil {
		h.logger.WithError(ctx, err).Error("GetTemplatePreview failed")
		return &agentpb.GetTemplatePreviewResponse{}, nil
	}

	columns := make([]*agentpb.PreviewColumn, 0, len(resp.Columns))
	for _, col := range resp.Columns {
		columns = append(columns, &agentpb.PreviewColumn{
			Id:       col.ID,
			Name:     col.DisplayName,
			Type:     col.ColumnType,
			DataType: col.DataType,
		})
	}

	rows := extractPreviewRows(resp.TableData)

	return &agentpb.GetTemplatePreviewResponse{
		Columns: columns,
		Rows:    rows,
	}, nil
}

// CloneTemplate clones a template to create a real table.
func (h *CopilotGRPCHandler) CloneTemplate(ctx context.Context, req *agentpb.CloneTemplateRequest) (*agentpb.CloneTemplateResponse, error) {
	h.logger.Infof(ctx, "Copilot gRPC: CloneTemplate template=%s workspace=%s", req.TemplateId, req.WorkspaceId)
	if err := h.authorizeWorkspaceUser(ctx, req.WorkspaceId, req.OrganizationId, req.UserId, models.WorkspaceRoleEditor); err != nil {
		return nil, err
	}

	cloneReq := &requests.CloneTemplateRequest{
		WorkspaceID: req.WorkspaceId,
	}
	if req.TableName != "" {
		name := req.TableName
		cloneReq.Name = &name
	}

	resp, err := h.service.CloneTemplateToWorkflow(ctx, req.UserId, req.TemplateId, cloneReq)
	if err != nil {
		h.logger.WithError(ctx, err).Error("CloneTemplateToWorkflow failed")
		return &agentpb.CloneTemplateResponse{Success: false, Error: err.Error()}, nil
	}

	return &agentpb.CloneTemplateResponse{
		TableId: resp.TableInstanceID,
		Success: true,
	}, nil
}

// ---------------------------------------------------------------------------
// FormulaService
// ---------------------------------------------------------------------------

// GenerateFormula generates and validates a formula from natural language.
func (h *CopilotGRPCHandler) GenerateFormula(ctx context.Context, req *agentpb.GenerateFormulaRequest) (*agentpb.GenerateFormulaResponse, error) {
	h.logger.Infof(ctx, "Copilot gRPC: GenerateFormula table_instance_id=%s available_columns=%d", req.TableInstanceId, len(req.AvailableColumns))
	if err := h.authorizeWorkspace(ctx, req.WorkspaceId, "", "", models.WorkspaceRoleViewer); err != nil {
		return nil, err
	}

	resp, err := h.formulaService.GenerateFormula(ctx, &requests.GenerateFormulaRequest{
		Prompt:           req.Prompt,
		TableInstanceID:  req.TableInstanceId,
		AvailableColumns: req.AvailableColumns,
		Model:            req.Model,
		WorkspaceID:      req.WorkspaceId,
	})
	if err != nil {
		h.logger.WithError(ctx, err).Error("GenerateFormula failed")
		if isFormulaValidationError(err) {
			return nil, status.Error(codes.InvalidArgument, err.Error())
		}
		return nil, status.Error(codes.Internal, "failed to generate formula")
	}

	return &agentpb.GenerateFormulaResponse{
		Formula: resp.Formula,
	}, nil
}

func isFormulaValidationError(err error) bool {
	var domainErr *backendErrors.DomainError
	return stdErrors.As(err, &domainErr) && domainErr.Code == backendErrors.CodeValidationFailed
}

// ---------------------------------------------------------------------------
// ActionService
// ---------------------------------------------------------------------------

// GetActions queries actions with filters.
func (h *CopilotGRPCHandler) GetActions(ctx context.Context, req *agentpb.GetActionsRequest) (*agentpb.GetActionsResponse, error) {
	h.logger.Infof(ctx, "Copilot gRPC: GetActions search=%q categories=%v", req.Search, req.Categories)

	actReq := &requests.GetActionsRequest{
		PaginationQuery:   requests.PaginationQuery{Page: int(req.Page), Limit: int(req.Limit), Search: req.Search},
		Categories:        req.Categories,
		DataSemanticTypes: req.DataSemanticTypes,
	}

	actions, total, err := h.service.GetAllActions(ctx, actReq)
	if err != nil {
		h.logger.WithError(ctx, err).Error("GetAllActions failed")
		return &agentpb.GetActionsResponse{Total: 0}, nil
	}

	pbActions := make([]*agentpb.ActionInfo, 0, len(actions))
	for _, a := range actions {
		pbActions = append(pbActions, actionRegistryToProto(&a))
	}

	return &agentpb.GetActionsResponse{
		Actions: pbActions,
		Total:   int32(total),
	}, nil
}

// GetActionById returns a single action by ID.
func (h *CopilotGRPCHandler) GetActionById(ctx context.Context, req *agentpb.GetActionByIdRequest) (*agentpb.GetActionByIdResponse, error) {
	h.logger.Infof(ctx, "Copilot gRPC: GetActionById id=%s", req.Id)

	action, err := h.service.GetActionByID(ctx, req.Id)
	if err != nil {
		h.logger.WithError(ctx, err).Error("GetActionByID failed")
		return &agentpb.GetActionByIdResponse{}, nil
	}

	return &agentpb.GetActionByIdResponse{
		Action: actionRegistryToProto(action),
	}, nil
}

// ---------------------------------------------------------------------------
// WaterfallService
// ---------------------------------------------------------------------------

// GetWaterfallTemplates returns all waterfall templates (simplified for copilot).
func (h *CopilotGRPCHandler) GetWaterfallTemplates(ctx context.Context, _ *agentpb.GetWaterfallTemplatesRequest) (*agentpb.GetWaterfallTemplatesResponse, error) {
	h.logger.Info(ctx, "Copilot gRPC: GetWaterfallTemplates")

	req := &requests.GetWaterfallTemplatesRequest{}
	isActive := true
	req.IsActive = &isActive
	req.Limit = 100

	resp, err := h.service.GetWaterfallTemplates(ctx, "", req)
	if err != nil {
		h.logger.WithError(ctx, err).Error("GetWaterfallTemplates failed")
		return &agentpb.GetWaterfallTemplatesResponse{}, nil
	}

	templates := make([]*agentpb.WaterfallTemplateInfo, 0, len(resp.Data))
	for _, t := range resp.Data {
		outputType := ""
		if t.Category != nil {
			outputType = *t.Category
		}
		creditCost := int32(0)
		if t.CreditCostEstimate != nil {
			creditCost = creditsPtrToInt32(t.CreditCostEstimate)
		}
		templates = append(templates, &agentpb.WaterfallTemplateInfo{
			Id:                 t.ID,
			Name:               t.TemplateName,
			OutputType:         outputType,
			ProviderActionIds:  t.ActionSequence,
			CreditCostEstimate: creditCost,
		})
	}

	return &agentpb.GetWaterfallTemplatesResponse{
		Templates: templates,
	}, nil
}

// ---------------------------------------------------------------------------
// IntegrationService
// ---------------------------------------------------------------------------

// CheckIntegrationStatus returns which of the given package keys are connected
// (have an active, verified WorkspaceApiKey) for the given workspace.
func (h *CopilotGRPCHandler) CheckIntegrationStatus(ctx context.Context, req *agentpb.CheckIntegrationRequest) (*agentpb.CheckIntegrationResponse, error) {
	h.logger.Infof(ctx, "Copilot gRPC: CheckIntegrationStatus workspace=%s packages=%v", req.WorkspaceId, req.PackageKeys)

	connected := make(map[string]bool, len(req.PackageKeys))
	for _, pk := range req.PackageKeys {
		connected[pk] = false
	}

	if len(req.PackageKeys) == 0 || req.WorkspaceId == "" {
		return &agentpb.CheckIntegrationResponse{Connected: connected}, nil
	}
	if err := h.authorizeWorkspace(ctx, req.WorkspaceId, "", "", models.WorkspaceRoleViewer); err != nil {
		return nil, err
	}

	// Fetch all connections for this workspace in one call, then filter by packageKey.
	connectionsResp, err := h.service.GetIntegrationConnections(ctx, req.WorkspaceId, "")
	if err != nil {
		h.logger.WithError(ctx, err).Warn("CheckIntegrationStatus: GetIntegrationConnections failed")
		return &agentpb.CheckIntegrationResponse{Connected: connected}, nil
	}

	// Build packageKey → isConnected map using the connection's package key.
	for _, conn := range connectionsResp.Data {
		if !conn.IsActive {
			continue
		}
		if conn.VerificationStatus != "" && conn.VerificationStatus != models.VerificationStatusVerified {
			continue
		}
		if conn.PackageKey == "" {
			continue
		}
		// Mark as connected if this packageKey was requested.
		if _, requested := connected[conn.PackageKey]; requested {
			connected[conn.PackageKey] = true
		}
	}

	return &agentpb.CheckIntegrationResponse{Connected: connected}, nil
}

// GetWorkspaceIntegrationConnections returns ALL integration connections for a workspace,
// mapped as packageKey → isConnected. Used by the Python agent's provider registry
// to check integration status without knowing package keys upfront.
func (h *CopilotGRPCHandler) GetWorkspaceIntegrationConnections(ctx context.Context, req *agentpb.GetConnectionsRequest) (*agentpb.GetConnectionsResponse, error) {
	h.logger.Infof(ctx, "Copilot gRPC: GetWorkspaceIntegrationConnections workspace=%s", req.WorkspaceId)

	if req.WorkspaceId == "" {
		return &agentpb.GetConnectionsResponse{}, nil
	}
	if err := h.authorizeWorkspace(ctx, req.WorkspaceId, "", "", models.WorkspaceRoleViewer); err != nil {
		return nil, err
	}

	connectionsResp, err := h.service.GetIntegrationConnections(ctx, req.WorkspaceId, "")
	if err != nil {
		h.logger.WithError(ctx, err).Warn("GetWorkspaceIntegrationConnections: GetIntegrationConnections failed")
		return &agentpb.GetConnectionsResponse{}, nil
	}

	// Deduplicate by packageKey — keep true if any connection for that key is active+verified
	seen := make(map[string]*agentpb.WorkspaceConnection)
	for _, conn := range connectionsResp.Data {
		if conn.PackageKey == "" {
			continue
		}
		existing, ok := seen[conn.PackageKey]
		if !ok {
			seen[conn.PackageKey] = &agentpb.WorkspaceConnection{
				PackageKey:  conn.PackageKey,
				DisplayName: conn.ProviderName,
				IsConnected: false,
			}
			existing = seen[conn.PackageKey]
		}
		if conn.IsActive && (conn.VerificationStatus == "" || conn.VerificationStatus == models.VerificationStatusVerified) {
			existing.IsConnected = true
		}
	}

	connections := make([]*agentpb.WorkspaceConnection, 0, len(seen))
	for _, c := range seen {
		connections = append(connections, c)
	}

	return &agentpb.GetConnectionsResponse{Connections: connections}, nil
}

// ---------------------------------------------------------------------------
// PromptService
// ---------------------------------------------------------------------------

// SearchPrompts searches prompts available to a workspace.
func (h *CopilotGRPCHandler) SearchPrompts(ctx context.Context, req *agentpb.SearchPromptsRequest) (*agentpb.SearchPromptsResponse, error) {
	h.logger.Infof(ctx, "Copilot gRPC: SearchPrompts workspace=%s search=%q", req.WorkspaceId, req.Search)
	if err := h.authorizeWorkspace(ctx, req.WorkspaceId, "", "", models.WorkspaceRoleViewer); err != nil {
		return nil, err
	}

	limit := int(req.Limit)
	if limit <= 0 {
		limit = 10
	}

	promptsResp, err := h.service.GetPromptsByWorkspace(ctx, req.WorkspaceId, "", &requests.ListPromptsQuery{
		Search: req.Search,
		Limit:  limit,
		Page:   1,
	})
	if err != nil {
		h.logger.WithError(ctx, err).Warn("SearchPrompts failed")
		return &agentpb.SearchPromptsResponse{}, nil
	}

	pbPrompts := make([]*agentpb.PromptInfo, 0, len(promptsResp.Data))
	for _, p := range promptsResp.Data {
		pbPrompts = append(pbPrompts, &agentpb.PromptInfo{
			Id:                 p.ID,
			Name:               p.Name,
			Description:        p.Description,
			OutputType:         p.OutputType,
			OutputFormat:       "",
			CreditCostEstimate: creditsToInt32(p.CreditCostEstimate),
		})
	}

	return &agentpb.SearchPromptsResponse{Prompts: pbPrompts}, nil
}

// GetAIModels returns all active AI models available for prompt columns.
func (h *CopilotGRPCHandler) GetAIModels(ctx context.Context, _ *agentpb.GetAIModelsRequest) (*agentpb.GetAIModelsResponse, error) {
	h.logger.Info(ctx, "Copilot gRPC: GetAIModels")

	modelsResp, err := h.service.GetAllActiveAIModels(ctx)
	if err != nil {
		h.logger.WithError(ctx, err).Warn("GetAIModels failed")
		return &agentpb.GetAIModelsResponse{}, nil
	}

	pbModels := make([]*agentpb.AIModelInfo, 0, len(modelsResp.Data))
	for _, m := range modelsResp.Data {
		pbModels = append(pbModels, &agentpb.AIModelInfo{
			Id:                m.ID,
			Name:              m.Name,
			MaxOutputTokens:   int32(m.MaxOutputTokens),
			MaxInputCharacter: int32(m.MaxInputCharacter),
		})
	}

	return &agentpb.GetAIModelsResponse{Models: pbModels}, nil
}

// GetWorkspaceEntitlements returns entitlement flags for a workspace based on its subscription plan.
func (h *CopilotGRPCHandler) GetWorkspaceEntitlements(ctx context.Context, req *agentpb.WorkspaceEntitlementsRequest) (*agentpb.WorkspaceEntitlementsResponse, error) {
	h.logger.Infof(ctx, "Copilot gRPC: GetWorkspaceEntitlements workspace=%s", req.WorkspaceId)
	if err := h.authorizeWorkspace(ctx, req.WorkspaceId, "", "", models.WorkspaceRoleViewer); err != nil {
		return nil, err
	}

	if req.WorkspaceId == "" {
		return nil, status.Error(codes.InvalidArgument, "workspace_id is required")
	}

	// Query workspace entitlements from database
	ent, err := h.repo.GetWorkspaceEntitlement(ctx, req.WorkspaceId)
	if err != nil {
		h.logger.WithError(ctx, err).Errorf("GetWorkspaceEntitlements: DB query failed for workspace=%s: %v", req.WorkspaceId, err)
		// Return restrictive defaults on error (assume Solo plan)
		h.logger.Warnf(ctx, "GetWorkspaceEntitlements: falling back to restrictive defaults (crm=false, webhook=false, premium=false) for workspace=%s due to DB error", req.WorkspaceId)
		return &agentpb.WorkspaceEntitlementsResponse{
			CrmOutgoingEnabled:     false,
			WebhookOutgoingEnabled: false,
			AiModelsPremium:        false,
			WebSearchEnabled:       false,
			PlanKey:                "unknown",
		}, nil
	}

	if ent == nil {
		// No entitlements found - return restrictive defaults (assume Solo plan)
		h.logger.Warnf(ctx, "GetWorkspaceEntitlements: workspace=%s has NO entitlement record in DB, falling back to restrictive defaults (crm=false, webhook=false, premium=false)", req.WorkspaceId)
		return &agentpb.WorkspaceEntitlementsResponse{
			CrmOutgoingEnabled:     false,
			WebhookOutgoingEnabled: false,
			AiModelsPremium:        false,
			WebSearchEnabled:       false,
			PlanKey:                "unknown",
		}, nil
	}

	// Map database entitlements to response
	// crmSyncDirection: "one_way" (incoming only) | "two_way" (incoming + outgoing)
	// outboundSyncDirection: "one_way" (incoming webhook only) | "two_way" (incoming + outgoing webhooks)
	crmOutgoingEnabled := ent.CrmSyncDirection == "two_way"
	webhookOutgoingEnabled := ent.OutboundSyncDirection == "two_way"
	aiModelsPremium := ent.AIModelsPremium
	webSearchEnabled := ent.AIModelsPremium // web_search tied to premium AI tier

	// If PlanKey is empty but SourcePlanID exists, fetch plan key from Plan table
	planKey := ent.PlanKey
	if planKey == "" && ent.SourcePlanID != nil && *ent.SourcePlanID != "" {
		plan, planErr := h.repo.GetPlanByID(ctx, *ent.SourcePlanID)
		if planErr != nil {
			h.logger.WithError(ctx, planErr).Warnf("GetWorkspaceEntitlements: failed to fetch plan by SourcePlanID=%s, using empty plan_key", *ent.SourcePlanID)
		} else if plan != nil {
			planKey = plan.Key
			h.logger.Infof(ctx, "GetWorkspaceEntitlements: resolved plan_key from SourcePlanID=%s → key=%s", *ent.SourcePlanID, planKey)
		}
	}

	h.logger.Infof(ctx, "GetWorkspaceEntitlements: workspace=%s plan=%s crm=%v webhook=%v premium=%v",
		req.WorkspaceId, planKey, crmOutgoingEnabled, webhookOutgoingEnabled, aiModelsPremium)

	return &agentpb.WorkspaceEntitlementsResponse{
		CrmOutgoingEnabled:     crmOutgoingEnabled,
		WebhookOutgoingEnabled: webhookOutgoingEnabled,
		AiModelsPremium:        aiModelsPremium,
		WebSearchEnabled:       webSearchEnabled,
		PlanKey:                planKey,
	}, nil
}

// CreatePrompt creates a new AI prompt in the workspace via gRPC.
func (h *CopilotGRPCHandler) CreatePrompt(ctx context.Context, req *agentpb.CreatePromptRequest) (*agentpb.CreatePromptResponse, error) {
	h.logger.Infof(ctx, "Copilot gRPC: CreatePrompt workspace=%s name=%q", req.WorkspaceId, req.Name)
	if err := h.authorizeWorkspaceUser(ctx, req.WorkspaceId, "", req.UserId, models.WorkspaceRoleEditor); err != nil {
		return nil, err
	}

	outputFormat := json.RawMessage(nil)
	if req.OutputFormat != "" {
		outputFormat = json.RawMessage(req.OutputFormat)
	}
	createReq := &requests.CreatePromptRequest{
		Name:               req.Name,
		Description:        req.Description,
		ModelID:            req.ModelId,
		UserPrompt:         req.UserPrompt,
		SystemPrompt:       req.SystemPrompt,
		OutputType:         req.OutputType,
		OutputColumnFormat: outputFormat,
		Temperature:        req.Temperature,
		MaxOutputTokens:    int(req.MaxOutputTokens),
		MaxInputCharacter:  int(req.MaxInputCharacter),
	}
	promptResp, err := h.service.CreatePrompt(ctx, req.WorkspaceId, req.UserId, createReq)
	if err != nil {
		h.logger.WithError(ctx, err).Error("CreatePrompt failed")
		return &agentpb.CreatePromptResponse{Success: false, Error: err.Error()}, nil
	}
	return &agentpb.CreatePromptResponse{
		Id:      promptResp.ID,
		Success: true,
	}, nil
}

// ---------------------------------------------------------------------------
// ImportService
// ---------------------------------------------------------------------------

// ImportCSVToTable triggers a CSV import into an existing table.
// It auto-matches CSV column names to table column names, then enqueues an async import job.
func (h *CopilotGRPCHandler) ImportCSVToTable(ctx context.Context, req *agentpb.ImportCSVToTableRequest) (*agentpb.ImportCSVToTableResponse, error) {
	h.logger.Infof(ctx, "Copilot gRPC: ImportCSVToTable table=%s file=%s workspace=%s columns=%d",
		req.TableId, req.FileId, req.WorkspaceId, len(req.CsvColumns))

	if req.TableId == "" || req.FileId == "" || req.WorkspaceId == "" {
		return &agentpb.ImportCSVToTableResponse{
			Success: false,
			Error:   "table_id, file_id, and workspace_id are required",
		}, nil
	}
	if err := h.authorizeWorkspaceUser(ctx, req.WorkspaceId, "", req.UserId, models.WorkspaceRoleEditor); err != nil {
		return nil, err
	}

	// Fetch the table with its columns so we can match CSV column names to column IDs.
	table, err := h.repo.GetTableByIDWithColumns(ctx, req.TableId, req.WorkspaceId)
	if err != nil {
		h.logger.Infof(ctx, "ImportCSVToTable: failed to fetch table %s: %v", req.TableId, err)
		return &agentpb.ImportCSVToTableResponse{
			Success: false,
			Error:   fmt.Sprintf("failed to fetch table: %v", err),
		}, nil
	}

	// Build a lookup map: normalized column name → TableColumn.
	// Normalization matches what the template converter produces: lowercase + underscores.
	normalize := func(s string) string {
		return strings.ToLower(strings.ReplaceAll(s, " ", "_"))
	}
	colByNormalizedName := make(map[string]*models.TableColumn, len(table.Columns))
	colByDisplayName := make(map[string]*models.TableColumn, len(table.Columns))
	for i := range table.Columns {
		col := &table.Columns[i]
		colByNormalizedName[normalize(col.ColumnName)] = col
		colByDisplayName[strings.ToLower(col.DisplayName)] = col
	}

	// Match each CSV column to an existing table column.
	// Only include matched columns — we never create new columns here since
	// the table already has exactly the columns from the template.
	var columnMappings []requests.ColumnMapping
	for _, csvCol := range req.CsvColumns {
		var matched *models.TableColumn

		// Try normalized column name first (e.g. "Linkedin Url" → "linkedin_url")
		if col, ok := colByNormalizedName[normalize(csvCol)]; ok {
			matched = col
		} else if col, ok := colByDisplayName[strings.ToLower(csvCol)]; ok {
			// Fall back to display name match
			matched = col
		}

		if matched != nil {
			colID := matched.ID
			columnMappings = append(columnMappings, requests.ColumnMapping{
				CSVColumn:     csvCol,
				TableColumnID: &colID,
				DataType:      &matched.DataType,
			})
		}
	}

	if len(columnMappings) == 0 {
		h.logger.Infof(ctx, "ImportCSVToTable: no CSV columns matched table columns — skipping import")
		return &agentpb.ImportCSVToTableResponse{
			Success: false,
			Error:   "no CSV columns could be matched to table columns",
		}, nil
	}

	h.logger.Infof(ctx, "ImportCSVToTable: matched %d/%d CSV columns to table columns",
		len(columnMappings), len(req.CsvColumns))

	// Enqueue the import job using the existing import service.
	targetTableID := req.TableId
	importReq := &requests.CreateImportRequest{
		FileID:         req.FileId,
		WorkspaceID:    req.WorkspaceId,
		TargetTableID:  &targetTableID,
		ColumnMappings: columnMappings,
	}

	result, err := h.service.EnqueueImportJob(ctx, importReq, req.UserId)
	if err != nil {
		h.logger.Infof(ctx, "ImportCSVToTable: EnqueueImportJob failed: %v", err)
		return &agentpb.ImportCSVToTableResponse{
			Success: false,
			Error:   fmt.Sprintf("failed to enqueue import: %v", err),
		}, nil
	}

	importJobID := ""
	if result != nil && result.TableID != nil {
		importJobID = *result.TableID
	}

	h.logger.Infof(ctx, "ImportCSVToTable: import enqueued (table=%s, matched=%d columns)",
		req.TableId, len(columnMappings))

	return &agentpb.ImportCSVToTableResponse{
		ImportJobId: importJobID,
		Success:     true,
		Error:       "",
	}, nil
}

// ---------------------------------------------------------------------------
// CsvService
// ---------------------------------------------------------------------------

const maxCsvRowsReturned = 10_000

// isValidWorkspaceFileID reports whether fileID is a CSV upload key owned by workspaceID.
func isValidWorkspaceFileID(workspaceID, fileID string) bool {
	return services.IsImportUploadKey(workspaceID, fileID)
}

// GetCsvRows downloads a CSV file from S3 and returns all data rows keyed by column header name.
func (h *CopilotGRPCHandler) GetCsvRows(ctx context.Context, req *agentpb.GetCsvRowsRequest) (*agentpb.GetCsvRowsResponse, error) {
	h.logger.Infof(ctx, "Copilot gRPC: GetCsvRows file=%s workspace=%s", req.FileId, req.WorkspaceId)

	if req.FileId == "" || req.WorkspaceId == "" {
		return &agentpb.GetCsvRowsResponse{
			Success: false,
			Error:   "file_id and workspace_id are required",
		}, nil
	}
	if err := h.authorizeWorkspace(ctx, req.WorkspaceId, "", "", models.WorkspaceRoleViewer); err != nil {
		return nil, err
	}

	// Authorization: file_id must be scoped to the workspace (path starts with workspace_id/)
	// and must not contain traversal segments.
	// Files are stored under {workspaceID}/{date}/{uuid}_{filename} at upload time.
	if !isValidWorkspaceFileID(req.WorkspaceId, req.FileId) {
		h.logger.Infof(ctx, "GetCsvRows: file %s does not belong to workspace %s", req.FileId, req.WorkspaceId)
		return &agentpb.GetCsvRowsResponse{
			Success: false,
			Error:   "unauthorized",
		}, nil
	}

	csvData, err := h.storage.Download(ctx, req.FileId)
	if err != nil {
		h.logger.WithError(ctx, err).Errorf("GetCsvRows: failed to download file %s", req.FileId)
		return &agentpb.GetCsvRowsResponse{
			Success: false,
			Error:   "file not found",
		}, nil
	}

	reader := csv.NewReader(bytes.NewReader(csvData))
	headers, err := reader.Read()
	if err != nil {
		return &agentpb.GetCsvRowsResponse{
			Success: false,
			Error:   fmt.Sprintf("failed to parse CSV headers: %v", err),
		}, nil
	}

	records, err := reader.ReadAll()
	if err != nil {
		return &agentpb.GetCsvRowsResponse{
			Success: false,
			Error:   fmt.Sprintf("failed to parse CSV rows: %v", err),
		}, nil
	}

	if len(records) > maxCsvRowsReturned {
		records = records[:maxCsvRowsReturned]
	}

	rows := make([]*agentpb.CsvRow, 0, len(records))
	for _, record := range records {
		cells := make(map[string]string, len(headers))
		for i, header := range headers {
			if i < len(record) {
				cells[header] = record[i]
			}
		}
		rows = append(rows, &agentpb.CsvRow{Cells: cells})
	}

	h.logger.Infof(ctx, "GetCsvRows: returning %d rows from file %s", len(rows), req.FileId)

	return &agentpb.GetCsvRowsResponse{
		Rows:          rows,
		TotalRowCount: int32(len(rows)),
		Success:       true,
	}, nil
}

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

// pbNodesToDataNodes converts protobuf NodeStructure messages to data.Node slices
// for use with the template validator. Handles all column types including
// webhook (datasource/out), formula (derived), and AI prompt (processor) nodes.
func pbNodesToDataNodes(pbNodes []*agentpb.NodeStructure) []data.Node {
	nodes := make([]data.Node, 0, len(pbNodes))
	for _, n := range pbNodes {
		node := data.Node{
			ID:               n.Id,
			Name:             n.Name,
			Type:             n.Type,
			IsInput:          n.IsInput,
			DataType:         n.DataType,
			DataSemanticType: n.DataSemanticType,
		}
		if n.ColumnConfig != nil {
			cc := &data.ColumnConfig{
				WaterfallTemplateID: n.ColumnConfig.WaterfallTemplateId,
				PromptID:            n.ColumnConfig.PromptId,
				InputMapping:        n.ColumnConfig.InputMapping,
				OutputMapping:       n.ColumnConfig.OutputMapping,
				Formula:             n.ColumnConfig.Formula,
			}
			if n.ColumnConfig.ActionId != "" {
				actionID := n.ColumnConfig.ActionId
				cc.ActionID = &actionID
			}
			// Webhook configs for datasource/out nodes
			cc.Type = copilotColumnConfigType(n.ColumnConfig)
			if n.ColumnConfig.Webhook != nil {
				cc.Webhook = pbWebhookToDataWebhookConfig(n.ColumnConfig.Webhook)
			}
			if n.ColumnConfig.OutConfigWebhook != nil {
				cc.OutConfigWebhook = pbWebhookToDataWebhookConfig(n.ColumnConfig.OutConfigWebhook)
			}
			// Inline prompt config for AI column nodes (no saved prompt_id)
			if n.ColumnConfig.PromptConfig != nil {
				cc.PromptConfig = &data.PromptConfig{
					ModelID:           n.ColumnConfig.PromptConfig.ModelId,
					UserPrompt:        n.ColumnConfig.PromptConfig.UserPrompt,
					SystemPrompt:      n.ColumnConfig.PromptConfig.SystemPrompt,
					OutputType:        n.ColumnConfig.PromptConfig.OutputType,
					OutputFormat:      n.ColumnConfig.PromptConfig.OutputFormat,
					Temperature:       n.ColumnConfig.PromptConfig.Temperature,
					MaxOutputTokens:   int(n.ColumnConfig.PromptConfig.MaxOutputTokens),
					MaxInputCharacter: int(n.ColumnConfig.PromptConfig.MaxInputCharacter),
				}
			}
			// Selected output fields
			if len(n.ColumnConfig.SelectedOutputFields) > 0 {
				cc.SelectedOutputFields = n.ColumnConfig.SelectedOutputFields
			}
			node.ColumnConfig = cc
		}
		node.RunSettings = canonicalCopilotRunSettings(n)
		nodes = append(nodes, node)
	}
	return nodes
}

func copilotColumnConfigType(config *agentpb.ColumnConfig) string {
	if config.Webhook != nil || config.OutConfigWebhook != nil {
		return "webhook"
	}
	return ""
}

// canonicalCopilotRunSettings folds all supported edge declarations into the
// run_settings.depends_on field shared by template validation, layout, and cloning.
func canonicalCopilotRunSettings(node *agentpb.NodeStructure) *data.RunSettings {
	top := node.GetRunSettings()
	nested := node.GetColumnConfig().GetRunSettings()
	if top == nil && nested == nil && len(node.GetDependencies()) == 0 {
		return nil
	}

	selected := top
	if selected == nil {
		selected = nested
	}
	settings := &data.RunSettings{
		AutoTrigger:    selected.GetAutoTrigger(),
		DependsOn:      distinctCopilotEdges(top.GetDependsOn(), nested.GetDependsOn(), node.GetDependencies()),
		TriggerColumns: distinctCopilotEdges(top.GetTriggerColumns(), nested.GetTriggerColumns()),
	}
	settings.DependsOn = distinctCopilotEdges(settings.DependsOn, settings.TriggerColumns)
	if condition := selected.GetRunConditions(); condition != "" && condition != "null" {
		settings.RunConditions = condition
	}
	return settings
}

func distinctCopilotEdges(groups ...[]string) []string {
	edges := []string{}
	seen := map[string]bool{}
	for _, group := range groups {
		for _, edge := range group {
			if !seen[edge] {
				edges = append(edges, edge)
				seen[edge] = true
			}
		}
	}
	return edges
}

// pbWebhookToDataWebhookConfig converts a proto WebhookConfig to a data.WebhookConfig struct.
func pbWebhookToDataWebhookConfig(wc *agentpb.WebhookConfig) *data.WebhookConfig {
	if wc == nil {
		return nil
	}
	result := &data.WebhookConfig{
		IsActive:         wc.IsActive,
		URL:              wc.Url,
		Method:           wc.Method,
		ValidationSchema: wc.ValidationSchema,
	}
	if wc.Auth != nil {
		result.Auth = &data.WebhookAuth{
			Type:        wc.Auth.Type,
			HmacKeyName: wc.Auth.HmacKeyName,
			ApiKeyName:  wc.Auth.ApiKeyName,
		}
	}
	if wc.Event != nil {
		result.Event = &data.WebhookEvent{
			EventType: wc.Event.EventType,
			UpsertKey: wc.Event.UpsertKey,
		}
	}
	if len(wc.BodyMapping) > 0 {
		bodyMapping := make(map[string]interface{}, len(wc.BodyMapping))
		for k, v := range wc.BodyMapping {
			bodyMapping[k] = v
		}
		result.BodyMapping = bodyMapping
	}
	return result
}

// nodesToYAML converts protobuf nodes and metadata into a JSON string
// (YAML-compatible) for CreateTemplateWithPreview.
// Handles all column types: static, processor (action/waterfall/AI), derived, datasource, out.
func nodesToYAML(pbNodes []*agentpb.NodeStructure, meta *agentpb.TemplateMetadata) (string, error) {
	nodesSlice := make([]map[string]interface{}, 0, len(pbNodes))
	for _, n := range pbNodes {
		node := map[string]interface{}{
			"id":                 n.Id,
			"name":               n.Name,
			"type":               n.Type,
			"is_input":           n.IsInput,
			"data_type":          n.DataType,
			"data_semantic_type": n.DataSemanticType,
		}
		if n.ColumnConfig != nil {
			cc := map[string]interface{}{}
			if n.ColumnConfig.ActionId != "" {
				cc["action_id"] = n.ColumnConfig.ActionId
			}
			if len(n.ColumnConfig.InputMapping) > 0 {
				cc["input_mapping"] = n.ColumnConfig.InputMapping
			}
			if len(n.ColumnConfig.OutputMapping) > 0 {
				cc["output_mapping"] = n.ColumnConfig.OutputMapping
			}
			if len(n.ColumnConfig.SelectedOutputFields) > 0 {
				cc["selected_output_fields"] = n.ColumnConfig.SelectedOutputFields
			}
			if n.ColumnConfig.Formula != "" {
				cc["formula"] = n.ColumnConfig.Formula
			}
			if n.ColumnConfig.WaterfallTemplateId != "" {
				cc["waterfall_template_id"] = n.ColumnConfig.WaterfallTemplateId
			}
			if n.ColumnConfig.PromptId != "" {
				cc["prompt_id"] = n.ColumnConfig.PromptId
			}
			// Webhook configs (datasource / out nodes)
			if configType := copilotColumnConfigType(n.ColumnConfig); configType != "" {
				cc["type"] = configType
			}
			if n.ColumnConfig.Webhook != nil {
				cc["webhook"] = pbWebhookConfigToMap(n.ColumnConfig.Webhook)
			}
			if n.ColumnConfig.OutConfigWebhook != nil {
				cc["out_config_webhook"] = pbWebhookConfigToMap(n.ColumnConfig.OutConfigWebhook)
			}
			if len(cc) > 0 {
				node["column_config"] = cc
			}
		}
		if settings := canonicalCopilotRunSettings(n); settings != nil {
			node["run_settings"] = settings
		}
		nodesSlice = append(nodesSlice, node)
	}

	metadata := map[string]interface{}{}
	if meta != nil {
		metadata["name"] = meta.Name
		if meta.Description != "" {
			metadata["description"] = meta.Description
		}
		if meta.Category != "" {
			metadata["category"] = meta.Category
		}
		if meta.UseCase != "" {
			metadata["use_case"] = meta.UseCase
		}
		if len(meta.Tags) > 0 {
			metadata["tags"] = meta.Tags
		}
		if meta.CreditCostEstimate > 0 {
			metadata["credit_cost_estimate"] = meta.CreditCostEstimate
		}
	}

	templateMap := map[string]interface{}{
		"nodes":    nodesSlice,
		"metadata": metadata,
	}

	// JSON is a valid YAML superset; the service's parseYAMLToJSON handles it.
	jsonBytes, err := json.Marshal(templateMap)
	if err != nil {
		return "", fmt.Errorf("failed to marshal template to JSON: %w", err)
	}
	return string(jsonBytes), nil
}

// pbWebhookConfigToMap converts a proto WebhookConfig to a plain map for YAML serialization.
func pbWebhookConfigToMap(wc *agentpb.WebhookConfig) map[string]interface{} {
	if wc == nil {
		return nil
	}
	result := map[string]interface{}{
		"isActive":     wc.IsActive,
		"body_mapping": wc.BodyMapping,
	}
	if wc.Url != "" {
		result["url"] = wc.Url
	}
	if wc.Method != "" {
		result["method"] = wc.Method
	}
	if wc.ValidationSchema != "" {
		result["validation_schema"] = wc.ValidationSchema
	}
	if wc.Auth != nil {
		auth := map[string]interface{}{"type": wc.Auth.Type}
		if wc.Auth.HmacKeyName != "" {
			auth["hmac_key_name"] = wc.Auth.HmacKeyName
		}
		if wc.Auth.ApiKeyName != "" {
			auth["api_key_name"] = wc.Auth.ApiKeyName
		}
		result["auth"] = auth
	}
	if wc.Event != nil {
		event := map[string]interface{}{"event_type": wc.Event.EventType}
		if len(wc.Event.UpsertKey) > 0 {
			event["upsert_key"] = wc.Event.UpsertKey
		}
		result["event"] = event
	}
	return result
}

// actionRegistryToProto converts a models.ActionRegistry to a protobuf ActionInfo.
func actionRegistryToProto(a *models.ActionRegistry) *agentpb.ActionInfo {
	info := &agentpb.ActionInfo{
		Id:          a.ID,
		DisplayName: a.DisplayName,
		IsActive:    a.IsActive,
	}
	if a.Description != nil {
		info.Description = *a.Description
	}
	if a.Package != nil {
		info.PackageKey = a.Package.PackageKey
		info.PackageDisplayName = a.Package.DisplayName
		if a.Package.IconURL != nil {
			info.PackageIconUrl = *a.Package.IconURL
		}
	}
	if len(a.InputParameterSchema) > 0 {
		info.InputParameterSchema = string(a.InputParameterSchema)
	}
	if len(a.OutputParameterSchema) > 0 {
		info.OutputParameterSchema = string(a.OutputParameterSchema)
	}
	return info
}

// extractPreviewRows extracts rows from the TableData map returned by GetTemplatePreview.
func extractPreviewRows(tableData map[string]interface{}) []*agentpb.PreviewRow {
	if tableData == nil {
		return nil
	}
	dataSlice, ok := tableData["data"]
	if !ok {
		return nil
	}
	rows, ok := dataSlice.([]interface{})
	if !ok {
		return nil
	}

	pbRows := make([]*agentpb.PreviewRow, 0, len(rows))
	for _, row := range rows {
		rowMap, ok := row.(map[string]interface{})
		if !ok {
			continue
		}
		cells := make(map[string]string)
		for k, v := range rowMap {
			cells[k] = fmt.Sprintf("%v", v)
		}
		pbRows = append(pbRows, &agentpb.PreviewRow{Cells: cells})
	}
	return pbRows
}

func creditsPtrToInt32(value *float64) int32 {
	if value == nil {
		return 0
	}
	return creditsToInt32(*value)
}

const milicreditsPerCredit = 1000

func creditsToInt32(value float64) int32 {
	if value <= 0 {
		return 0
	}
	// Convert display credits to milicredits (proto expects int32 units).
	milicredits := math.Round(value * milicreditsPerCredit)
	if milicredits > math.MaxInt32 {
		return math.MaxInt32
	}
	return int32(milicredits)
}

// ---------------------------------------------------------------------------
// CreditsService
// ---------------------------------------------------------------------------

// ReserveCredits reserves the estimated upper-bound credits for a copilot plan run.
// The agent must call FinalizeCredits with the same job_id when execution completes.
func (h *CopilotGRPCHandler) ReserveCredits(ctx context.Context, req *agentpb.ReserveCreditsRequest) (*agentpb.ReserveCreditsResponse, error) {
	if h.quota == nil {
		return &agentpb.ReserveCreditsResponse{Error: "quota service unavailable"}, nil
	}
	if req.WorkspaceId == "" || req.OrganizationId == "" || req.JobId == "" {
		return &agentpb.ReserveCreditsResponse{Error: "workspace_id, organization_id and job_id are required"}, nil
	}
	if err := h.authorizeWorkspace(ctx, req.WorkspaceId, req.OrganizationId, "", models.WorkspaceRoleViewer); err != nil {
		return nil, err
	}
	if req.EstimatedCredits <= 0 {
		return &agentpb.ReserveCreditsResponse{Error: "estimated_credits must be > 0"}, nil
	}
	if req.Fingerprint == "" {
		return &agentpb.ReserveCreditsResponse{Error: "fingerprint is required"}, nil
	}

	// totalCells=1 so finalize/cancel passes the processedCells guard without per-cell tracking.
	decision, err := h.quota.TrackQuotaInitiate(
		ctx,
		req.OrganizationId,
		req.WorkspaceId,
		AgentCreditMetricKey,
		req.JobId,
		int(req.EstimatedCredits),
		req.Fingerprint,
		1,
	)
	if err != nil {
		h.logger.WithError(ctx, err).WithFields(map[string]interface{}{
			"workspace_id": req.WorkspaceId,
			"job_id":       req.JobId,
		}).Error("Copilot ReserveCredits failed")
		return &agentpb.ReserveCreditsResponse{Error: err.Error()}, nil
	}

	h.logger.WithFields(ctx, map[string]interface{}{
		"workspace_id":      req.WorkspaceId,
		"job_id":            req.JobId,
		"estimated_credits": req.EstimatedCredits,
		"allowed":           decision.Allowed,
		"status":            string(decision.Status),
		"remaining":         decision.Remaining,
	}).Info("Copilot ReserveCredits processed")

	return &agentpb.ReserveCreditsResponse{
		Allowed:   decision.Allowed,
		Remaining: clampToInt32(decision.Remaining),
		Status:    string(decision.Status),
	}, nil
}

// FinalizeCredits commits actual credits consumed and releases the unused portion of
// the reservation in one atomic Lua call. Triggers a credit.sync event to Postgres.
func (h *CopilotGRPCHandler) FinalizeCredits(ctx context.Context, req *agentpb.FinalizeCreditsRequest) (*agentpb.FinalizeCreditsResponse, error) {
	if h.quota == nil {
		return &agentpb.FinalizeCreditsResponse{Error: "quota service unavailable"}, nil
	}
	if req.WorkspaceId == "" || req.OrganizationId == "" || req.JobId == "" {
		return &agentpb.FinalizeCreditsResponse{Error: "workspace_id, organization_id and job_id are required"}, nil
	}
	if err := h.authorizeWorkspace(ctx, req.WorkspaceId, req.OrganizationId, "", models.WorkspaceRoleViewer); err != nil {
		return nil, err
	}
	if req.ActualUsed < 0 {
		return &agentpb.FinalizeCreditsResponse{Error: "actual_used must be >= 0"}, nil
	}

	decision, err := h.quota.TrackQuotaFinalize(
		ctx,
		req.OrganizationId,
		req.WorkspaceId,
		AgentCreditMetricKey,
		req.JobId,
		int(req.ActualUsed),
	)
	if err != nil {
		h.logger.WithError(ctx, err).WithFields(map[string]interface{}{
			"workspace_id": req.WorkspaceId,
			"job_id":       req.JobId,
			"actual_used":  req.ActualUsed,
		}).Error("Copilot FinalizeCredits failed")
		return &agentpb.FinalizeCreditsResponse{Error: err.Error()}, nil
	}

	h.logger.WithFields(ctx, map[string]interface{}{
		"workspace_id":   req.WorkspaceId,
		"job_id":         req.JobId,
		"actual_used":    req.ActualUsed,
		"committed":      decision.Committed,
		"released":       decision.Released,
		"status":         string(decision.Status),
		"action_summary": summarizeActionUsage(req.PerActionBreakdown),
	}).Info("Copilot FinalizeCredits processed")

	return &agentpb.FinalizeCreditsResponse{
		Committed: clampToInt32(decision.Committed),
		Released:  clampToInt32(decision.Released),
		UsedAfter: clampToInt32(decision.UsedAfter),
		Remaining: clampToInt32(decision.Remaining),
		Status:    string(decision.Status),
	}, nil
}

func clampToInt32(v int) int32 {
	if v < math.MinInt32 {
		return math.MinInt32
	}
	if v > math.MaxInt32 {
		return math.MaxInt32
	}
	return int32(v)
}

func summarizeActionUsage(breakdown []*agentpb.ActionUsage) string {
	if len(breakdown) == 0 {
		return ""
	}
	succeeded, failed := 0, 0
	for _, u := range breakdown {
		if u == nil {
			continue
		}
		if u.Succeeded {
			succeeded++
		} else {
			failed++
		}
	}
	return fmt.Sprintf("%d succeeded, %d failed", succeeded, failed)
}
