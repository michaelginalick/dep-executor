# dep-executor

A small example of a JSON DSL workflow engine written in Go. It is the companion code to this [blog post](https://michaelginalick.dev/posts/dag/).

The engine accepts a JSON file describing a directed acyclic graph of nodes. Each node has a type, a set of params, and a pointer to the next node. The engine validates the graph at startup, then walks it — executing each node, storing its output in a shared context, and advancing to the next node until a terminal node is reached.

This is an MVP. It is meant to be read, not deployed.

## Running the example

```
go run ./cmd/ cmd/example.json
```

The example flow fetches a todo item from a public API, evaluates whether it is completed, and reshapes the response through the appropriate branch.

## Node types

**HTTP_CALL** — makes an HTTP request and stores the parsed JSON response.

```json
{
  "name": "fetch_todo",
  "type": "HTTP_CALL",
  "next": "check_completed",
  "params": {
    "url": "https://jsonplaceholder.typicode.com/todos/1",
    "method": "GET",
    "timeoutMs": 5000
  }
}
```

**CONDITION** — evaluates a boolean expression against the execution context and routes to one of two branches. The expression has access to all prior node outputs by name. Declare the nodes your expression reads in `inputs` so the engine can validate ordering at startup.

```json
{
  "name": "check_completed",
  "type": "CONDITION",
  "next": "report_done",
  "params": {
    "expression": "fetch_todo[\"completed\"] == true",
    "ifTrue": "report_done",
    "ifFalse": "report_pending",
    "inputs": ["fetch_todo"]
  }
}
```

**TRANSFORM** — maps fields from prior node outputs into a new shape using JSONPath source expressions. Input dependencies are derived automatically from the source paths.

```json
{
  "name": "report_pending",
  "type": "TRANSFORM",
  "done": true,
  "params": {
    "mappings": [
      { "source_path": "$.fetch_todo.title", "dest_path": "title" },
      { "source_path": "$.fetch_todo.id",    "dest_path": "id"    }
    ]
  }
}
```

## Adding a custom node

Implement the `Node` interface and register a factory:

```go
type Node interface {
    Name() string
    Execute(ctx context.Context, ec *ExecutionContext) (NodeResult, error)
    NextCandidates() []string
    Inputs() []string
    Outputs() []string
}
```

```go
reg.Register("MY_TYPE", func(cfg NodeConfig) (Node, error) {
    // parse cfg.Params, return your node
})
```

The engine validates at startup that every node declared in `Inputs()` exists in the flow and is reachable before the declaring node. Any typo in a source path or expression input is caught before execution begins.

## Flow config rules

- Every node must have either `"next": "<node_name>"` or `"done": true`.
- `startNode` must match the name of a node in the `nodes` array.
- The graph must be acyclic. The engine rejects cycles at startup.
- Node names referenced in `next`, `ifTrue`, `ifFalse`, and `Inputs()` must all exist in the config.
