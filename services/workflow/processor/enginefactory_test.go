package workflow

import (
	"context"
	"testing"

	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
	"github.com/texauhq/texau-v3-workflows/services/workflow/utils"
)

func TestEngineFactory_GetEngine(t *testing.T) {
	// Create a mock engine factory
	factory := &EngineFactory{
		staticEngine:     &mockEngine{engineType: "static"},
		datasourceEngine: &mockEngine{engineType: "datasource"},
		processorEngine:  &mockEngine{engineType: "processor"},
		derivedEngine:    &mockEngine{engineType: "derived"},
		outputEngine:     &mockEngine{engineType: "out"},
	}

	tests := []struct {
		name        string
		nodeType    string
		expectError bool
		expectType  string
	}{
		{
			name:        "static engine",
			nodeType:    "static",
			expectError: false,
			expectType:  "static",
		},
		{
			name:        "datasource engine",
			nodeType:    "datasource",
			expectError: false,
			expectType:  "datasource",
		},
		{
			name:        "processor engine",
			nodeType:    "processor",
			expectError: false,
			expectType:  "processor",
		},
		{
			name:        "derived engine",
			nodeType:    "derived",
			expectError: false,
			expectType:  "derived",
		},
		{
			name:        "output engine",
			nodeType:    "out",
			expectError: false,
			expectType:  "out",
		},
		{
			name:        "unknown engine type",
			nodeType:    "unknown",
			expectError: true,
		},
		{
			name:        "empty engine type",
			nodeType:    "",
			expectError: true,
		},
		{
			name:        "invalid engine type",
			nodeType:    "invalid_type",
			expectError: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			engine, err := factory.GetEngine(tt.nodeType)

			if tt.expectError {
				if err == nil {
					t.Errorf("Expected error for node type %q, got nil", tt.nodeType)
				}
				if engine != nil {
					t.Errorf("Expected nil engine for node type %q, got %v", tt.nodeType, engine)
				}
			} else {
				if err != nil {
					t.Errorf("Unexpected error for node type %q: %v", tt.nodeType, err)
				}
				if engine == nil {
					t.Errorf("Expected non-nil engine for node type %q", tt.nodeType)
				} else if engine.GetType() != tt.expectType {
					t.Errorf("Expected engine type %q, got %q", tt.expectType, engine.GetType())
				}
			}
		})
	}
}

func TestEngineFactory_ValidateNode(t *testing.T) {
	factory := &EngineFactory{
		staticEngine:     &mockEngine{engineType: "static", validateErr: nil},
		datasourceEngine: &mockEngine{engineType: "datasource", validateErr: nil},
		processorEngine:  &mockEngine{engineType: "processor", validateErr: nil},
	}

	tests := []struct {
		name        string
		nodeType    string
		node        *entities.Node
		expectError bool
	}{
		{
			name:     "valid static node",
			nodeType: "static",
			node: &entities.Node{
				ID:      "node1",
				Type:    "static",
				IsInput: true,
			},
			expectError: false,
		},
		{
			name:     "valid datasource node",
			nodeType: "datasource",
			node: &entities.Node{
				ID:   "node2",
				Type: "datasource",
			},
			expectError: false,
		},
		{
			name:     "valid processor node",
			nodeType: "processor",
			node: &entities.Node{
				ID:   "node3",
				Type: "processor",
			},
			expectError: false,
		},
		{
			name:        "unknown node type",
			nodeType:    "unknown",
			node:        &entities.Node{ID: "node4", Type: "unknown"},
			expectError: true,
		},
		{
			name:        "nil node",
			nodeType:    "static",
			node:        nil,
			expectError: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := factory.ValidateNode(tt.nodeType, tt.node)

			if tt.expectError {
				if err == nil {
					t.Errorf("Expected error for node type %q, got nil", tt.nodeType)
				}
			} else {
				if err != nil {
					t.Errorf("Unexpected error for node type %q: %v", tt.nodeType, err)
				}
			}
		})
	}
}

// mockEngine is a mock implementation of ColumnEngine for testing
type mockEngine struct {
	engineType  string
	validateErr error
}

func (m *mockEngine) Execute(ctx context.Context, req *utils.ExecutionRequest) (*utils.ExecutionResult, error) {
	return nil, nil
}

func (m *mockEngine) GetType() string {
	return m.engineType
}

func (m *mockEngine) Validate(node *entities.Node) error {
	return m.validateErr
}
