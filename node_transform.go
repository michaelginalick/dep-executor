package depexecutor

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

// FieldMapping describes a single field projection from the ExecutionContext
// into the transform output. SourcePath is a JSONPath expression; DestPath uses
// dot notation to set nested keys. Cast optionally coerces the value to
// "string", "int", or "bool".
type FieldMapping struct {
	SourcePath string `json:"source_path"`
	DestPath   string `json:"dest_path"`
	Cast       string `json:"cast,omitempty"`
}

// TransformNodeParams holds the configuration for a TRANSFORM node.
type TransformNodeParams struct {
	Mappings []FieldMapping `json:"mappings"`
}

type TransformNode struct {
	name   string
	params TransformNodeParams
}

// NewTransformNode is the NodeFactory for TRANSFORM nodes.
func NewTransformNode(cfg NodeConfig) (Node, error) {
	var p TransformNodeParams
	if err := json.Unmarshal(cfg.Params, &p); err != nil {
		return nil, fmt.Errorf("parsing params for %q: %w", cfg.Name, err)
	}
	if len(p.Mappings) == 0 {
		return nil, fmt.Errorf("transform node %q has no mappings", cfg.Name)
	}
	return &TransformNode{name: cfg.Name, params: p}, nil
}

func (n *TransformNode) Name() string      { return n.name }
func (n *TransformNode) Outputs() []string { return []string{n.name} }

func (n *TransformNode) Inputs() []string {
	seen := map[string]bool{}
	var inputs []string
	for _, m := range n.params.Mappings {
		name := sourceNodeName(m.SourcePath)
		if name != "" && !seen[name] {
			seen[name] = true
			inputs = append(inputs, name)
		}
	}
	return inputs
}

func (n *TransformNode) NextCandidates() []string { return nil }

// Execute resolves each mapping's source path from the ExecutionContext,
// optionally casts the value, and writes the results into a new output map.
func (n *TransformNode) Execute(ctx context.Context, ec *ExecutionContext) (NodeResult, error) {
	out := map[string]any{}
	for _, m := range n.params.Mappings {
		v, err := ec.Resolve(m.SourcePath)
		if err != nil {
			return NodeResult{}, fmt.Errorf("mapping %q -> %q: %w", m.SourcePath, m.DestPath, err)
		}
		cv, err := castValue(v, m.Cast)
		if err != nil {
			return NodeResult{}, fmt.Errorf("mapping %q -> %q: %w", m.SourcePath, m.DestPath, err)
		}
		setDotted(out, m.DestPath, cv)
	}
	return NodeResult{Output: out}, nil
}

func castValue(v any, cast string) (any, error) {
	switch cast {
	case "", "none":
		return v, nil
	case "string":
		return fmt.Sprintf("%v", v), nil
	case "int":
		switch t := v.(type) {
		case float64:
			return int(t), nil
		case string:
			return strconv.Atoi(t)
		default:
			return nil, fmt.Errorf("cannot cast %T to int", v)
		}
	case "bool":
		switch t := v.(type) {
		case bool:
			return t, nil
		case string:
			return strconv.ParseBool(t)
		default:
			return nil, fmt.Errorf("cannot cast %T to bool", v)
		}
	default:
		return nil, fmt.Errorf("unsupported cast %q", cast)
	}
}

func setDotted(dst map[string]any, path string, v any) {
	parts := strings.Split(path, ".")
	cur := dst
	for i, p := range parts {
		if i == len(parts)-1 {
			cur[p] = v
			return
		}
		next, ok := cur[p].(map[string]any)
		if !ok {
			next = map[string]any{}
			cur[p] = next
		}
		cur = next
	}
}
