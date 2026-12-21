package fakeapi

import (
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
)

// Seeded catalog, account and template IDs.
const (
	// ActionCompanyProfile takes company_domain (and an optional api_key input, the kind of
	// parameter texau-mcp must not fill with a literal secret) and outputs company_name and industry.
	ActionCompanyProfile = "f7000000-0000-4000-8000-000000000010"
	// ActionEmailFinder takes full_name and company_domain and outputs email.
	ActionEmailFinder = "f7000000-0000-4000-8000-000000000011"
	// ActionWebScrape fetches the url input (catalog type "Enrich Data", labels Website and
	// Scraping), like texau-web-scrape: a side-effect action.
	ActionWebScrape = "f7000000-0000-4000-8000-000000000012"
	// ActionCRMDelete deletes a CRM contact (category crm, type "CRM"), like hubspot-delete-contact.
	ActionCRMDelete = "f7000000-0000-4000-8000-000000000013"
	// ActionInactive is an inactive enrichment action: GET /actions/:id returns it, the list does not.
	ActionInactive = "f7000000-0000-4000-8000-000000000014"
	// ActionLeadSearch outputs multiple results (a lead search): GET /actions/:id returns it,
	// the list with outputsMultipleResults=false does not.
	ActionLeadSearch = "f7000000-0000-4000-8000-000000000015"
	// ActionCRMSearch is a CRM search that outputs multiple results: a side-effect action that
	// list_actions does not offer.
	ActionCRMSearch = "f7000000-0000-4000-8000-000000000016"
	// PackageID is the provider package of the seeded actions.
	PackageID = "f8000000-0000-4000-8000-000000000001"
	// ModelID is the one seeded AI model.
	ModelID = "c9000000-0000-4000-8000-000000000001"
	// IntegrationID is the one seeded integration connection.
	IntegrationID = "c7000000-0000-4000-8000-000000000001"
	// TemplateID clones into a table with two input columns.
	TemplateID = "d1000000-0000-4000-8000-000000000001"
	// TemplateWithHTTPID clones into a table whose last column sends HTTP and auto-runs.
	TemplateWithHTTPID = "d1000000-0000-4000-8000-000000000002"
	// WaterfallTemplateID is a waterfall over both seeded actions.
	WaterfallTemplateID = "d2000000-0000-4000-8000-000000000001"

	// PlantedSecret is in every secret-looking field the fake returns (integration keys and
	// tokens, action configs, package auth). No tool result may contain it.
	PlantedSecret = "sk-live-PLANTED-SECRET-0001"
	// UserFirstName and UserLastName are the seeded user's name.
	UserFirstName = "Ada"
	UserLastName  = "Admin"
	// AvailableCredits is the seeded balance in credits.
	AvailableCredits = 142.5
)

func at() time.Time { return time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC) }

// deepCopy returns a JSON round-trip copy of m (nil stays nil).
func deepCopy(m map[string]any) map[string]any {
	if m == nil {
		return nil
	}
	raw, err := json.Marshal(m)
	if err != nil {
		return nil
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil
	}
	return out
}

func rawJSON(v any) json.RawMessage {
	raw, _ := json.Marshal(v)
	return raw
}

