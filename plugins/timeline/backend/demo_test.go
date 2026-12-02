package main

import (
	"encoding/json"
	"os"
	"regexp"
	"testing"
)

// TestDemoData parses the blocks the screenshots show (shots.json), so the
// store pictures never show a block with problems.
func TestDemoData(t *testing.T) {
	raw, err := os.ReadFile("../shots.json")
	if err != nil {
		t.Fatal(err)
	}
	var plan struct {
		Setup []struct {
			Body struct {
				Markdown   string `json:"markdown"`
				Whiteboard *struct {
					Elements []struct {
						Kind   string `json:"kind"`
						Source string `json:"source"`
					} `json:"elements"`
				} `json:"whiteboard"`
			} `json:"body"`
		} `json:"setup"`
	}
	if err := json.Unmarshal(raw, &plan); err != nil {
		t.Fatal(err)
	}
	var srcs []string
	fence := regexp.MustCompile("(?s)```timeline\n(.*?)```")
	for _, s := range plan.Setup {
		for _, m := range fence.FindAllStringSubmatch(s.Body.Markdown, -1) {
			srcs = append(srcs, m[1])
		}
		if s.Body.Whiteboard != nil {
			for _, e := range s.Body.Whiteboard.Elements {
				if e.Kind == "timeline" {
					srcs = append(srcs, e.Source)
				}
			}
		}
	}
	if len(srcs) != 3 {
		t.Fatalf("%d timeline blocks in shots.json", len(srcs))
	}
	for _, src := range srcs {
		if tl, ps := Parse(src); len(ps) > 0 || (len(tl.Events) < 5 && len(tl.Sources) < 2) {
			t.Fatalf("%v\n%s", ps, src)
		}
	}
}
