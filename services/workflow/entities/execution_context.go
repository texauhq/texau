package entities

import (
	"github.com/sirupsen/logrus"
)

// WorkflowContext contains all contextual information for workflow execution
type WorkflowContext struct {
	JobID            string
	TemplateID       string
	ColumnID         *string // Nil for template-level execution
	UserID           string
	DAG              *DAG
	AvailableCredits int
	MaxInputRows     int // Limit based on credits
	Logger           *logrus.Entry
}

// IsTemplateLevelExecution returns true if this is a template-level execution
func (wc *WorkflowContext) IsTemplateLevelExecution() bool {
	return wc.ColumnID == nil || *wc.ColumnID == ""
}

// IsColumnLevelExecution returns true if this is a column-level execution
func (wc *WorkflowContext) IsColumnLevelExecution() bool {
	return wc.ColumnID != nil && *wc.ColumnID != ""
}

// DAG represents the directed acyclic graph of workflow nodes
type DAG struct {
	Nodes          map[string]*Node    // node_id -> Node
	Edges          map[string][]string // node_id -> list of node_ids it depends on
	ReverseEdges   map[string][]string // node_id -> list of node_ids that depend on it
	ExecutionOrder []string            // Topologically sorted node IDs
	Levels         [][]string          // Nodes grouped by dependency level for parallel execution
	PrimaryKeys    []string            // List of primary key node IDs
}

// NewDAG creates a new empty DAG
func NewDAG() *DAG {
	return &DAG{
		Nodes:        make(map[string]*Node),
		Edges:        make(map[string][]string),
		ReverseEdges: make(map[string][]string),
		PrimaryKeys:  []string{},
	}
}

// AddNode adds a node to the DAG
func (d *DAG) AddNode(node *Node) {
	d.Nodes[node.ID] = node
	if node.IsInput {
		d.PrimaryKeys = append(d.PrimaryKeys, node.ID)
	}
	// Initialize edges map if not exists
	if _, exists := d.Edges[node.ID]; !exists {
		d.Edges[node.ID] = []string{}
	}
	if _, exists := d.ReverseEdges[node.ID]; !exists {
		d.ReverseEdges[node.ID] = []string{}
	}
}

// AddEdge adds a dependency edge (from depends on to)
func (d *DAG) AddEdge(from, to string) {
	// from depends on to
	d.Edges[from] = append(d.Edges[from], to)
	// to is depended on by from
	d.ReverseEdges[to] = append(d.ReverseEdges[to], from)
}

// GetNode returns a node by ID
func (d *DAG) GetNode(id string) *Node {
	return d.Nodes[id]
}

// GetDependencies returns all nodes that the given node depends on
func (d *DAG) GetDependencies(nodeID string) []string {
	return d.Edges[nodeID]
}

// GetDependents returns all nodes that depend on the given node
func (d *DAG) GetDependents(nodeID string) []string {
	return d.ReverseEdges[nodeID]
}

// HasNode returns true if the DAG contains a node with the given ID
func (d *DAG) HasNode(id string) bool {
	_, exists := d.Nodes[id]
	return exists
}

// GetPrimaryKeyNodes returns all nodes marked as primary keys
func (d *DAG) GetPrimaryKeyNodes() []*Node {
	var nodes []*Node
	for _, id := range d.PrimaryKeys {
		if node := d.GetNode(id); node != nil {
			nodes = append(nodes, node)
		}
	}
	return nodes
}

// GetNodesInExecutionOrder returns nodes in topologically sorted order
func (d *DAG) GetNodesInExecutionOrder() []*Node {
	var nodes []*Node
	for _, id := range d.ExecutionOrder {
		if node := d.GetNode(id); node != nil {
			nodes = append(nodes, node)
		}
	}
	return nodes
}

// GetNodesByLevel returns nodes grouped by dependency level
// Level 0: nodes with no dependencies (or only primary keys)
// Level 1: nodes that depend on level 0
// Level 2: nodes that depend on level 0 or 1, etc.
func (d *DAG) GetNodesByLevel(level int) []*Node {
	if level < 0 || level >= len(d.Levels) {
		return nil
	}
	var nodes []*Node
	for _, id := range d.Levels[level] {
		if node := d.GetNode(id); node != nil {
			nodes = append(nodes, node)
		}
	}
	return nodes
}

// GetMaxLevel returns the maximum dependency level in the DAG
func (d *DAG) GetMaxLevel() int {
	return len(d.Levels) - 1
}

// GetDependsOnColumns returns the column IDs that the given columnID depends on
// Returns the DependsOn array from the node
func (d *DAG) GetDependsOnColumns(columnID string) []string {
	if node, exists := d.Nodes[columnID]; exists {
		return node.RunSettings.DependsOn
	}
	return []string{}
}

// GetPrimaryColumns returns all primary key column IDs
func (d *DAG) GetPrimaryColumns() []string {
	return d.PrimaryKeys
}
