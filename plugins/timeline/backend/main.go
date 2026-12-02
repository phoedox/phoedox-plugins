//go:build wasip1

package main

import (
	"time"

	"github.com/phoedox/phoedox-sdk/go/pdk"
)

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
	if kinds := tl.Kinds(); len(kinds) > 0 {
		// from: lines read today's dates of the graph (ADR-0105).
		g, err := pdk.Graph.Subgraph(kinds...)
		if err != nil {
			out.Problems = append(out.Problems, pdk.BlockProblem{Line: tl.Sources[0].Line, Message: "the knowledge graph cannot be read: " + err.Error(), Severity: "error"})
			return out, nil
		}
		entries := make([]GraphEntry, 0, len(g.Entities))
		for _, e := range g.Entities {
			entries = append(entries, GraphEntry{Kind: e.Kind, Slug: e.Slug, Name: e.Name, Attrs: e.Attrs})
		}
		Expand(tl, entries, time.Now().UTC())
	}
	width := in.Width
	if width <= 0 {
		width = 720
	}
	out.SVG = SVG(tl, width, in.Locale)
	return out, nil
}
