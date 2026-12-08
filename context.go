package depexecutor

import (
	"sync"

	"github.com/PaesslerAG/jsonpath"
)

// ExecutionContext is the shared blackboard passed through every node in a flow.
// It maps each node's name to the output it produced, and is the only channel
// through which nodes communicate with one another.
type ExecutionContext struct {
	mu      sync.RWMutex
	data    map[string]any
	TraceID string
}

// NewExecutionContext returns an empty ExecutionContext tagged with traceId.
func NewExecutionContext(traceId string) *ExecutionContext {
	return &ExecutionContext{data: map[string]any{}, TraceID: traceId}
}

// Set stores output under the node's name, overwriting any previous value.
func (c *ExecutionContext) Set(node string, output any) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.data[node] = output
}

// Resolve evaluates a JSONPath expression against the accumulated node outputs.
// The root object is the map of node names to their outputs, so a path like
// "$.fetch_todo.title" reads the "title" field from the "fetch_todo" node's result.
func (c *ExecutionContext) Resolve(path string) (any, error) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return jsonpath.Get(path, c.data)
}

// Snapshot returns a shallow copy of all node outputs collected so far.
func (c *ExecutionContext) Snapshot() map[string]any {
	c.mu.RLock()
	defer c.mu.RUnlock()
	out := make(map[string]any, len(c.data))
	for k, v := range c.data {
		out[k] = v
	}
	return out
}