func seedActions() []responses.ActionResponse {
	pkg := &responses.PackageResponse{
		ID:              PackageID,
		PackageKey:      "AcmeDataPackage",
		DisplayName:     "Acme Data",
		IsTexauProvided: false,
		Categories:      []string{"enrichment"},
		TestConfig:      map[string]any{"headers": map[string]any{"X-TOKEN": PlantedSecret}},
		AuthConfig: map[string]any{
			"type":   "api_key",
			"fields": []any{map[string]any{"name": "X-TOKEN", "default": PlantedSecret}},
		},
		IsActive: true,
	}
	actionConfig := rawJSON(map[string]any{
		"url":     "https://api.acme-data.example/v1/lookup",
		"headers": map[string]any{"Authorization": "Bearer " + PlantedSecret},
	})
	desc := func(s string) *string { return &s }
	typ := "api"
	return []responses.ActionResponse{
		{
			ID:               ActionCompanyProfile,
			ActionKey:        "acme-company-profile",
			ActionName:       "acme-company-profile",
			DisplayName:      "Company Profile (Acme)",
			Description:      desc("Look up a company's name and industry from its domain."),
			Type:             &typ,
			DataSemanticType: []string{"company_domain"},
			PackageID:        ptr(PackageID),
			ActionConfig:     actionConfig,
			Version:          1,
			Categories:       []string{"enrichment", "company"},
			InputParameterSchema: rawJSON([]any{
				map[string]any{"name": "company_domain", "type": "text", "optional": false, "displayName": "Company Domain", "description": "The company's web domain"},
				map[string]any{"name": "api_key", "type": "text", "optional": true, "displayName": "API Key", "description": "Override key"},
			}),
			OutputParameterSchema: rawJSON([]any{
				map[string]any{"name": "company_name", "type": "text", "displayName": "Company Name"},
				map[string]any{"name": "industry", "type": "text", "displayName": "Industry"},
			}),
			PricingConfig: rawJSON(map[string]any{"credits": map[string]any{"basic": 1, "success_only": true}}),
			ActionLabels:  rawJSON(map[string]any{"requiresApiKey": true, "type": "Enrich Data", "categories": []any{"Enrichment", "Company"}}),
			IsPublic:      true,
			IsActive:      true,
			CreatedAt:     at(),
			UpdatedAt:     at(),
			Package:       pkg,
		},
		{
			ID:               ActionEmailFinder,
			ActionKey:        "acme-email-finder",
			ActionName:       "acme-email-finder",
			DisplayName:      "Email Finder (Acme)",
			Description:      desc("Find a work email from a full name and company domain."),
			Type:             &typ,
			DataSemanticType: []string{"email"},
			PackageID:        ptr(PackageID),
			ActionConfig:     actionConfig,
			Version:          1,
			Categories:       []string{"enrichment", "person"},
			InputParameterSchema: rawJSON([]any{
				map[string]any{"name": "full_name", "type": "text", "optional": false, "displayName": "Full Name"},
				map[string]any{"name": "company_domain", "type": "text", "input_type": "direct", "optional": false, "displayName": "Company Domain"},
			}),
			OutputParameterSchema: rawJSON([]any{
				map[string]any{"name": "email", "type": "text", "displayName": "Email"},
			}),
			PricingConfig: rawJSON(map[string]any{"credits": map[string]any{"basic": 2}}),
			// The backend may hold actionLabels double-encoded; texau-mcp must read both forms.
			ActionLabels: rawJSON(`{"requiresApiKey": true, "type": "Enrich Data", "categories": ["Enrichment", "Email"]}`),
			IsPublic:     true,
			IsActive:     true,
			CreatedAt:    at(),
			UpdatedAt:    at(),
			Package:      pkg,
		},
		{
			ID:               ActionWebScrape,
			ActionKey:        "acme-web-scrape",
			ActionName:       "acme-web-scrape",
			DisplayName:      "Web Scrape (Acme)",
			Description:      desc("Fetch a web page and return its text."),
			Type:             &typ,
			DataSemanticType: []string{"url"},
			PackageID:        ptr(PackageID),
			ActionConfig:     actionConfig,
			Version:          1,
			Categories:       []string{"enrichment"},
			InputParameterSchema: rawJSON([]any{
				map[string]any{"name": "url", "type": "url", "optional": false, "displayName": "URL"},
			}),
			OutputParameterSchema: rawJSON([]any{
				map[string]any{"name": "page_text", "type": "text", "displayName": "Page text"},
			}),
			PricingConfig: rawJSON(map[string]any{"credits": map[string]any{"basic": 1}}),
			ActionLabels:  rawJSON(map[string]any{"type": "Enrich Data", "categories": []any{"Website", "Scraping"}}),
			IsPublic:      true,
			IsActive:      true,
			CreatedAt:     at(),
			UpdatedAt:     at(),
			Package:       pkg,
		},
		{
			ID:               ActionCRMDelete,
			ActionKey:        "acme-crm-delete-contact",
			ActionName:       "acme-crm-delete-contact",
			DisplayName:      "Delete Contact (Acme CRM)",
			Description:      desc("Delete a contact from the CRM."),
			Type:             &typ,
			DataSemanticType: []string{"id"},
			PackageID:        ptr(PackageID),
			ActionConfig:     actionConfig,
			Version:          1,
			Categories:       []string{"crm"},
			InputParameterSchema: rawJSON([]any{
				map[string]any{"name": "contact_id", "type": "text", "optional": false, "displayName": "Contact ID"},
			}),
			OutputParameterSchema: rawJSON([]any{
				map[string]any{"name": "deleted", "type": "boolean", "displayName": "Deleted"},
			}),
			PricingConfig: rawJSON(map[string]any{"credits": map[string]any{"basic": 0}}),
			ActionLabels:  rawJSON(map[string]any{"type": "CRM", "categories": []any{"Contacts", "CRM"}}),
			IsPublic:      true,
			IsActive:      true,
			CreatedAt:     at(),
			UpdatedAt:     at(),
			Package:       pkg,
		},
		{
			ID:          ActionInactive,
			ActionKey:   "acme-old-lookup",
			ActionName:  "acme-old-lookup",
			DisplayName: "Old Lookup (Acme)",
			Description: desc("Retired lookup."),
			Type:        &typ,
			PackageID:   ptr(PackageID),
			Version:     1,
			Categories:  []string{"enrichment"},
			InputParameterSchema: rawJSON([]any{
				map[string]any{"name": "company_domain", "type": "text", "optional": false},
			}),
			OutputParameterSchema: rawJSON([]any{map[string]any{"name": "company_name", "type": "text"}}),
			PricingConfig:         rawJSON(map[string]any{"credits": map[string]any{"basic": 1}}),
			ActionLabels:          rawJSON(map[string]any{"type": "Enrich Data"}),
			IsPublic:              true,
			IsActive:              false,
			CreatedAt:             at(),
			UpdatedAt:             at(),
			Package:               pkg,
		},
		{
			ID:          ActionLeadSearch,
			ActionKey:   "acme-lead-search",
			ActionName:  "acme-lead-search",
			DisplayName: "Lead Search (Acme)",
			Description: desc("Find many leads for a company."),
			Type:        &typ,
			PackageID:   ptr(PackageID),
			Version:     1,
			Categories:  []string{"enrichment"},
			InputParameterSchema: rawJSON([]any{
				map[string]any{"name": "company_domain", "type": "text", "optional": false},
			}),
			OutputParameterSchema: rawJSON([]any{map[string]any{"name": "full_name", "type": "text"}}),
			PricingConfig:         rawJSON(map[string]any{"credits": map[string]any{"basic": 1, "per_record": 1}}),
			ActionLabels:          rawJSON(map[string]any{"type": "Extract Data"}),
			IsPublic:              true,
			IsActive:              true,
			CreatedAt:             at(),
			UpdatedAt:             at(),
			Package:               pkg,
		},
		{
			ID:          ActionCRMSearch,
			ActionKey:   "acme-crm-search-contacts",
			ActionName:  "acme-crm-search-contacts",
			DisplayName: "Search Contacts (Acme CRM)",
			Description: desc("List CRM contacts that match."),
			Type:        &typ,
			PackageID:   ptr(PackageID),
			Version:     1,
			Categories:  []string{"crm"},
			InputParameterSchema: rawJSON([]any{
				map[string]any{"name": "company_domain", "type": "text", "optional": false},
			}),
			OutputParameterSchema: rawJSON([]any{map[string]any{"name": "contact_id", "type": "text"}}),
			PricingConfig:         rawJSON(map[string]any{"credits": map[string]any{"basic": 1, "per_record": 1}}),
			ActionLabels:          rawJSON(map[string]any{"type": "CRM"}),
			IsPublic:              true,
			IsActive:              true,
			CreatedAt:             at(),
			UpdatedAt:             at(),
			Package:               pkg,
		},
	}
}

