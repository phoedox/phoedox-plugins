//go:build wasip1

package main

import "github.com/phoedox/phoedox-sdk/go/pdk"

func main() {}

//go:wasmexport block_render
func blockRender() int32 { return pdk.HandleBlockRender(render) }

func render(in pdk.BlockRender) (pdk.BlockResult, error) {
	tl, ps := Parse(in.Source)
	out := pdk.BlockResult{}
	for _, p := range ps {
		out.Problems = append(out.Problems, pdk.BlockProblem{Line: max(1, p.Line), Message: p.Message, Severity: "error"})
	}
	if tl == nil {
		return out, nil
	}
	width := in.Width
	if width <= 0 {
		width = 720
	}
	out.SVG = SVG(tl, width, in.Locale)
	return out, nil
}
