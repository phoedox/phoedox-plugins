package main

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/phoedox/phoedox-sdk/go/pdk"
)

type fakeHost struct {
	g      pdk.Subgraph
	status map[string]string
}

func (f fakeHost) Subgraph() (pdk.Subgraph, error) { return f.g, nil }

func (f fakeHost) Status(refs []string) ([]pdk.EntryStatus, error) {
	out := []pdk.EntryStatus{}
	for _, r := range refs {
		out = append(out, pdk.EntryStatus{Ref: r, Slug: r, Status: f.status[r]})
	}
	return out, nil
}

func demo() fakeHost {
	ent := func(id, slug, name, kind string, attrs map[string]any) pdk.Entity {
		return pdk.Entity{ID: id, Slug: slug, Name: name, Kind: kind, Attrs: attrs}
	}
	mount := func(from string, u, h any) pdk.Edge {
		attrs := map[string]any{}
		if u != nil {
			attrs["u"] = u
		}
		if h != nil {
			attrs["height"] = h
		}
		return pdk.Edge{From: from, Rel: "mounted_in", To: "r1", Attrs: attrs}
	}
	return fakeHost{
		g: pdk.Subgraph{
			Entities: []pdk.Entity{
				ent("r1", "rack-basement", "Rack basement", "rack", map[string]any{"height_units": 12.0}),
				ent("d1", "nas", "NAS", "server", nil),
				ent("d2", "switch", "Core switch", "switch", nil),
				ent("d3", "ups", "UPS", "ups", nil),
				ent("d4", "patch", "Patch panel", "device", nil),
				ent("d5", "pi", "Raspberry Pi", "server", nil),
			},
			Edges: []pdk.Edge{
				mount("d1", 1.0, 2.0),  // U1–2
				mount("d2", "12", nil), // U12, string attrs work too
				mount("d3", 2.0, 1.0),  // overlaps the NAS at U2
				mount("d4", nil, nil),  // no position
				mount("d5", 12.0, 2.0), // reaches beyond the top: unplaced
				{From: "d1", Rel: "wired_to", To: "d2"},
			},
		},
		status: map[string]string{"nas": "ok", "switch": "down"},
	}
}

func TestParse(t *testing.T) {
	for src, want := range map[string]Spec{
		"@rack-basement":                        {Rack: "rack-basement"},
		"rack: @rack-basement\ntitle: Basement": {Rack: "rack-basement", Title: "Basement"},
		"# the cellar\n\nrack-basement":         {Rack: "rack-basement"},
		"Titel: Keller\n@rack-1":                {Rack: "rack-1", Title: "Keller"},
	} {
		got, ps := Parse(src)
		if len(ps) != 0 || got != want {
			t.Errorf("Parse(%q) = %+v %v", src, got, ps)
		}
	}
	if _, ps := Parse(""); len(ps) != 1 || !strings.Contains(ps[0].Message, "which rack") {
		t.Fatalf("empty: %v", ps)
	}
	if _, ps := Parse("@rack\nsomething else"); len(ps) != 1 || ps[0].Line != 2 {
		t.Fatalf("unknown line: %v", ps)
	}
}

func TestBuild(t *testing.T) {
	r, err := Build(demo(), Spec{Rack: "rack-basement"})
	if err != nil {
		t.Fatal(err)
	}
	if r.Units != 12 || r.Name != "Rack basement" || r.Devices != 5 {
		t.Fatalf("rack: %+v", r)
	}
	if len(r.Unplaced) != 2 || r.Unplaced[0].Slug != "patch" || r.Unplaced[1].Slug != "pi" {
		t.Fatalf("unplaced: %+v", r.Unplaced)
	}
	if strings.Join(r.Conflicts, ",") != "nas,ups" {
		t.Fatalf("conflicts: %v", r.Conflicts)
	}
	// Top slot is the switch (U12) with its status; the units add up.
	if r.Slots[0].Device == nil || r.Slots[0].Device.Slug != "switch" || r.Slots[0].Device.Status != "down" {
		t.Fatalf("top: %+v", r.Slots[0])
	}
	total := 0
	for _, s := range r.Slots {
		total += s.Top - s.Bottom + 1
	}
	if total != 12 {
		t.Fatalf("slots cover %d units", total)
	}
	if m, _ := Build(demo(), Spec{Rack: "nope"}); m.Missing != "nope" {
		t.Fatalf("missing: %+v", m)
	}
	// Without height_units a rack has 42 units.
	h := demo()
	h.g.Entities[0].Attrs = nil
	if r, _ := Build(h, Spec{Rack: "rack-basement"}); r.Units != 42 {
		t.Fatalf("default units: %d", r.Units)
	}
}

func TestRender(t *testing.T) {
	out, err := Render(demo(), pdk.BlockRender{Kind: "rack", Source: "@rack-basement", Width: 600, Locale: "de"})
	if err != nil || len(out.Problems) != 0 {
		t.Fatalf("render: %v %+v", err, out.Problems)
	}
	for _, want := range []string{"Rack basement", "12 HE", "Core switch", "var(--tc-red)", "Zwei Geräte", "ohne Position: Patch panel, Raspberry Pi"} {
		if !strings.Contains(out.SVG, want) {
			t.Errorf("svg lacks %q", want)
		}
	}
	pub, _ := Render(demo(), pdk.BlockRender{Kind: "rack", Source: "@rack-basement", Public: true})
	if strings.Contains(pub.SVG, "Core switch") || strings.Contains(pub.SVG, "rack-basement") || !strings.Contains(pub.SVG, "only shown inside the project") {
		t.Fatalf("public picture shows entries: %s", pub.SVG)
	}
	bad, _ := Render(demo(), pdk.BlockRender{Kind: "rack", Source: ""})
	if len(bad.Problems) != 1 || bad.SVG != "" {
		t.Fatalf("problems: %+v", bad)
	}
	miss, _ := Render(demo(), pdk.BlockRender{Kind: "rack", Source: "@gone"})
	if len(miss.Problems) != 1 || miss.Problems[0].Severity != "warning" || !strings.Contains(miss.SVG, "gone") {
		t.Fatalf("missing: %+v", miss)
	}
}

func TestTool(t *testing.T) {
	args, _ := json.Marshal(LayoutInput{Rack: "@rack-basement"})
	v, err := RunTool(demo(), pdk.ToolCall{Name: "rack.layout", Args: args})
	if err != nil {
		t.Fatal(err)
	}
	if r := v.(Rack); r.Units != 12 || len(r.Slots) == 0 {
		t.Fatalf("layout: %+v", r)
	}
	args, _ = json.Marshal(LayoutInput{Source: "title: Basement\n@rack-basement"})
	if v, err := RunTool(demo(), pdk.ToolCall{Name: "rack.layout", Args: args}); err != nil || v.(Rack).Title != "Basement" {
		t.Fatalf("source: %v %+v", err, v)
	}
	if _, err := RunTool(demo(), pdk.ToolCall{Name: "rack.layout"}); err == nil {
		t.Fatal("no rack must fail")
	}
}