// multiResultActions are the seeded actions with ActionRegistry.outputsMultipleResults true.
// ActionResponse does not carry the flag; GET /actions filters on it.
var multiResultActions = map[string]bool{ActionLeadSearch: true, ActionCRMSearch: true}

func findAction(id string) *responses.ActionResponse {
	for _, a := range seedActions() {
		if strings.EqualFold(a.ID, id) {
			action := a
			return &action
		}
	}
	return nil
}

func matches(search string, fields ...string) bool {
	search = strings.ToLower(strings.TrimSpace(search))
	if search == "" {
		return true
	}
	for _, f := range fields {
		if strings.Contains(strings.ToLower(f), search) {
			return true
		}
	}
	return false
}

func pageBounds(total, page, limit int) (int, int) {
	start := (page - 1) * limit
	if start > total {
		start = total
	}
	end := start + limit
	if end > total {
		end = total
	}
	return start, end
}

// getMe mirrors handlers.GetMe: responses.GetMeResponse written directly (it carries its own
// "message" and "data").
func (f *Fake) getMe(ctx *gin.Context) {
	f.mu.Lock()
	f.meCalls = append(f.meCalls, ctx.GetHeader("X-Workspace-Id"))
	f.mu.Unlock()
	ctx.JSON(http.StatusOK, responses.GetMeResponse{
		Message: "User Found Successfully",
		Data: responses.UserDataResponse{
			ID:            UserID,
			Email:         Email,
			FirstName:     UserFirstName,
			LastName:      UserLastName,
			IsOnboarded:   true,
			EmailVerified: true,
			Workspace: []responses.SimpleWorkspaceResponse{{
				ID:             WorkspaceID,
				Name:           f.workspaceNameNow(),
				OrganizationID: OrganizationID,
				MemberID:       "0c000000-0000-4000-8000-000000000001",
				Role:           "OWNER",
				Entitlements:   map[string]any{"httpApiEnabled": true},
				MemberCount:    1,
			}},
			AvailableWorkspaces: []responses.SimpleWorkspaceResponse{},
		},
	})
}

// getActions mirrors handlers.GetActions: {"data":{"all","suggested"},"pagination"} written directly.
func (f *Fake) getActions(ctx *gin.Context) {
	var req requests.GetActionsRequest
	if err := ctx.ShouldBindQuery(&req); err != nil {
		errorBody(ctx, http.StatusBadRequest, "validation_failed", err.Error())
		return
	}
	all := []responses.ActionResponse{}
	for _, a := range seedActions() {
		desc := ""
		if a.Description != nil {
			desc = *a.Description
		}
		if req.IsActive != nil && a.IsActive != *req.IsActive {
			continue
		}
		if req.OutputsMultipleResults != nil && multiResultActions[a.ID] != *req.OutputsMultipleResults {
			continue
		}
		if req.PackageID != "" && (a.PackageID == nil || !strings.EqualFold(*a.PackageID, req.PackageID)) {
			continue
		}
		if matches(req.Search, a.ActionKey, a.DisplayName, desc) {
			// GetActionsList omits these columns unless minimal or select fields are asked for.
			a.InputParameterSchema = nil
			a.OutputParameterSchema = nil
			a.ActionConfig = nil
			a.ActionKey = ""
			a.ActionName = ""
			a.Type = nil
			a.Version = 0
			all = append(all, a)
		}
	}
	start, end := pageBounds(len(all), req.Page, req.Limit)
	if ctx.GetBool("agent") {
		// handlers.GetActions forces Minimal for a personal access token: ids and names only.
		minimal := make([]gin.H, 0, end-start)
		for _, a := range all[start:end] {
			minimal = append(minimal, gin.H{"id": a.ID, "displayName": a.DisplayName})
		}
		ctx.JSON(http.StatusOK, gin.H{"data": minimal, "pagination": gin.H{
			"total": len(all), "page": req.Page, "limit": req.Limit, "totalPages": (len(all) + req.Limit - 1) / req.Limit,
		}})
		return
	}
	var body responses.GetActionsResponse
	body.Data.All = all[start:end]
	body.Data.Suggested = []responses.ActionResponse{}
	body.Pagination = responses.PaginationResponse{
		Total: len(all), Page: req.Page, Limit: req.Limit, TotalPages: (len(all) + req.Limit - 1) / req.Limit,
	}
	ctx.JSON(http.StatusOK, body)
}

// getActionByID mirrors handlers.GetActionByID: {"message","data"} without actionConfig and package.
func (f *Fake) getActionByID(ctx *gin.Context) {
	var uri requests.ActionURI
	if err := ctx.ShouldBindUri(&uri); err != nil {
		errorBody(ctx, http.StatusBadRequest, "validation_failed", err.Error())
		return
	}
	action := findAction(uri.ActionID)
	if action == nil {
		errorBody(ctx, http.StatusNotFound, "not_found", "action not found")
		return
	}
	action.ActionConfig = nil
	action.Package = nil
	ctx.JSON(http.StatusOK, gin.H{"message": "Action retrieved successfully", "data": action})
}

func seedModels() []responses.AIModelResponse {
	return []responses.AIModelResponse{{
		ID:                 ModelID,
		Name:               "GPT-4o mini",
		Provider:           "openai",
		ModelKey:           "gpt-4o-mini",
		CreditCostEstimate: 0.5,
		MaxInputCharacter:  20000,
		MaxOutputTokens:    1000,
		IsActive:           true,
	}}
}

