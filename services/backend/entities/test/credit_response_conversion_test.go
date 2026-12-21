package test

import (
	"testing"
	"time"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
)

func TestToTableResponse_ConvertsMillicreditsToFractionalCredits(t *testing.T) {
	table := &models.TableInstance{
		ID:                 "table-1",
		Name:               "Prospects",
		Status:             models.TableInstanceStatusDraft,
		CreditCostEstimate: 1, // 0.001 credits
	}

	resp := responses.ToTableResponse(table, "")
	if resp == nil {
		t.Fatal("expected non-nil table response")
	}
	if resp.CreditCostEstimate != 0.001 {
		t.Fatalf("expected creditCostEstimate 0.001, got %f", resp.CreditCostEstimate)
	}
}

func TestToTableResponse_ConvertsColumnMillicreditsToFractionalCredits(t *testing.T) {
	columnCredits := 1500 // 1.5 credits
	table := &models.TableInstance{
		ID:                 "table-1",
		Name:               "AI Table",
		Status:             models.TableInstanceStatusDraft,
		CreditCostEstimate: 1000,
		Columns: []models.TableColumn{
			{
				ID:          "col-1",
				ColumnName:  "ai_output",
				DisplayName: "AI Output",
				ColumnType:  "processor",
				DataType:    "text",
				Credits:     &columnCredits,
			},
		},
	}

	resp := responses.ToTableResponse(table, "")
	if resp == nil {
		t.Fatal("expected non-nil table response")
	}
	if len(resp.Columns) != 1 {
		t.Fatalf("expected 1 column, got %d", len(resp.Columns))
	}
	if resp.Columns[0].Credits == nil {
		t.Fatal("expected non-nil column credits")
	}
	if *resp.Columns[0].Credits != 1.5 {
		t.Fatalf("expected column credits 1.5, got %f", *resp.Columns[0].Credits)
	}
}

func TestPromptResponses_ConvertMillicreditsToFractionalCredits(t *testing.T) {
	model := &models.AIModel{
		ID:                 "model-1",
		Name:               "mini",
		Provider:           "openai",
		ModelKey:           "gpt-5-mini",
		CreditCostEstimate: 1, // 0.001 credits
		IsActive:           true,
	}

	prompt := &models.Prompt{
		ID:                 "prompt-1",
		Name:               "p1",
		Description:        "test",
		ModelID:            model.ID,
		Model:              model,
		Source:             models.PromptSourceUser,
		CreditCostEstimate: 1, // ignored when model preloaded
		OutputType:         "text",
		MaxInputCharacter:  1000,
		MaxOutputTokens:    200,
		CreatedByUserID:    "user-1",
	}

	listResp := responses.ToPromptListItemResponse(prompt)
	if listResp == nil {
		t.Fatal("expected non-nil prompt list response")
	}
	if listResp.CreditCostEstimate != 0.001 {
		t.Fatalf("expected list creditCostEstimate 0.001, got %f", listResp.CreditCostEstimate)
	}

	detailResp := responses.ToPromptResponse(prompt)
	if detailResp == nil {
		t.Fatal("expected non-nil prompt detail response")
	}
	if detailResp.CreditCostEstimate != 0.001 {
		t.Fatalf("expected detail creditCostEstimate 0.001, got %f", detailResp.CreditCostEstimate)
	}

	modelResp := responses.ToAIModelResponse(model)
	if modelResp == nil {
		t.Fatal("expected non-nil ai model response")
	}
	if modelResp.CreditCostEstimate != 0.001 {
		t.Fatalf("expected ai model creditCostEstimate 0.001, got %f", modelResp.CreditCostEstimate)
	}
}

func TestToTemplateResponse_ConvertsMillicreditsAndPreservesNil(t *testing.T) {
	credits := 2500 // 2.5 credits
	tmpl := &models.TableTemplate{
		ID:                 "tmpl-1",
		TemplateKey:        "k1",
		TemplateName:       "Template 1",
		CreditCostEstimate: &credits,
	}

	resp := responses.ToTemplateResponse(tmpl)
	if resp == nil {
		t.Fatal("expected non-nil template response")
	}
	if resp.CreditCostEstimate == nil {
		t.Fatal("expected non-nil creditCostEstimate")
	}
	if *resp.CreditCostEstimate != 2.5 {
		t.Fatalf("expected template creditCostEstimate 2.5, got %f", *resp.CreditCostEstimate)
	}

	tmpl.CreditCostEstimate = nil
	respNil := responses.ToTemplateResponse(tmpl)
	if respNil == nil {
		t.Fatal("expected non-nil template response for nil credits case")
	}
	if respNil.CreditCostEstimate != nil {
		t.Fatalf("expected nil creditCostEstimate, got %v", *respNil.CreditCostEstimate)
	}
}

func TestWaterfallTemplateResponses_ConvertMillicredits(t *testing.T) {
	credits := 1001 // 1.001 credits
	now := time.Now()
	wf := &models.WaterfallTemplate{
		ID:                 "wf-1",
		TemplateKey:        "wk1",
		TemplateName:       "Waterfall 1",
		CreditCostEstimate: &credits,
		CreatedAt:          now,
		UpdatedAt:          now,
	}

	resp := responses.ToWaterfallTemplateResponse(wf)
	if resp == nil {
		t.Fatal("expected non-nil waterfall template response")
	}
	if resp.CreditCostEstimate == nil {
		t.Fatal("expected non-nil waterfall creditCostEstimate")
	}
	if *resp.CreditCostEstimate != 1.001 {
		t.Fatalf("expected waterfall creditCostEstimate 1.001, got %f", *resp.CreditCostEstimate)
	}

	respWithActions := responses.ToWaterfallTemplateResponseWithActions(wf, nil)
	if respWithActions == nil {
		t.Fatal("expected non-nil waterfall template response with actions")
	}
	if respWithActions.CreditCostEstimate == nil {
		t.Fatal("expected non-nil waterfall creditCostEstimate in with-actions response")
	}
	if *respWithActions.CreditCostEstimate != 1.001 {
		t.Fatalf("expected waterfall (with actions) creditCostEstimate 1.001, got %f", *respWithActions.CreditCostEstimate)
	}
}
