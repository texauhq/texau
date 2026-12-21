package generator

import (
	"encoding/json"
	"fmt"
	"strings"

	"gopkg.in/yaml.v3"
)

// GenerateFromYAML parses YAML and generates UI layout JSON
// This is a simplified version that just generates the graph structure for UI
func GenerateFromYAML(yamlContent string) (string, error) {
	// Parse YAML into generic map
	var workflow map[string]interface{}
	if err := yaml.Unmarshal([]byte(yamlContent), &workflow); err != nil {
		return "", fmt.Errorf("failed to parse YAML: %w", err)
	}

	// Extract metadata
	metadata, _ := workflow["metadata"].(map[string]interface{})
	name, _ := metadata["name"].(string)
	description, _ := metadata["description"].(string)

	// Extract nodes
	nodesInterface, _ := workflow["nodes"].([]interface{})
	nodes := make([]map[string]interface{}, 0, len(nodesInterface))
	nodeDependencies := make(map[string][]string)

	// Process nodes and extract dependencies
	for _, nodeInterface := range nodesInterface {
		node, ok := nodeInterface.(map[string]interface{})
		if !ok {
			continue
		}

		nodeID, _ := node["id"].(string)
		nodeName, _ := node["name"].(string)
		nodeType, _ := node["type"].(string)
		isInput, _ := node["is_input"].(bool)
		dataType, _ := node["data_type"].(string)

		// Extract dependencies from various sources
		deps := make([]string, 0)

		// 1. From run_settings.depends_on
		if runSettings, ok := node["run_settings"].(map[string]interface{}); ok {
			if dependsOn, ok := runSettings["depends_on"].([]interface{}); ok {
				for _, dep := range dependsOn {
					if depStr, ok := dep.(string); ok {
						deps = append(deps, depStr)
					}
				}
			}
		}

		// 2. From column_config.input_mapping.source_column
		if columnConfig, ok := node["column_config"].(map[string]interface{}); ok {
			if inputMapping, ok := columnConfig["input_mapping"].(map[string]interface{}); ok {
				if sourceColumn, ok := inputMapping["source_column"].(string); ok && sourceColumn != "" {
					deps = append(deps, sourceColumn)
				}
			}

			// 3. From formula (extract {{column_id}} patterns)
			if formula, ok := columnConfig["formula"].(string); ok && formula != "" {
				formulaDeps := extractColumnIDsFromFormula(formula)
				deps = append(deps, formulaDeps...)
			}
		}

		// Remove duplicates
		uniqueDeps := make(map[string]bool)
		for _, dep := range deps {
			uniqueDeps[dep] = true
		}
		deps = make([]string, 0, len(uniqueDeps))
		for dep := range uniqueDeps {
			deps = append(deps, dep)
		}

		nodeDependencies[nodeID] = deps

		// Build node for output
		nodeMap := map[string]interface{}{
			"id":   nodeID,
			"name": nodeName,
			"type": nodeType,
		}

		if len(deps) > 0 {
			nodeMap["depends_on"] = deps
		}
		if dataType != "" {
			nodeMap["data_type"] = dataType
		}
		if isInput {
			nodeMap["is_input"] = true
		}

		nodes = append(nodes, nodeMap)
	}

	nodeDepth, maxDepth, err := calculateNodeDepths(nodeDependencies)
	if err != nil {
		return "", err
	}

	// Add layer info to nodes
	for _, node := range nodes {
		if nodeID, ok := node["id"].(string); ok {
			node["layer"] = nodeDepth[nodeID]
		}
	}

	// Create edges for graph visualization
	edges := make([]map[string]interface{}, 0)
	for nodeID, deps := range nodeDependencies {
		for _, depID := range deps {
			edges = append(edges, map[string]interface{}{
				"from": depID,
				"to":   nodeID,
			})
		}
	}

	// Build UI layout structure
	uiLayout := map[string]interface{}{
		"workflow":    name,
		"description": description,
		"type":        "graph",
		"nodes":       nodes,
		"edges":       edges,
		"max_depth":   maxDepth,
	}

	// Marshal to JSON
	jsonBytes, err := json.Marshal(uiLayout)
	if err != nil {
		return "", fmt.Errorf("failed to marshal UI layout to JSON: %w", err)
	}

	return string(jsonBytes), nil
}

const maxDAGDepth = 512

func calculateNodeDepths(dependencies map[string][]string) (map[string]int, int, error) {
	nodeDepth := make(map[string]int, len(dependencies))
	visiting := make(map[string]bool)
	depthError := fmt.Errorf("workflow DAG exceeds maximum depth of %d", maxDAGDepth)

	var calculateDepth func(string, int) (int, error)
	calculateDepth = func(nodeID string, pathDepth int) (int, error) {
		if visiting[nodeID] {
			return 0, fmt.Errorf("workflow DAG contains a dependency cycle at node %q", nodeID)
		}
		if pathDepth > maxDAGDepth {
			return 0, depthError
		}
		if depth, exists := nodeDepth[nodeID]; exists {
			if pathDepth+depth > maxDAGDepth {
				return 0, depthError
			}
			return depth, nil
		}

		visiting[nodeID] = true
		depth := 0
		for _, dependency := range dependencies[nodeID] {
			dependencyDepth, err := calculateDepth(dependency, pathDepth+1)
			if err != nil {
				return 0, err
			}
			depth = max(depth, dependencyDepth+1)
		}
		delete(visiting, nodeID)
		nodeDepth[nodeID] = depth
		return depth, nil
	}

	maxDepth := 0
	for nodeID := range dependencies {
		depth, err := calculateDepth(nodeID, 0)
		if err != nil {
			return nil, 0, err
		}
		maxDepth = max(maxDepth, depth)
	}
	return nodeDepth, maxDepth, nil
}

// extractColumnIDsFromFormula extracts column IDs from {{column_id}} patterns in formulas
func extractColumnIDsFromFormula(formula string) []string {
	var deps []string
	start := 0
	for {
		openIdx := strings.Index(formula[start:], "{{")
		if openIdx == -1 {
			break
		}
		openIdx += start
		closeIdx := strings.Index(formula[openIdx:], "}}")
		if closeIdx == -1 {
			break
		}
		closeIdx += openIdx

		colID := strings.TrimSpace(formula[openIdx+2 : closeIdx])
		if colID != "" {
			deps = append(deps, colID)
		}
		start = closeIdx + 2
	}
	return deps
}