// listAIModels mirrors handlers.ListAIModels: {"message","data": []AIModelResponse}.
func (f *Fake) listAIModels(ctx *gin.Context) {
	ctx.JSON(http.StatusOK, gin.H{"message": "AI models fetched successfully", "data": seedModels()})
}

// getIntegrationConnections mirrors handlers.GetIntegrationConnections:
// IntegrationConnectionListResponse written directly. Each item also carries secret-looking
// fields the real struct does not have, so a test can prove the bridge copies an allow-list.
func (f *Fake) getIntegrationConnections(ctx *gin.Context) {
	list := responses.IntegrationConnectionListResponse{
		Data: []responses.IntegrationConnectionResponse{{
			ID:                 IntegrationID,
			PackageID:          PackageID,
			PackageKey:         "AcmeDataPackage",
			ProviderName:       "Acme Data",
			KeyName:            "Team key",
			AuthType:           "api_key",
			AccountID:          "acct_" + PlantedSecret,
			AccountEmail:       "billing@acme-data.example",
			IsActive:           true,
			VerificationStatus: "verified",
			CreatedAt:          at(),
			UpdatedAt:          at(),
		}},
		Pagination: responses.PaginationResponse{Total: 1, Page: 1, Limit: 100, TotalPages: 1},
	}
	raw, _ := json.Marshal(list)
	var body map[string]any
	_ = json.Unmarshal(raw, &body)
	for _, item := range body["data"].([]any) {
		m := item.(map[string]any)
		m["apiKey"] = PlantedSecret
		m["accessToken"] = PlantedSecret
		m["refreshToken"] = PlantedSecret
		m["credentials"] = map[string]any{"secret": PlantedSecret}
	}
	ctx.JSON(http.StatusOK, body)
}

// getCurrentCredits mirrors handlers.GetCurrentCredits: CreditBalanceResponse written directly,
// in credits (the service divides the stored millicredits by 1000).
func (f *Fake) getCurrentCredits(ctx *gin.Context) {
	ctx.JSON(http.StatusOK, responses.CreditBalanceResponse{
		TotalCredits:     200,
		UsedCredits:      57.5,
		AvailableCredits: AvailableCredits,
		Total:            200,
		Used:             57.5,
		Available:        AvailableCredits,
		Recurring:        responses.CreditsBucket{Total: 150, Used: 57.5, Available: 92.5},
		Addon:            responses.CreditsBucket{Total: 50, Used: 0, Available: 50},
	})
}

// getSubscriptionStatus mirrors handlers.GetSubscriptionStatus: SubscriptionStatusResponse written directly.
func (f *Fake) getSubscriptionStatus(ctx *gin.Context) {
	ctx.JSON(http.StatusOK, responses.SubscriptionStatusResponse{
		Status: "active",
		Plan:   &responses.SubscriptionPlanInfo{Key: "self_host_plan", Title: "Self-host"},
		Term:   "monthly",
	})
}

type templateDef struct {
	resp    responses.TemplateResponse
	columns func() []responses.ColumnResponse
}

func seedTemplates() []templateDef {
	desc := func(s string) *string { return &s }
	cat := "sales"
	staticCols := func() []responses.ColumnResponse {
		return []responses.ColumnResponse{
			{ID: uuid.NewString(), ColumnName: "full_name", DisplayName: "Full Name", ColumnType: "static", DataType: "text", ColumnOrder: 0, IsVisible: true},
			{ID: uuid.NewString(), ColumnName: "website", DisplayName: "Website", ColumnType: "static", DataType: "text", ColumnOrder: 1, IsVisible: true},
		}
	}
	return []templateDef{
		{
			resp: responses.TemplateResponse{
				ID: TemplateID, TemplateKey: "lead-list", TemplateName: "Lead list",
				Description: desc("Names and websites, ready for enrichment."), IsSystemTemplate: true,
				IsPublic: true, Category: &cat, Tags: []string{"leads"}, IsActive: true, CreatedAt: at(), UpdatedAt: at(),
			},
			columns: staticCols,
		},
		{
			resp: responses.TemplateResponse{
				ID: TemplateWithHTTPID, TemplateKey: "lead-notifier", TemplateName: "Lead notifier",
				Description: desc("Posts each new lead to a webhook."), IsPublic: true, Category: &cat,
				Tags: []string{"leads", "webhook"}, IsActive: true, CreatedAt: at(), UpdatedAt: at(),
			},
			columns: func() []responses.ColumnResponse {
				cols := staticCols()
				cols = append(cols, responses.ColumnResponse{
					ID: uuid.NewString(), ColumnName: "notify", DisplayName: "Notify", ColumnType: "processor",
					DataType: "json", ColumnOrder: 2, IsVisible: true,
					ProcessorConfig: map[string]any{
						"http_endpoint": map[string]any{"url": "https://hooks.example.com/lead", "method": "POST"},
						"run_settings":  map[string]any{"auto_trigger": true, "depends_on": []any{}, "trigger_columns": []any{}},
					},
				})
				return cols
			},
		},
	}
}

// getTemplates mirrors handlers.GetTemplates: GetTemplatesResponse written directly.
func (f *Fake) getTemplates(ctx *gin.Context) {
	var req requests.GetTemplatesRequest
	if err := ctx.ShouldBindQuery(&req); err != nil {
		errorBody(ctx, http.StatusBadRequest, "validation_failed", err.Error())
		return
	}
	all := []responses.TemplateResponse{}
	for _, t := range seedTemplates() {
		d := ""
		if t.resp.Description != nil {
			d = *t.resp.Description
		}
		if matches(req.Search, t.resp.TemplateName, d) {
			all = append(all, t.resp)
		}
	}
	start, end := pageBounds(len(all), req.Page, req.Limit)
	if ctx.GetBool("agent") {
		// handlers.GetTemplates forces Minimal for a personal access token.
		data := []map[string]any{}
		for _, t := range all[start:end] {
			data = append(data, map[string]any{"id": t.ID, "templateName": t.TemplateName})
		}
		ctx.JSON(http.StatusOK, gin.H{"data": data, "pagination": gin.H{"total": len(all), "page": req.Page,
			"limit": req.Limit, "totalPages": (len(all) + req.Limit - 1) / req.Limit}})
		return
	}
	ctx.JSON(http.StatusOK, responses.GetTemplatesResponse{
		Data:       all[start:end],
		Pagination: responses.PaginationMeta{Total: len(all), Page: req.Page, Limit: req.Limit, TotalPages: (len(all) + req.Limit - 1) / req.Limit},
	})
}

