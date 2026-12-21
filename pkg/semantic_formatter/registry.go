package semantic_formatter

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
)

//go:embed registry.json
var registryJSON []byte

// SemanticType represents a semantic type definition
type SemanticType struct {
	Key         string   `json:"key"`
	DisplayName string   `json:"displayName"`
	Aliases     []string `json:"aliases"`
}

var (
	registryInit  bool
	registry      []*SemanticType
	registryByKey map[string]*SemanticType
	registryMutex sync.Mutex
)

// LoadRegistry loads the semantic type registry from embedded JSON
func LoadRegistry() error {
	registryMutex.Lock()
	defer registryMutex.Unlock()

	if registryInit {
		return nil // Already loaded
	}

	if err := json.Unmarshal(registryJSON, &registry); err != nil {
		return fmt.Errorf("failed to unmarshal registry: %w", err)
	}

	// Build lookup map by key
	registryByKey = make(map[string]*SemanticType)
	for _, st := range registry {
		registryByKey[st.Key] = st
	}

	registryInit = true
	return nil
}

// GetSemanticType retrieves a semantic type by its key
func GetSemanticType(key string) (*SemanticType, error) {
	if !registryInit {
		if err := LoadRegistry(); err != nil {
			return nil, err
		}
	}

	if st, exists := registryByKey[key]; exists {
		return st, nil
	}

	return nil, nil // Not found, but no error
}

// MatchByAlias finds a semantic type by alias, display name, or key (case-insensitive)
func MatchByAlias(alias string) (*SemanticType, error) {
	if !registryInit {
		if err := LoadRegistry(); err != nil {
			return nil, err
		}
	}

	normalized := strings.ToLower(strings.TrimSpace(alias))
	if normalized == "" {
		return nil, nil
	}

	// Check by key
	if st, exists := registryByKey[normalized]; exists {
		return st, nil
	}

	// Check by display name and aliases
	for _, st := range registry {
		if strings.ToLower(st.DisplayName) == normalized {
			return st, nil
		}
		for _, a := range st.Aliases {
			if strings.ToLower(a) == normalized {
				return st, nil
			}
		}
	}

	return nil, nil // Not found, but no error
}

// GetAllSemanticTypes returns all semantic types in the registry
func GetAllSemanticTypes() ([]*SemanticType, error) {
	if !registryInit {
		if err := LoadRegistry(); err != nil {
			return nil, err
		}
	}

	// Return a copy to prevent external modification
	result := make([]*SemanticType, len(registry))
	copy(result, registry)
	return result, nil
}
