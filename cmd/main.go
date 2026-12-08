package main

import (
	"context"
	"encoding/json"
	"log"
	"os"

	depexecutor "github.com/michaelginalick/dep-executor"
)

func main() {
	if len(os.Args) < 2 {
		log.Fatalf("usage: %s <flow-config.json>", os.Args[0])
	}
	raw, err := os.ReadFile(os.Args[1])
	if err != nil {
		log.Fatalf("reading flow file config: %v", err)
	}

	fc, err := depexecutor.LoadFlowConfig(raw)
	if err != nil {
		log.Fatalf("loading flow config: %v", err)
	}

	reg := depexecutor.NewRegistry()
	reg.Register("HTTP_CALL", depexecutor.NewHTTPClientNode)
	reg.Register("CONDITION", depexecutor.NewConditionNode)
	reg.Register("TRANSFORM", depexecutor.NewTransformNode)

	eng, err := depexecutor.NewEngine(fc, reg)
	if err != nil {
		log.Fatalf("building engine: %v", err)
	}
	ec, err := eng.Run(context.Background(), "local-trace-1")
	if err != nil {
		log.Fatalf("running flow: %v", err)
	}

	out, err := json.MarshalIndent(ec.Snapshot(), "", "  ")
	if err != nil {
		log.Fatalf("marshaling result: %v", err)
	}
	os.Stdout.Write(out)
	os.Stdout.WriteString("\n")
}