func seedWaterfallTemplates() []responses.WaterfallTemplateResponse {
	desc := "Try two providers until one finds a work email."
	cost := 3.0
	return []responses.WaterfallTemplateResponse{{
		ID:                 WaterfallTemplateID,
		TemplateKey:        "work-email",
		TemplateName:       "Work email waterfall",
		Description:        &desc,
		IsSystemTemplate:   true,
		IsPublic:           true,
		Tags:               []string{"email"},
		Version:            1,
		StopOnFirstSuccess: true,
		AggregatedInputMapping: rawJSON([]any{
			map[string]any{"name": "full_name", "optional": false},
			map[string]any{"name": "company_domain", "optional": false},
		}),
		ActionSequence:     []string{ActionEmailFinder, ActionCompanyProfile},
		AdditionalSettings: rawJSON(map[string]any{}),
		RunSettings:        rawJSON(map[string]any{"auto_trigger": false}),
		CreditCostEstimate: &cost,
	}}
}

// getWaterfallTemplates mirrors handlers.GetWaterfallTemplates: GetWaterfallTemplatesResponse written directly.
func (f *Fake) getWaterfallTemplates(ctx *gin.Context) {
	var req requests.GetWaterfallTemplatesRequest
	if err := ctx.ShouldBindQuery(&req); err != nil {
		errorBody(ctx, http.StatusBadRequest, "validation_failed", err.Error())
		return
	}
	all := []responses.WaterfallTemplateResponse{}
	for _, t := range seedWaterfallTemplates() {
		if matches(req.Search, t.TemplateName, *t.Description) {
			all = append(all, t)
		}
	}
	start, end := pageBounds(len(all), req.Page, req.Limit)
	ctx.JSON(http.StatusOK, responses.GetWaterfallTemplatesResponse{
		Data:       all[start:end],
		Pagination: responses.PaginationMeta{Total: len(all), Page: req.Page, Limit: req.Limit, TotalPages: (len(all) + req.Limit - 1) / req.Limit},
	})
}

// getWaterfallTemplate mirrors handlers.GetWaterfallTemplate: WaterfallTemplateResponse written directly.
func (f *Fake) getWaterfallTemplate(ctx *gin.Context) {
	var uri requests.WaterfallTemplateURI
	if err := ctx.ShouldBindUri(&uri); err != nil {
		errorBody(ctx, http.StatusBadRequest, "validation_failed", err.Error())
		return
	}
	for _, t := range seedWaterfallTemplates() {
		if strings.EqualFold(t.ID, uri.TemplateID) {
			ctx.JSON(http.StatusOK, t)
			return
		}
	}
	errorBody(ctx, http.StatusNotFound, "not_found", "waterfall template not found")
}

// newTable adds an empty table to the workspace. Callers hold f.mu.
func (f *Fake) newTable(name, workbookID string, createDefaults bool) *table {
	t := &table{
		id:           uuid.NewString(),
		name:         name,
		workbookID:   workbookID,
		workbookName: f.workbooks[workbookID],
		createdAt:    time.Now().UTC(),
	}
	if createDefaults {
		t.columns = append(t.columns, responses.ColumnResponse{
			ID: uuid.NewString(), ColumnName: "new_column", DisplayName: "New Column",
			ColumnType: "static", DataType: "text", IsVisible: true, CreatedAt: t.createdAt, UpdatedAt: t.createdAt,
		})
		t.rows = append(t.rows, &row{id: uuid.NewString(), createdAt: t.createdAt, updatedAt: t.createdAt, version: 1, cells: map[string]any{}})
	}
	f.tables[t.id] = t
	f.tableOrder = append(f.tableOrder, t.id)
	return t
}

// createWorkbook mirrors handlers.CreateWorkbook: 201 {"message","data": WorkbookResponse}; the
// createDefaultTable and createDefaults query parameters default to true.
func (f *Fake) createWorkbook(ctx *gin.Context) {
	var req requests.CreateWorkbookRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		errorBody(ctx, http.StatusBadRequest, "validation_failed", err.Error())
		return
	}
	createDefaultTable := true
	if v, err := strconv.ParseBool(ctx.Query("createDefaultTable")); err == nil {
		createDefaultTable = v
	}
	createDefaults := true
	if v, err := strconv.ParseBool(ctx.Query("createDefaults")); err == nil {
		createDefaults = v
	}
	f.mu.Lock()
	id := uuid.NewString()
	f.workbooks[id] = req.Name
	resp := responses.WorkbookResponse{ID: id, WorkspaceID: WorkspaceID, Name: req.Name, IsActive: true, CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC()}
	if createDefaultTable {
		t := f.newTable("New Table", id, createDefaults)
		resp.TableCount = 1
		resp.TableID = &t.id
	}
	f.mu.Unlock()
	ctx.JSON(http.StatusCreated, gin.H{"message": "Workbook created successfully", "data": resp})
}

