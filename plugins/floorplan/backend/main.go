//go:build wasip1

package main

import (
	"github.com/phoedox/phoedox-sdk/go/pdk"
)

func main() {}

type host struct{}

func (host) Subgraph() (pdk.Subgraph, error) { return pdk.Graph.Subgraph() }

func (host) Apply(op pdk.GraphOp) error {
	_, err := pdk.Graph.Apply(&pdk.GraphOps{Ops: []pdk.GraphOp{op}})
	return err
}

func (host) Status(refs []string) ([]pdk.EntryStatus, error) { return pdk.Graph.Status(refs...) }

func (host) GetDoc(ref string) (pdk.Doc, error) { return pdk.Docs.Get(ref) }

func (host) SaveDoc(d pdk.DocSave) (pdk.DocResult, error) { return pdk.Docs.Save(d) }

//go:wasmexport doc_validate
func docValidate() int32 {
	return pdk.HandleDocValidate(func(in pdk.DocValidateInput) (pdk.DocValidateResult, error) {
		res, _ := Validate(in.Content)
		return res, nil
	})
}

//go:wasmexport doc_saved
func docSaved() int32 {
	return pdk.HandleDocSaved(func(in pdk.DocSavedInput) error {
		fp, err := Parse(in.Content)
		if err != nil {
			return err
		}
		_, err = Sync(host{}, fp)
		return err
	})
}

//go:wasmexport doc_render
func docRender() int32 {
	return pdk.HandleDocRender(func(in pdk.DocRenderInput) (pdk.DocRenderResult, error) { return RenderDoc(host{}, in) })
}

//go:wasmexport block_render
func blockRender() int32 {
	return pdk.HandleBlockRender(func(in pdk.BlockRender) (pdk.BlockResult, error) { return RenderBlock(host{}, in) })
}

//go:wasmexport tool
func tool() int32 {
	return pdk.HandleTool(func(tc pdk.ToolCall) (any, error) { return RunTool(host{}, tc) })
}
