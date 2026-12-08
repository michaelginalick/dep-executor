package depexecutor

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

// HTTPCallNodeParams holds the configuration for an HTTP_CALL node.
// RequestBodyPath is a JSONPath into the ExecutionContext; if set, the resolved
// value is marshaled and sent as the request body.
// RequestSchema and ResponseSchema are optional inline JSON Schemas validated
// before the request is sent and after the response is received respectively.
type HTTPCallNodeParams struct {
	URL             string          `json:"url"`
	Method          string          `json:"method"`
	TimeoutMS       int             `json:"timeoutMs"`
	RequestBodyPath string          `json:"requestBodyPath,omitempty"`
	RequestSchema   json.RawMessage `json:"requestSchema,omitempty"`
	ResponseSchema  json.RawMessage `json:"responseSchema,omitempty"`
}

type HTTPCallNode struct {
	name           string
	params         HTTPCallNodeParams
	requestSchema  *jsonschema.Schema
	responseSchema *jsonschema.Schema
	client         *http.Client
}

// NewHTTPClientNode is the NodeFactory for HTTP_CALL nodes. It compiles any
// inline request/response JSON Schemas at construction time so errors surface
// before the flow runs.
func NewHTTPClientNode(cfg NodeConfig) (Node, error) {
	var p HTTPCallNodeParams
	if err := json.Unmarshal(cfg.Params, &p); err != nil {
		return nil, fmt.Errorf("parsing params for %q: %w", cfg.Name, err)
	}

	if p.Method == "" {
		p.Method = http.MethodGet
	}
	timeout := time.Duration(p.TimeoutMS) * time.Millisecond
	if timeout <= 0 {
		timeout = 10 * time.Second
	}

	n := &HTTPCallNode{
		name:   cfg.Name,
		params: p,
		client: &http.Client{Timeout: timeout},
	}

	var err error
	if n.requestSchema, err = compileInlineSchema(cfg.Name+"#request", p.RequestSchema); err != nil {
		return nil, err
	}
	if n.responseSchema, err = compileInlineSchema(cfg.Name+"#response", p.ResponseSchema); err != nil {
		return nil, err
	}
	return n, nil
}

func (n *HTTPCallNode) Name() string             { return n.name }
func (n *HTTPCallNode) NextCandidates() []string { return nil }
func (n *HTTPCallNode) Outputs() []string        { return []string{n.name} }

func (n *HTTPCallNode) Inputs() []string {
	if n.params.RequestBodyPath != "" {
		return []string{sourceNodeName(n.params.RequestBodyPath)}
	}
	return nil
}

// Execute makes the HTTP request, optionally sending a body resolved from the
// ExecutionContext, and stores the parsed JSON response as its output.
func (n *HTTPCallNode) Execute(ctx context.Context, ec *ExecutionContext) (NodeResult, error) {
	var bodyBytes []byte
	if n.params.RequestBodyPath != "" {
		body, err := ec.Resolve(n.params.RequestBodyPath)
		if err != nil {
			return NodeResult{}, fmt.Errorf("resolving requestBodyPath: %w", err)
		}
		if n.requestSchema != nil {
			if err := n.requestSchema.Validate(body); err != nil {
				return NodeResult{}, fmt.Errorf("request schema validation: %w", err)
			}
		}
		bodyBytes, err = json.Marshal(body)
		if err != nil {
			return NodeResult{}, fmt.Errorf("marshaling request body: %w", err)
		}
	}
	req, err := http.NewRequestWithContext(ctx, n.params.Method, n.params.URL, bytes.NewReader(bodyBytes))
	if err != nil {
		return NodeResult{}, fmt.Errorf("building request: %w", err)
	}
	if len(bodyBytes) > 0 {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := n.client.Do(req)
	if err != nil {
		return NodeResult{}, fmt.Errorf("call %s: %w", n.params.URL, err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return NodeResult{}, fmt.Errorf("reading response %w", err)
	}

	var respBody any
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &respBody); err != nil {
			return NodeResult{}, fmt.Errorf("decoding response JSON: %w", err)
		}
	}

	if resp.StatusCode >= 400 {
		return NodeResult{}, fmt.Errorf("%s returned status %d: %s", n.params.URL, resp.StatusCode, raw)
	}

	if n.responseSchema != nil {
		if err := n.responseSchema.Validate(respBody); err != nil {
			return NodeResult{}, fmt.Errorf("response schema validation: %w", err)
		}
	}
	return NodeResult{Output: respBody}, nil
}

func compileInlineSchema(id string, raw json.RawMessage) (*jsonschema.Schema, error) {
	if len(raw) == 0 {
		return nil, nil
	}

	compiler := jsonschema.NewCompiler()
	if err := compiler.AddResource(id, bytes.NewReader(raw)); err != nil {
		return nil, fmt.Errorf("adding schema %q: %w", id, err)
	}
	schema, err := compiler.Compile(id)
	if err != nil {
		return nil, fmt.Errorf("compiling schema %q: %w", id, err)
	}
	return schema, nil
}
