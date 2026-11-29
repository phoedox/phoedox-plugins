//go:build wasip1

// Backend of the requirements plugin (ADR-0094): requirements from tables
// (CSV, Excel) and from regulations (PDF, Word), read by the project's AI.
package main

import "github.com/phoedox/phoedox-sdk/go/pdk"

func main() {}

type host struct{}

func (host) Apply(ops *pdk.GraphOps) (pdk.ApplyResult, error) { return pdk.Graph.Apply(ops) }
func (host) Extract(data []byte, filename string) (pdk.TextResult, error) {
	return pdk.Text.Extract(data, filename)
}
func (host) Ask(system, prompt string, maxTokens int) (string, error) {
	return pdk.AI.Ask(system, prompt, maxTokens)
}
func (host) KVGet(key string, out any) (bool, error) { return pdk.KV.Get(key, out) }
func (host) KVSet(key string, value any) error       { return pdk.KV.Set(key, value) }
func (host) Subgraph(kinds ...string) (pdk.Subgraph, error) {
	return pdk.Graph.Subgraph(kinds...)
}
func (host) SaveDoc(d pdk.DocSave) (pdk.DocResult, error) { return pdk.Docs.Save(d) }

//go:wasmexport block_render
func blockRender() int32 {
	return pdk.HandleBlockRender(func(in pdk.BlockRender) (pdk.BlockResult, error) { return RenderBlock(host{}, in) })
}

//go:wasmexport tool
func tool() int32 {
	return pdk.HandleTool(func(tc pdk.ToolCall) (any, error) { return RunTool(host{}, tc) })
}
