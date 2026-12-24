//go:build wasip1

// Backend of the family tree plugin: tools for AI clients and the web app,
// GEDCOM import and export, and the ```familytree block.
package main

import (
	"time"

	"github.com/phoedox/phoedox-sdk/go/pdk"
)

func main() {}

type host struct{}

func (host) Subgraph() (pdk.Subgraph, error) { return pdk.Graph.Subgraph(allKinds...) }

func (host) Settings() Options {
	var o Options
	_ = pdk.Settings(&o)
	return o
}

func (host) Apply(ops *pdk.GraphOps) (pdk.ApplyResult, error) { return pdk.Graph.Apply(ops) }

func (host) Now() time.Time { return time.Now().UTC() }

func (host) Fetch(r pdk.FetchRequest) (pdk.FetchResponse, error) { return pdk.Fetch(r) }

//go:wasmexport tool
func tool() int32 {
	return pdk.HandleTool(func(tc pdk.ToolCall) (any, error) { return RunTool(host{}, tc) })
}

//go:wasmexport doc_validate
func docValidate() int32 {
	return pdk.HandleDocValidate(func(in pdk.DocValidateInput) (pdk.DocValidateResult, error) {
		f, err := load(host{})
		if err != nil {
			return pdk.DocValidateResult{}, err
		}
		return ValidateTreeDoc(f, in.Content), nil
	})
}

//go:wasmexport doc_render
func docRender() int32 {
	return pdk.HandleDocRender(func(in pdk.DocRenderInput) (pdk.DocRenderResult, error) { return RenderTreeDoc(host{}, in) })
}

//go:wasmexport block_render
func blockRender() int32 {
	return pdk.HandleBlockRender(func(in pdk.BlockRender) (pdk.BlockResult, error) { return RenderBlock(host{}, in) })
}
