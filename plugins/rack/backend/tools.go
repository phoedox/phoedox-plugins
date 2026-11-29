package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/phoedox/phoedox-sdk/go/pdk"
)

// LayoutInput asks for a rack: its entry, or the source of a ```rack block.
type LayoutInput struct {
	Rack   string `json:"rack"`
	Source string `json:"source"`
}

// RunTool answers the plugin's tools.
func RunTool(h Host, tc pdk.ToolCall) (any, error) {
	switch tc.Name {
	case "rack.layout":
		var in LayoutInput
		if len(tc.Args) > 0 {
			if err := json.Unmarshal(tc.Args, &in); err != nil {
				return nil, fmt.Errorf("invalid input: %w", err)
			}
		}
		src := in.Source
		if strings.TrimSpace(src) == "" {
			src = in.Rack
		}
		s, ps := Parse(src)
		if len(ps) > 0 {
			return nil, errors.New(ps[0].Message)
		}
		return Build(h, s)
	}
	return nil, fmt.Errorf("unknown tool %q", tc.Name)
}