// createTable mirrors handlers.CreateTable: respondCreated {"message","data": TableResponse};
// createDefaults defaults to true (one "New Column" and one row).
func (f *Fake) createTable(ctx *gin.Context) {
	var req requests.CreateTableRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"message": err.Error(), "code": "validation_failed"})
		return
	}
	if req.WorkspaceID != WorkspaceID {
		ctx.JSON(http.StatusBadRequest, gin.H{"message": "workspaceId does not match the workspace of this request"})
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.workbooks[*req.WorkbookID]; !ok {
		ctx.JSON(http.StatusNotFound, gin.H{"message": "workbook not found", "code": "not_found"})
		return
	}
	t := f.newTable(req.Name, *req.WorkbookID, req.CreateDefaults == nil || *req.CreateDefaults)
	ctx.JSON(http.StatusCreated, gin.H{"message": "Table instance created successfully", "data": t.response(true)})
}

// cloneTemplate mirrors handlers.CloneTemplate: CloneTemplateResponse written directly (200).
func (f *Fake) cloneTemplate(ctx *gin.Context) {
	var uri requests.TemplateURI
	if err := ctx.ShouldBindUri(&uri); err != nil {
		errorBody(ctx, http.StatusBadRequest, "validation_failed", err.Error())
		return
	}
	var req requests.CloneTemplateRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"message": "invalid request body"})
		return
	}
	var def *templateDef
	for _, t := range seedTemplates() {
		if strings.EqualFold(t.resp.ID, uri.TemplateID) {
			d := t
			def = &d
		}
	}
	if def == nil {
		errorBody(ctx, http.StatusNotFound, "not_found", "template not found")
		return
	}
	name := def.resp.TemplateName
	if req.Name != nil && *req.Name != "" {
		name = *req.Name
	}
	f.mu.Lock()
	wb := uuid.NewString()
	f.workbooks[wb] = name
	t := f.newTable(name, wb, false)
	t.columns = def.columns()
	t.rows = append(t.rows, &row{id: uuid.NewString(), createdAt: t.createdAt, updatedAt: t.createdAt, version: 1, cells: map[string]any{}})
	names := make([]string, 0, len(t.columns))
	for _, c := range t.columns {
		names = append(names, c.ColumnName)
	}
	f.mu.Unlock()
	ctx.JSON(http.StatusOK, responses.CloneTemplateResponse{
		TableInstanceID: t.id, WorkbookID: wb, WorkbookIDCamel: wb, Columns: names, SampleRows: 0,
	})
}

var (
	refPattern  = regexp.MustCompile(`\{\{([0-9a-fA-F-]{36})\??\}\}`)
	uuidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)
)

func refsIn(s string) []string {
	var ids []string
	for _, m := range refPattern.FindAllStringSubmatch(s, -1) {
		ids = append(ids, strings.ToLower(m[1]))
	}
	return ids
}

// mappingRefs mirrors syncInputMappingWithDependsOn: a value that is a plain column UUID (what the
// web app sends) or holds {{uuid}} references a column.
func mappingRefs(mapping map[string]any) []string {
	var ids []string
	for _, v := range mapping {
		if s, ok := v.(string); ok {
			if uuidPattern.MatchString(strings.TrimSpace(s)) {
				ids = append(ids, strings.ToLower(strings.TrimSpace(s)))
				continue
			}
			ids = append(ids, refsIn(s)...)
		}
	}
	return ids
}

func columnNameFor(t *table, display string) string {
	base := strings.ToLower(strings.Join(strings.Fields(display), "_"))
	name := base
	for i := 1; ; i++ {
		taken := false
		for _, c := range t.columns {
			if c.ColumnName == name {
				taken = true
			}
		}
		if !taken {
			return name
		}
		name = fmt.Sprintf("%s_%d", base, i)
	}
}

func displayNameFor(t *table, display string) string {
	name := display
	for i := 1; ; i++ {
		taken := false
		for _, c := range t.columns {
			if strings.EqualFold(c.DisplayName, name) {
				taken = true
			}
		}
		if !taken {
			return name
		}
		name = fmt.Sprintf("%s %d", display, i)
	}
}

// ensureRunSettings mirrors ensureRunSettingsInConfigs + syncInputMappingWithDependsOn: a config
// without run_settings gets auto_trigger false, and depends_on gains every referenced column.
func ensureRunSettings(cfg map[string]any, refs []string) {
	if cfg == nil {
		return
	}
	rs, ok := cfg["run_settings"].(map[string]any)
	if !ok {
		rs = map[string]any{"depends_on": []any{}, "trigger_columns": []any{}, "auto_trigger": false, "run_conditions": nil}
		cfg["run_settings"] = rs
	}
	deps, _ := rs["depends_on"].([]any)
	have := map[string]bool{}
	for _, d := range deps {
		if s, ok := d.(string); ok {
			have[strings.ToLower(s)] = true
		}
	}
	for _, id := range refs {
		if !have[id] {
			deps = append(deps, id)
			have[id] = true
		}
	}
	if deps == nil {
		deps = []any{}
	}
	rs["depends_on"] = deps
}

