package services

import (
	"testing"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
)

func TestConvertWaterfallParentToNode_SingleOutputWaterfall(t *testing.T) {
	parentID := "parent-col-uuid"
	columnKey := "enriched_email"

	sourceA := "source-a-uuid"
	sourceB := "source-b-uuid"
	sourceEmail1 := "source-email-1-uuid"
	sourceEmail2 := "source-email-2-uuid"
	providerOutputTarget := "provider-output-target-uuid"

	keyMap := map[string]string{
		sourceA:              "first_name",
		sourceB:              "last_name",
		sourceEmail1:         "primary_email",
		sourceEmail2:         "secondary_email",
		providerOutputTarget: columnKey,
	}

	parent := models.TableColumn{
		ID:            parentID,
		ColumnType:    "derived",
		DisplayName:   "Enriched Email",
		DataType:      "text",
		DerivedConfig: map[string]interface{}{},
	}

	provider1 := models.TableColumn{
		ID:         "provider-1",
		ColumnType: "processor",
		ProcessorConfig: map[string]interface{}{
			"waterfall_template_id": "wf-template-1",
			"input_mapping": map[string]interface{}{
				"first_name": sourceA,
				"email":      sourceEmail1,
			},
			"output_mapping": map[string]interface{}{
				"email": providerOutputTarget,
			},
		},
	}
	provider2 := models.TableColumn{
		ID:         "provider-2",
		ColumnType: "processor",
		ProcessorConfig: map[string]interface{}{
			"waterfall_template_id": "wf-template-1",
			"input_mapping": map[string]interface{}{
				"last_name": sourceB,
				"email":     sourceEmail2, // duplicate key: first provider should win
			},
			"output_mapping": map[string]interface{}{
				"email": providerOutputTarget,
			},
		},
	}

	node, err := convertWaterfallParentToNode(
		&parent,
		columnKey,
		keyMap,
		map[string]string{},
		map[string]string{},
		[]models.TableColumn{provider1, provider2},
		map[string]bool{},
		[]models.TableColumn{parent, provider1, provider2},
	)
	if err != nil {
		t.Fatalf("expected no error, got: %v", err)
	}

	if node.ColumnConfig == nil {
		t.Fatal("expected column_config to be populated")
	}
	if node.ColumnConfig.WaterfallTemplateID != "wf-template-1" {
		t.Fatalf("expected waterfall_template_id wf-template-1, got %q", node.ColumnConfig.WaterfallTemplateID)
	}

	gotInput := node.ColumnConfig.InputMapping
	if gotInput["first_name"] != "first_name" {
		t.Fatalf("expected first_name mapping to first_name key, got %q", gotInput["first_name"])
	}
	if gotInput["last_name"] != "last_name" {
		t.Fatalf("expected last_name mapping to last_name key, got %q", gotInput["last_name"])
	}
	if gotInput["email"] != "primary_email" {
		t.Fatalf("expected duplicate key 'email' to keep first provider value primary_email, got %q", gotInput["email"])
	}

	gotOutput := node.ColumnConfig.OutputMapping
	if gotOutput["email"] != columnKey {
		t.Fatalf("expected output_mapping[email] to %q, got %q", columnKey, gotOutput["email"])
	}
}

func TestConvertWaterfallParentToNode_MultiOutputWaterfall(t *testing.T) {
	parentID := "parent-col-uuid"
	columnKey := "people_enrichment"

	sourceA := "source-a-uuid"
	sourceB := "source-b-uuid"

	childCompany := "child-company-uuid"
	childTitle := "child-title-uuid"
	childHeadline := "child-headline-uuid"

	keyMap := map[string]string{
		sourceA:       "profile_url",
		sourceB:       "domain",
		childCompany:  "company",
		childTitle:    "title",
		childHeadline: "headline",
	}

	parent := models.TableColumn{
		ID:          parentID,
		ColumnType:  "derived",
		DisplayName: "People Enrichment",
		DataType:    "json",
	}

	provider1 := models.TableColumn{
		ID:         "provider-1",
		ColumnType: "processor",
		ProcessorConfig: map[string]interface{}{
			"waterfall_template_id": "wf-template-2",
			"input_mapping": map[string]interface{}{
				"profile_url": sourceA,
			},
			"output_mapping": map[string]interface{}{
				"company": childCompany,
				"title":   childTitle,
			},
		},
	}
	provider2 := models.TableColumn{
		ID:         "provider-2",
		ColumnType: "processor",
		ProcessorConfig: map[string]interface{}{
			"waterfall_template_id": "wf-template-2",
			"input_mapping": map[string]interface{}{
				"domain": sourceB,
			},
			"output_mapping": map[string]interface{}{
				"headline": childHeadline,
				"title":    childTitle, // duplicate output key: first provider should win
			},
		},
	}

	node, err := convertWaterfallParentToNode(
		&parent,
		columnKey,
		keyMap,
		map[string]string{},
		map[string]string{},
		[]models.TableColumn{provider1, provider2},
		map[string]bool{},
		[]models.TableColumn{parent, provider1, provider2},
	)
	if err != nil {
		t.Fatalf("expected no error, got: %v", err)
	}

	if node.ColumnConfig == nil {
		t.Fatal("expected column_config to be populated")
	}
	if node.ColumnConfig.WaterfallTemplateID != "wf-template-2" {
		t.Fatalf("expected waterfall_template_id wf-template-2, got %q", node.ColumnConfig.WaterfallTemplateID)
	}

	gotInput := node.ColumnConfig.InputMapping
	if gotInput["profile_url"] != "profile_url" {
		t.Fatalf("expected profile_url mapping to profile_url key, got %q", gotInput["profile_url"])
	}
	if gotInput["domain"] != "domain" {
		t.Fatalf("expected domain mapping to domain key, got %q", gotInput["domain"])
	}

	gotOutput := node.ColumnConfig.OutputMapping
	if gotOutput["company"] != "company" {
		t.Fatalf("expected output_mapping[company] to company, got %q", gotOutput["company"])
	}
	if gotOutput["title"] != "title" {
		t.Fatalf("expected output_mapping[title] to title, got %q", gotOutput["title"])
	}
	if gotOutput["headline"] != "headline" {
		t.Fatalf("expected output_mapping[headline] to headline, got %q", gotOutput["headline"])
	}
}
