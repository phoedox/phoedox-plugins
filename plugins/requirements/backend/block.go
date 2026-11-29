package main

import (
	"strings"

	"github.com/phoedox/phoedox-sdk/go/pdk"
)

// RenderBlock draws a ```coverage block. Source: the scope on the first
// line (@regulation, @process, or empty for all requirements) and
// optionally "level: must".
//
//	```coverage
//	@security-policy-2026
//	level: must
//	```
func RenderBlock(h Host, in pdk.BlockRender) (pdk.BlockResult, error) {
	scope, level := "", ""
	var problems []pdk.BlockProblem
	for i, l := range strings.Split(in.Source, "\n") {
		l = strings.TrimSpace(l)
		switch {
		case l == "":
		case strings.HasPrefix(l, "@") && scope == "":
			scope = l
		case strings.HasPrefix(strings.ToLower(l), "level:"):
			level = NormLevel(strings.TrimSpace(l[len("level:"):]))
			if level == "" {
				problems = append(problems, pdk.BlockProblem{Line: i + 1, Message: "level must be must, should or may", Severity: "warning"})
			}
		default:
			problems = append(problems, pdk.BlockProblem{Line: i + 1, Message: "expected @regulation or @process and optionally level: must", Severity: "warning"})
		}
	}
	g, err := h.Subgraph()
	if err != nil {
		return pdk.BlockResult{}, err
	}
	rep, err := Coverage(g, scope, level)
	if err != nil {
		return pdk.BlockResult{Problems: append(problems, pdk.BlockProblem{Line: 1, Message: err.Error()})}, nil
	}
	return pdk.BlockResult{SVG: rep.SVG(in.Width), Problems: problems}, nil
}
