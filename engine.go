package depexecutor

import (
	"context"
	"encoding/json"
	"fmt"
)

// FlowConfig is the top-level JSON structure that describes a flow.
type FlowConfig struct {
	Name      string       `json:"name"`
	StartNode string       `json:"startNode"`
	Nodes     []NodeConfig `json:"nodes"`
}

// LoadFlowConfig parses raw JSON into a FlowConfig and validates that
// startNode is present.
func LoadFlowConfig(raw []byte) (*FlowConfig, error) {
	var fc FlowConfig
	if err := json.Unmarshal(raw, &fc); err != nil {
		return nil, fmt.Errorf("parsing flow config: %w", err)
	}
	if fc.StartNode == "" {
		return nil, fmt.Errorf("flow %q: startNode is required", fc.Name)
	}
	return &fc, nil
}

// Engine executes a validated flow by walking the node graph from startNode
// until a terminal node is reached.
type Engine struct {
	nodes      map[string]Node
	nextByName map[string]string
	doneByName map[string]bool
	startNode  string
}

// NewEngine builds an Engine from a FlowConfig, constructing each node via the
// Registry and running DAG and input-ordering validation before returning.
func NewEngine(fc *FlowConfig, reg *Registry) (*Engine, error) {
	e := &Engine{
		nodes:      make(map[string]Node, len(fc.Nodes)),
		nextByName: make(map[string]string, len(fc.Nodes)),
		doneByName: make(map[string]bool, len(fc.Nodes)),
		startNode:  fc.StartNode,
	}

	for _, cfg := range fc.Nodes {
		node, err := reg.Build(cfg)
		if err != nil {
			return nil, fmt.Errorf("building node %q: %w", cfg.Name, err)
		}
		e.nodes[cfg.Name] = node
		e.nextByName[cfg.Name] = cfg.Next
		e.doneByName[cfg.Name] = cfg.Done
	}
	if _, ok := e.nodes[e.startNode]; !ok {
		return nil, fmt.Errorf("startNode %q not found among configured nodes", e.startNode)
	}
	if err := validateDAG(e.nodes, e.nextByName, e.startNode); err != nil {
		return nil, err
	}
	if err := validateInputs(e.nodes, e.nextByName); err != nil {
		return nil, err
	}
	return e, nil
}

func validateDAG(nodes map[string]Node, nextByName map[string]string, startNode string) error {
	adjacency := make(map[string][]string, len(nodes))
	for name, node := range nodes {
		edges := node.NextCandidates()
		if next := nextByName[name]; next != "" {
			edges = append(edges, next)
		}
		for _, target := range edges {
			if target == "" {
				continue
			}
			if _, ok := nodes[target]; !ok {
				return fmt.Errorf("node %q references unknown node %q", name, target)
			}
		}
		adjacency[name] = edges
	}

	const (
		white = iota
		gray
		black
	)
	color := make(map[string]int, len(nodes))
	var path []string
	var visit func(name string) error

	visit = func(name string) error {
		color[name] = gray
		path = append(path, name)
		for _, next := range adjacency[name] {
			if next == "" {
				continue
			}
			switch color[next] {
			case gray:
				return fmt.Errorf("cycle detected: %s -> %s", joinPath(path), next)
			case white:
				if err := visit(next); err != nil {
					return err
				}
			}
		}
		color[name] = black
		path = path[:len(path)-1]
		return nil
	}

	if color[startNode] == white {
		if err := visit(startNode); err != nil {
			return err
		}
	}

	for name := range nodes {
		if color[name] == white {
			if err := visit(name); err != nil {
				return err
			}
		}
	}
	return nil
}

// reverseAdj builds a map from each node to the nodes that point to it.
func reverseAdj(nodes map[string]Node, nextByName map[string]string) map[string][]string {
	rev := make(map[string][]string, len(nodes))
	for name := range nodes {
		rev[name] = nil
	}
	for name, node := range nodes {
		edges := node.NextCandidates()
		if next := nextByName[name]; next != "" {
			edges = append(edges, next)
		}
		for _, target := range edges {
			if target != "" {
				rev[target] = append(rev[target], name)
			}
		}
	}
	return rev
}

// ancestors returns the set of all nodes that can reach name via directed edges.
func ancestors(name string, rev map[string][]string) map[string]bool {
	visited := make(map[string]bool)
	queue := []string{name}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		for _, pred := range rev[cur] {
			if !visited[pred] {
				visited[pred] = true
				queue = append(queue, pred)
			}
		}
	}
	return visited
}

func validateInputs(nodes map[string]Node, nextByName map[string]string) error {
	rev := reverseAdj(nodes, nextByName)
	for name, node := range nodes {
		ancs := ancestors(name, rev)
		for _, input := range node.Inputs() {
			if _, exists := nodes[input]; !exists {
				return fmt.Errorf("node %q declares input from unknown node %q", name, input)
			}
			if !ancs[input] {
				return fmt.Errorf("node %q declares input from %q, but %q is not guaranteed to run before it", name, input, input)
			}
		}
	}
	return nil
}

func joinPath(path []string) string {
	out := path[0]
	for _, p := range path[1:] {
		out += " -> " + p
	}
	return out
}

// Run executes the flow, walking from startNode until a done node is reached or
// there is no next node to advance to. It returns the populated ExecutionContext
// containing every node's output keyed by node name.
func (e *Engine) Run(ctx context.Context, traceID string) (*ExecutionContext, error) {
	ec := NewExecutionContext(traceID)
	current := e.startNode

	for current != "" {
		node, ok := e.nodes[current]
		if !ok {
			return ec, fmt.Errorf("node %q not found", current)
		}
		result, err := node.Execute(ctx, ec)
		if err != nil {
			return ec, fmt.Errorf("node %q: %w", current, err)
		}
		ec.Set(current, result.Output)

		if e.doneByName[current] {
			break
		}

		next := result.NextNode
		if next == "" {
			next = e.nextByName[current]
		}
		current = next
	}

	return ec, nil
}
