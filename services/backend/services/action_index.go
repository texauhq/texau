package services

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
)

const (
	actionBucketProcessor  = "processor_actions"
	actionBucketDatasource = "datasource_actions"
	actionBucketCRMIn      = "crm_incoming"
	actionBucketCRMOut     = "crm_outgoing"
)

func (s *service) refreshActionSearchIndex(ctx context.Context, actionID string, regenerateRagDescription bool) {
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()

	action, err := s.repo.GetActionByID(ctx, actionID)
	if err != nil {
		s.logger.WithError(ctx, err).Error("Failed to load action for search indexing", "actionId", actionID)
		return
	}

	if regenerateRagDescription {
		action = s.regenerateRagDescription(ctx, action)
	}

	if err := s.reindexActionV2Collections(ctx, action); err != nil {
		s.logger.WithError(ctx, err).Error("Failed to sync action into Qdrant v2 collections", "actionId", actionID)
		return
	}

	s.logger.Info(ctx, "Action search index sync completed", "actionId", actionID)
}

func (s *service) regenerateRagDescription(ctx context.Context, action *models.ActionRegistry) *models.ActionRegistry {
	if action == nil {
		return action
	}

	s.logger.Infof(ctx, "[action-index] Regenerating ragDescription for action %s", action.ID)

	actionData, err := s.convertActionToData(action)
	if err != nil {
		s.logger.WithError(ctx, err).Errorf("[action-index] Could not convert action %s for ragDescription generation", action.ID)
		return action
	}

	ragDesc, err := s.GenerateRagDescription(ctx, actionData)
	if err != nil {
		s.logger.WithError(ctx, err).Errorf("[action-index] Could not generate ragDescription for action %s", action.ID)
		return action
	}

	updateAction := &models.ActionRegistry{
		RagDescription: &ragDesc,
	}
	if err := s.repo.UpdateAction(ctx, action.ID, updateAction); err != nil {
		s.logger.WithError(ctx, err).Errorf("[action-index] Could not persist ragDescription for action %s", action.ID)
	} else {
		action.RagDescription = &ragDesc
		s.logger.Infof(ctx, "[action-index] ragDescription updated for action %s", action.ID)
	}

	return action
}

func (s *service) reindexActionV2Collections(ctx context.Context, action *models.ActionRegistry) error {
	if action == nil {
		return fmt.Errorf("action cannot be nil")
	}

	if s.qdrantClient == nil || s.pkgOpenAIClient == nil || (s.config != nil && strings.TrimSpace(s.config.OpenAIAPIKey) == "") {
		return nil
	}

	if action.Package == nil {
		return fmt.Errorf("action %s missing package preload", action.ID)
	}

	normalizedLabels := normalizeActionLabels(action.ActionLabels)
	bucket := classifyActionForV2(action, action.Package, normalizedLabels)
	collections := s.v2QdrantCollections()

	for _, collection := range collections {
		if err := s.qdrantClient.DeletePoint(ctx, action.ID, collection); err != nil {
			return fmt.Errorf("delete point from collection %s: %w", collection, err)
		}
	}

	if bucket == "" {
		s.logger.Info(ctx, "Action does not match any v2 qdrant bucket; removed stale memberships only", "actionId", action.ID)
		return nil
	}

	collection, err := s.qdrantCollectionForBucket(bucket)
	if err != nil {
		return err
	}

	text, payload, err := buildActionV2Document(action, action.Package, normalizedLabels)
	if err != nil {
		return err
	}

	embeddings, err := s.pkgOpenAIClient.CreateEmbedding(ctx, []string{text})
	if err != nil {
		return fmt.Errorf("generate embedding: %w", err)
	}
	if len(embeddings) == 0 || len(embeddings[0]) == 0 {
		return fmt.Errorf("empty embedding returned for action %s", action.ID)
	}

	point := &clients.QdrantPoint{
		ID:         action.ID,
		Collection: collection,
		Vector:     embeddings[0],
		Payload:    payload,
	}

	if err := s.qdrantClient.UpsertPoint(ctx, point); err != nil {
		return fmt.Errorf("upsert point into collection %s: %w", collection, err)
	}

	s.logger.Info(ctx, "Action indexed into qdrant v2 collection", "actionId", action.ID, "bucket", bucket, "collection", collection)
	return nil
}

func (s *service) v2QdrantCollections() []string {
	return uniqueNonEmptyCollectionNames(
		s.config.QdrantProcessorCollection,
		s.config.QdrantDatasourceCollection,
		s.config.QdrantCRMInCollection,
		s.config.QdrantCRMOutCollection,
	)
}

func (s *service) qdrantCollectionForBucket(bucket string) (string, error) {
	switch bucket {
	case actionBucketProcessor:
		return s.config.QdrantProcessorCollection, nil
	case actionBucketDatasource:
		return s.config.QdrantDatasourceCollection, nil
	case actionBucketCRMIn:
		return s.config.QdrantCRMInCollection, nil
	case actionBucketCRMOut:
		return s.config.QdrantCRMOutCollection, nil
	default:
		return "", fmt.Errorf("unknown action bucket %q", bucket)
	}
}

func normalizeActionLabels(raw models.JSONBRaw) map[string]interface{} {
	if len(raw) == 0 {
		return map[string]interface{}{}
	}

	var labels map[string]interface{}
	if err := json.Unmarshal(raw, &labels); err == nil && labels != nil {
		return labels
	}

	var encoded string
	if err := json.Unmarshal(raw, &encoded); err != nil {
		return map[string]interface{}{}
	}

	if err := json.Unmarshal([]byte(encoded), &labels); err != nil || labels == nil {
		return map[string]interface{}{}
	}

	return labels
}

