package depexecutor

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

// Node is the unit of work in a flow. Each implementation performs a discrete
// action, reads from the ExecutionContext, and returns a NodeResult that
// carries its output and an optional next-node override for branching.
type Node interface {
	// Name returns the unique identifier for this node within the flow.
	Name() string
	// Execute performs the node's action and returns its output. The returned
	// NextNode, if non-empty, overrides the static "next" field in the config.
	Execute(ctx context.Context, ec *ExecutionContext) (NodeResult, error)
	// NextCandidates returns all node names this node may route to dynamically.
	// Used by the engine at startup to validate graph edges before execution.
	NextCandidates() []string
	// Inputs returns the names of nodes whose output this node reads from the
	// ExecutionContext. The engine verifies at startup that every declared input
	// is an ancestor of this node in the graph.
	Inputs() []string
	// Outputs returns the context keys this node writes. By convention every
	// node writes exactly one key equal to its own name.
	Outputs() []string
}

// NodeResult is the value returned by Node.Execute.
type NodeResult struct {
	Output   any
	NextNode string // non-empty overrides the static "next" from config
}

// NodeConfig is the JSON representation of a single node in a FlowConfig.
type NodeConfig struct {
	Name   string          `json:"name"`
	Type   string          `json:"type"`
	Next   string          `json:"next,omitempty"`
	Done   bool            `json:"done,omitempty"`
	Params json.RawMessage `json:"params"`
}

// NodeFactory constructs a Node from its config. Register one per node type.
type NodeFactory func(cfg NodeConfig) (Node, error)

// Registry maps type strings to their NodeFactory functions.
type Registry struct {
	factories map[string]NodeFactory
}

// NewRegistry returns an empty Registry.
func NewRegistry() *Registry {
	return &Registry{factories: map[string]NodeFactory{}}
}

// Register adds a factory for the given node type string.
func (r *Registry) Register(nodeType string, f NodeFactory) {
	r.factories[nodeType] = f
}

// sourceNodeName extracts the top-level node name from a JSONPath expression.
// "$.fetch_todo.title" -> "fetch_todo"
func sourceNodeName(path string) string {
	s := strings.TrimPrefix(path, "$.")
	if i := strings.IndexByte(s, '.'); i != -1 {
		return s[:i]
	}
	return s
}

// Build constructs the Node described by cfg using the registered factory for cfg.Type.
func (r *Registry) Build(cfg NodeConfig) (Node, error) {
	f, ok := r.factories[cfg.Type]
	if !ok {
		return nil, fmt.Errorf("unknown node type %q", cfg.Type)
	}
	return f(cfg)
}
