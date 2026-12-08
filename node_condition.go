package depexecutor

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/expr-lang/expr"
	"github.com/expr-lang/expr/vm"
)

// ConditionNodeParams holds the configuration for a CONDITION node.
// Expression is compiled at construction time using expr-lang and must evaluate
// to a bool. Inputs must list every node name the expression references so the
// engine can verify ordering at startup.
type ConditionNodeParams struct {
	Expression string   `json:"expression"`
	IfTrue     string   `json:"ifTrue"`
	IfFalse    string   `json:"ifFalse"`
	Inputs     []string `json:"inputs,omitempty"`
}

type ConditionNode struct {
	name    string
	params  ConditionNodeParams
	program *vm.Program
}

// NewConditionNode is the NodeFactory for CONDITION nodes. It compiles the
// expression at construction time so syntax errors are caught before execution.
func NewConditionNode(cfg NodeConfig) (Node, error) {
	var p ConditionNodeParams
	if err := json.Unmarshal(cfg.Params, &p); err != nil {
		return nil, fmt.Errorf("parsing params for %q: %w", cfg.Name, err)
	}
	if p.Expression == "" {
		return nil, fmt.Errorf("condition node %q missing expression", cfg.Name)
	}
	program, err := expr.Compile(p.Expression, expr.AsBool())
	if err != nil {
		return nil, fmt.Errorf("compiling expression for %q: %w", cfg.Name, err)
	}
	return &ConditionNode{name: cfg.Name, params: p, program: program}, nil
}

func (n *ConditionNode) Name() string             { return n.name }
func (n *ConditionNode) Outputs() []string        { return []string{n.name} }
func (n *ConditionNode) Inputs() []string         { return n.params.Inputs }

func (n *ConditionNode) NextCandidates() []string {
	return []string{n.params.IfTrue, n.params.IfFalse}
}

// Execute evaluates the expression against a snapshot of the ExecutionContext
// and returns a NextNode of either IfTrue or IfFalse depending on the result.
func (n *ConditionNode) Execute(ctx context.Context, ec *ExecutionContext) (NodeResult, error) {
	out, err := expr.Run(n.program, ec.Snapshot())
	if err != nil {
		return NodeResult{}, fmt.Errorf("evaluating expression: %w", err)
	}

	truthy, ok := out.(bool)
	if !ok {
		return NodeResult{}, fmt.Errorf("expression did not evaluate to a bool, got %T", out)
	}
	if truthy {
		return NodeResult{Output: true, NextNode: n.params.IfTrue}, nil
	}
	return NodeResult{Output: false, NextNode: n.params.IfFalse}, nil
}