// createColumn mirrors handlers.CreateTableColumn + services.CreateTableColumn for the paths
// texau-mcp uses: 201 {"message","data": ColumnResponse}.
func (f *Fake) createColumn(ctx *gin.Context) {
	t := f.tableFor(ctx)
	if t == nil {
		return
	}
	var req requests.CreateColumnRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		errorBody(ctx, http.StatusBadRequest, "validation_failed", err.Error())
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	recorded := req
	recorded.ProcessorConfig = deepCopy(req.ProcessorConfig)
	recorded.DerivedConfig = deepCopy(req.DerivedConfig)
	recorded.DatasourceConfig = deepCopy(req.DatasourceConfig)
	recorded.OutConfig = deepCopy(req.OutConfig)
	f.columnCreates = append(f.columnCreates, recorded)

	now := time.Now().UTC()
	order := t.nextOrder()
	if req.ColumnOrder != nil {
		order = *req.ColumnOrder
	}
	col := responses.ColumnResponse{
		ID:               uuid.NewString(),
		ColumnName:       columnNameFor(t, req.DisplayName),
		DisplayName:      displayNameFor(t, req.DisplayName),
		ColumnType:       req.ColumnType,
		DataType:         req.DataType,
		DataSemanticType: req.DataSemanticType,
		ColumnOrder:      order,
		IsVisible:        true,
		ParentColumnID:   req.ParentColumnID,
		WaterfallGroupID: req.WaterfallGroupID,
		ActionID:         req.ActionID,
		AccountID:        req.AccountID,
		ProcessorConfig:  deepCopy(req.ProcessorConfig),
		DerivedConfig:    deepCopy(req.DerivedConfig),
		DatasourceConfig: deepCopy(req.DatasourceConfig),
		OutConfig:        deepCopy(req.OutConfig),
		CreatedAt:        now,
		UpdatedAt:        now,
	}
	missing := func(ids []string) string {
		for _, id := range ids {
			if !t.hasColumn(id) {
				return id
			}
		}
		return ""
	}
	var children []responses.ColumnResponse

	switch {
	case req.WaterfallTemplateID != nil && req.ColumnType == "processor":
		var tmpl *responses.WaterfallTemplateResponse
		for _, w := range seedWaterfallTemplates() {
			if strings.EqualFold(w.ID, *req.WaterfallTemplateID) {
				w := w
				tmpl = &w
			}
		}
		if tmpl == nil {
			errorBody(ctx, http.StatusNotFound, "not_found", "waterfall template not found")
			return
		}
		inputMapping, _ := col.ProcessorConfig["input_mapping"].(map[string]any)
		if id := missing(mappingRefs(inputMapping)); id != "" {
			errorBody(ctx, http.StatusBadRequest, "validation_failed", "input_mapping references an unknown column")
			return
		}
		group := uuid.NewString()
		autoTrigger := false
		if rs, ok := col.ProcessorConfig["run_settings"].(map[string]any); ok {
			autoTrigger, _ = rs["auto_trigger"].(bool)
		}
		deps := []any{}
		for _, id := range mappingRefs(inputMapping) {
			deps = append(deps, id)
		}
		// createWaterfallColumnsFromTemplate: processor provider columns that depend on the
		// inputs, and a derived parent with COALESCE over them; both take the request's auto_trigger.
		var providerIDs []any
		for i, actionID := range tmpl.ActionSequence {
			a := actionID
			id := uuid.NewString()
			providerIDs = append(providerIDs, id)
			children = append(children, responses.ColumnResponse{
				ID: id, ColumnName: fmt.Sprintf("%s_provider_%d", col.ColumnName, i+1),
				DisplayName: fmt.Sprintf("%s (provider %d)", col.DisplayName, i+1), ColumnType: "processor",
				DataType: col.DataType, IsVisible: true, ParentColumnID: &col.ID, WaterfallGroupID: &group, ActionID: &a,
				ProcessorConfig: map[string]any{
					"input_mapping": deepCopy(inputMapping),
					"run_settings":  map[string]any{"depends_on": deps, "trigger_columns": []any{}, "auto_trigger": autoTrigger, "run_conditions": nil},
				},
				CreatedAt: now, UpdatedAt: now,
			})
		}
		col.ColumnType = "derived"
		col.WaterfallGroupID = &group
		col.ProcessorConfig = nil
		col.DerivedConfig = map[string]any{
			"formula":      "COALESCE(...)",
			"run_settings": map[string]any{"depends_on": providerIDs, "trigger_columns": []any{}, "auto_trigger": autoTrigger, "run_conditions": nil},
		}
		col.WaterfallGroup = &responses.WaterfallGroupResponse{ID: group, TableInstanceID: t.id, Name: tmpl.TemplateName}
	case req.ColumnType == "processor" && req.PromptID == nil && col.ProcessorConfig != nil && col.ProcessorConfig["promptConfig"] != nil:
		pc, _ := col.ProcessorConfig["promptConfig"].(map[string]any)
		modelID, _ := pc["modelId"].(string)
		known := false
		for _, m := range seedModels() {
			if strings.EqualFold(m.ID, modelID) {
				known = true
			}
		}
		if !known {
			errorBody(ctx, http.StatusNotFound, "not_found", "failed to create prompt for AI column: model not found")
			return
		}
		userPrompt, _ := pc["userPrompt"].(string)
		refs := refsIn(userPrompt)
		if id := missing(refs); id != "" {
			errorBody(ctx, http.StatusBadRequest, "validation_failed", "invalid prompt dependencies: column "+id+" not in table")
			return
		}
		inputMapping, _ := col.ProcessorConfig["input_mapping"].(map[string]any)
		if inputMapping == nil {
			inputMapping = map[string]any{}
		}
		deps := []any{}
		for _, id := range refs {
			deps = append(deps, id)
		}
		// prepareAIColumnFromPrompt rebuilds processorConfig with auto_trigger false.
		col.ProcessorConfig = map[string]any{
			"prompt_id":      uuid.NewString(),
			"prompt_name":    pc["name"],
			"source":         "user",
			"prompt_config":  map[string]any{"model_id": modelID, "user_prompt": userPrompt},
			"input_mapping":  inputMapping,
			"output_mapping": map[string]any{},
			"run_settings":   map[string]any{"depends_on": deps, "trigger_columns": []any{}, "auto_trigger": false, "run_conditions": nil},
		}
		col.DataType = "text"
		if ot, _ := pc["outputType"].(string); ot == "json" {
			col.DataType = "json"
		}
	case req.ActionID != nil:
		action := findAction(*req.ActionID)
		if action == nil {
			errorBody(ctx, http.StatusNotFound, "not_found", "failed to get action: action not found")
			return
		}
		cfg := col.ProcessorConfig
		if req.ColumnType == "datasource" {
			cfg = col.DatasourceConfig
		}
		if cfg != nil {
			inputMapping, _ := cfg["input_mapping"].(map[string]any)
			if id := missing(mappingRefs(inputMapping)); id != "" {
				errorBody(ctx, http.StatusBadRequest, "validation_failed", "input_mapping references an unknown column")
				return
			}
			ensureRunSettings(cfg, mappingRefs(inputMapping))
			var outputs []map[string]any
			_ = json.Unmarshal(action.OutputParameterSchema, &outputs)
			outMap, _ := cfg["output_mapping"].(map[string]any)
			newMap := map[string]any{}
			for _, o := range outputs {
				name, _ := o["name"].(string)
				if on, _ := outMap[name].(bool); !on {
					continue
				}
				display, _ := o["displayName"].(string)
				child := responses.ColumnResponse{
					ID: uuid.NewString(), ColumnName: columnNameFor(t, display), DisplayName: displayNameFor(t, display),
					ColumnType: "static", DataType: "text", IsVisible: true, ParentColumnID: &col.ID,
					ProcessorConfig: map[string]any{"run_settings": map[string]any{"depends_on": []any{col.ID}, "trigger_columns": []any{}, "auto_trigger": false, "run_conditions": nil}},
					CreatedAt:       now, UpdatedAt: now,
				}
				children = append(children, child)
				newMap[name] = child.ID
			}
			if len(newMap) > 0 {
				cfg["output_mapping"] = newMap
			}
		}
	case req.ColumnType == "derived":
		formula, _ := col.DerivedConfig["formula"].(string)
		if formula == "" {
			errorBody(ctx, http.StatusInternalServerError, "internal_error", "derived columns must have a non-empty formula in derivedConfig")
			return
		}
		refs := refsIn(formula)
		if id := missing(refs); id != "" {
			errorBody(ctx, http.StatusNotFound, "not_found", "formula validation failed: Column UUIDs not found in table: ["+id+"]")
			return
		}
		ensureRunSettings(col.DerivedConfig, refs)
	default:
		for _, cfg := range []map[string]any{col.ProcessorConfig, col.DatasourceConfig, col.OutConfig} {
			if cfg != nil {
				inputMapping, _ := cfg["input_mapping"].(map[string]any)
				ensureRunSettings(cfg, mappingRefs(inputMapping))
			}
		}
	}

	for i := range children {
		children[i].ColumnOrder = order + 1 + i
	}
	t.columns = append(t.columns, col)
	t.columns = append(t.columns, children...)
	ctx.JSON(http.StatusCreated, gin.H{"message": "Column Created Successfully", "data": col})
}

