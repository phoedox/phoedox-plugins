package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/phoedox/phoedox-sdk/go/pdk"
)

// LayoutInput asks for a tree: the source of a ```tree block, or its
// fields.
type LayoutInput struct {
	Source    string `json:"source"`
	Root      string `json:"root"`
	Relation  string `json:"relation"`
	Direction string `json:"direction"`
	Depth     int    `json:"depth"`
}

// RunTool answers the plugin's tools.
func RunTool(h Host, tc pdk.ToolCall) (any, error) {
	switch tc.Name {
	case "tree.layout":
		var in LayoutInput
		if len(tc.Args) > 0 {
			if err := json.Unmarshal(tc.Args, &in); err != nil {
				return nil, fmt.Errorf("invalid input: %w", err)
			}
		}
		src := in.Source
		if strings.TrimSpace(src) == "" {
			lines := []string{"root: " + in.Root}
			if in.Relation != "" {
				lines = append(lines, "relation: "+in.Relation)
			}
			if in.Direction != "" {
				lines = append(lines, "direction: "+in.Direction)
			}
			if in.Depth > 0 {
				lines = append(lines, fmt.Sprint("depth: ", in.Depth))
			}
			src = strings.Join(lines, "\n")
		}
		s, ps := Parse(src)
		if len(ps) > 0 {
			return nil, errors.New(ps[0].Message)
		}
		return Build(h, s)
	}
	return nil, fmt.Errorf("unknown tool %q", tc.Name)
}
