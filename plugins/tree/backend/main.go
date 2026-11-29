//go:build wasip1

package main

import "github.com/phoedox/phoedox-sdk/go/pdk"

func main() {}

type host struct{}

func (host) Subgraph() (pdk.Subgraph, error) { return pdk.Graph.Subgraph() }

func (host) Status(refs []string) ([]pdk.EntryStatus, error) { return pdk.Graph.Status(refs...) }

//go:wasmexport tool
func tool() int32 {
	return pdk.HandleTool(func(tc pdk.ToolCall) (any, error) { return RunTool(host{}, tc) })
}

//go:wasmexport block_render
func blockRender() int32 {
	return pdk.HandleBlockRender(func(in pdk.BlockRender) (pdk.BlockResult, error) { return Render(host{}, in) })
}