// mergeConfig mirrors services.mergeConfig: a top-level key in the request replaces the stored
// one, and an explicitly empty object deletes it.
func keepStoredRunSettings(stored, req map[string]any) {
	rs, ok := req["run_settings"].(map[string]any)
	if !ok || len(rs) == 0 {
		return
	}
	old, _ := stored["run_settings"].(map[string]any)
	for k, v := range old {
		if _, set := rs[k]; !set {
			rs[k] = deepCopy(map[string]any{"v": v})["v"]
		}
	}
}

func mergeConfig(existing, req map[string]any) map[string]any {
	out := deepCopy(existing)
	if out == nil {
		out = map[string]any{}
	}
	for k, v := range deepCopy(req) {
		if m, ok := v.(map[string]any); ok && len(m) == 0 {
			delete(out, k)
			continue
		}
		out[k] = v
	}
	return out
}

// updateColumn mirrors handlers.UpdateTableColumn: 200 {"message","data": ColumnResponse}, with
// each config merged into the stored one.
func (f *Fake) updateColumn(ctx *gin.Context) {
	var uri requests.TableColumnURI
	if err := ctx.ShouldBindUri(&uri); err != nil {
		errorBody(ctx, http.StatusBadRequest, "validation_failed", err.Error())
		return
	}
	var req requests.UpdateColumnRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		errorBody(ctx, http.StatusBadRequest, "validation_failed", err.Error())
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	t := f.tables[strings.ToLower(uri.TableID)]
	if t == nil {
		errorBody(ctx, http.StatusNotFound, "not_found", "table not found or access denied")
		return
	}
	col := t.findColumn(uri.ColumnID)
	if col == nil {
		errorBody(ctx, http.StatusNotFound, "not_found", "column not found")
		return
	}
	recorded := req
	recorded.ProcessorConfig = deepCopy(req.ProcessorConfig)
	recorded.DerivedConfig = deepCopy(req.DerivedConfig)
	recorded.DatasourceConfig = deepCopy(req.DatasourceConfig)
	recorded.OutConfig = deepCopy(req.OutConfig)
	f.columnUpdates = append(f.columnUpdates, recorded)

	if req.DisplayName != nil {
		col.DisplayName = *req.DisplayName
	}
	if req.DataType != nil {
		col.DataType = *req.DataType
	}
	if req.AccountID != nil {
		col.AccountID = req.AccountID
	}
	if ctx.GetBool("agent") {
		// agentGuardColumnUpdate keeps the stored run_settings keys a token leaves out.
		keepStoredRunSettings(col.ProcessorConfig, req.ProcessorConfig)
		keepStoredRunSettings(col.DerivedConfig, req.DerivedConfig)
		keepStoredRunSettings(col.DatasourceConfig, req.DatasourceConfig)
	}
	if req.ProcessorConfig != nil {
		col.ProcessorConfig = mergeConfig(col.ProcessorConfig, req.ProcessorConfig)
	}
	if req.DerivedConfig != nil {
		col.DerivedConfig = mergeConfig(col.DerivedConfig, req.DerivedConfig)
	}
	if req.DatasourceConfig != nil {
		col.DatasourceConfig = mergeConfig(col.DatasourceConfig, req.DatasourceConfig)
	}
	if req.OutConfig != nil {
		col.OutConfig = mergeConfig(col.OutConfig, req.OutConfig)
	}
	col.UpdatedAt = time.Now().UTC()
	ctx.JSON(http.StatusOK, gin.H{"message": "Column Updated Successfully", "data": *col})
}