func hasCRMCategory(categories []string) bool {
	for _, category := range categories {
		if strings.EqualFold(strings.TrimSpace(category), "crm") {
			return true
		}
	}
	return false
}

func classifyActionForV2(action *models.ActionRegistry, pkg *models.ActionPackage, labels map[string]interface{}) string {
	if action == nil || pkg == nil {
		return ""
	}

	isProcessorMultiOutput, _ := labels["isProcessorMultiOutput"].(bool)
	if pkg.IsTexauProvided {
		if isProcessorMultiOutput {
			return actionBucketDatasource
		}
		return actionBucketProcessor
	}

	hasCRMBucket := hasCRMCategory(action.Categories)
	if hasCRMBucket && action.OutputsMultipleResults {
		return actionBucketCRMIn
	}
	if !hasCRMBucket {
		return ""
	}

	direction := strings.ToLower(strings.TrimSpace(fmt.Sprint(labels["direction"])))
	if (direction == "outgoing" || direction == "outbound") && !action.OutputsMultipleResults {
		return actionBucketCRMOut
	}

	return ""
}

func buildActionV2Document(
	action *models.ActionRegistry,
	pkg *models.ActionPackage,
	normalizedLabels map[string]interface{},
) (string, map[string]interface{}, error) {
	if action == nil {
		return "", nil, fmt.Errorf("action cannot be nil")
	}
	if pkg == nil {
		return "", nil, fmt.Errorf("package cannot be nil")
	}

	var inputSchema []responses.InputParameter
	if len(action.InputParameterSchema) > 0 {
		if err := json.Unmarshal(action.InputParameterSchema, &inputSchema); err != nil {
			return "", nil, fmt.Errorf("unmarshal input schema: %w", err)
		}
	}

	var outputSchema []responses.OutputParameter
	if len(action.OutputParameterSchema) > 0 {
		if err := json.Unmarshal(action.OutputParameterSchema, &outputSchema); err != nil {
			return "", nil, fmt.Errorf("unmarshal output schema: %w", err)
		}
	}

	description := ""
	if action.RagDescription != nil && strings.TrimSpace(*action.RagDescription) != "" {
		description = strings.TrimSpace(*action.RagDescription)
	} else if action.Description != nil {
		description = strings.TrimSpace(*action.Description)
	}

	inputNames := make([]string, 0, len(inputSchema))
	requiredInputs := make([]map[string]string, 0, len(inputSchema))
	for _, input := range inputSchema {
		if input.Name == "" {
			continue
		}
		inputNames = append(inputNames, input.Name)
		if !input.Optional {
			requiredInputs = append(requiredInputs, map[string]string{
				"id":            input.Name,
				"semantic_type": input.DataSemanticType,
			})
		}
	}

	outputNames := make([]string, 0, len(outputSchema))
	providedOutputs := make([]map[string]string, 0, len(outputSchema))
	for _, output := range outputSchema {
		if output.Name == "" {
			continue
		}
		outputNames = append(outputNames, output.Name)
		providedOutputs = append(providedOutputs, map[string]string{
			"id":            output.Name,
			"semantic_type": output.DataSemanticType,
		})
	}

	embedText := buildActionV2EmbeddingText(action.DisplayName, description, outputNames, inputNames)

	payload := map[string]interface{}{
		"action_id":                action.ID,
		"action_key":               action.ActionKey,
		"display_name":             action.DisplayName,
		"description":              derefString(action.Description),
		"categories":               action.Categories,
		"is_public":                action.IsPublic,
		"is_active":                action.IsActive,
		"package_id":               derefString(action.PackageID),
		"package_key":              pkg.PackageKey,
		"package_display_name":     pkg.DisplayName,
		"package_icon_url":         derefString(pkg.IconURL),
		"is_texau_provided":        pkg.IsTexauProvided,
		"outputs_multiple_results": action.OutputsMultipleResults,
		"actionLabels":             normalizedLabels,
		"input_parameter_schema":   inputSchema,
		"output_parameter_schema":  outputSchema,
		"provides_outputs":         providedOutputs,
		"requires_inputs":          requiredInputs,
		"pricing_config":           normalizeJSONRawObject(action.PricingConfig),
	}

	return embedText, payload, nil
}

func buildActionV2EmbeddingText(displayName, description string, outputNames, inputNames []string) string {
	outputs := "none"
	if len(outputNames) > 0 {
		outputs = strings.Join(outputNames, ", ")
	}

	inputs := "none"
	if len(inputNames) > 0 {
		inputs = strings.Join(inputNames, ", ")
	}

	return fmt.Sprintf("%s. %s. Outputs: %s. Inputs: %s.", displayName, description, outputs, inputs)
}

func normalizeJSONRawObject(raw models.JSONBRaw) interface{} {
	if len(raw) == 0 {
		return map[string]interface{}{}
	}

	var decoded interface{}
	if err := json.Unmarshal(raw, &decoded); err == nil {
		return decoded
	}

	var encoded string
	if err := json.Unmarshal(raw, &encoded); err != nil {
		return map[string]interface{}{}
	}

	if err := json.Unmarshal([]byte(encoded), &decoded); err != nil {
		return map[string]interface{}{}
	}

	return decoded
}

func derefString(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func uniqueNonEmptyCollectionNames(values ...string) []string {
	seen := make(map[string]struct{}, len(values))
	result := make([]string, 0, len(values))
	for _, value := range values {
		if value == "" {
			continue
		}
		if _, exists := seen[value]; exists {
			continue
		}
		seen[value] = struct{}{}
		result = append(result, value)
	}
	return result
}
