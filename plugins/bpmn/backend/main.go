//go:build wasip1

// Backend of the BPMN plugin (ADR-0094): imports BPMN 2.0 process models
// into the knowledge graph and onto whiteboards, and describes processes
// for AI clients.
package main

import "github.com/phoedox/phoedox-sdk/go/pdk"

func main() {}

type host struct{}

func (host) Apply(ops *pdk.GraphOps) (pdk.ApplyResult, error) { return pdk.Graph.Apply(ops) }
func (host) Subgraph(kinds ...string) (pdk.Subgraph, error)   { return pdk.Graph.Subgraph(kinds...) }
func (host) SaveDoc(d pdk.DocSave) (pdk.DocResult, error)     { return pdk.Docs.Save(d) }
func (host) KVGet(key string, out any) (bool, error)          { return pdk.KV.Get(key, out) }
func (host) KVSet(key string, value any) error                { return pdk.KV.Set(key, value) }

//go:wasmexport tool
func tool() int32 {
	return pdk.HandleTool(func(tc pdk.ToolCall) (any, error) { return RunTool(host{}, tc) })
}
