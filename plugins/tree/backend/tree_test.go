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

// A home network: switches and the access point are wired to the router,
// the NAS to a switch; a cycle and another relation must not confuse it.
func network() fakeHost {
	e := func(id, name, kind string) pdk.Entity { return pdk.Entity{ID: id, Slug: id, Name: name, Kind: kind} }
	w := func(from, to string) pdk.Edge { return pdk.Edge{From: from, Rel: "wired_to", To: to} }
	return fakeHost{
		g: pdk.Subgraph{
			Entities: []pdk.Entity{e("router", "Router", "router"), e("sw1", "Switch office", "switch"), e("sw2", "Switch basement", "switch"),
				e("ap", "Access point", "access_point"), e("nas", "NAS", "server"), e("tv", "TV", "device")},
			Edges: []pdk.Edge{w("sw1", "router"), w("sw2", "router"), w("ap", "sw1"), w("nas", "sw2"), w("router", "nas"),
				{From: "tv", Rel: "located_in", To: "router"}},
		},
		status: map[string]string{"router": "ok", "nas": "down"},
	}
}

func TestParse(t *testing.T) {
	s, ps := Parse("title: Home network\nroot: @router\nrelation: wired_to\nRichtung: aus\ntiefe: 12")
	if len(ps) != 0 || s != (Spec{Root: "router", Relation: "wired_to", Direction: "out", Depth: 8, Title: "Home network"}) {
		t.Fatalf("parse: %+v %v", s, ps)
	}
	if s, _ := Parse("@router"); s.Root != "router" || s.Direction != "in" || s.Depth != 4 {
		t.Fatalf("bare root: %+v", s)
	}
	for src, want := range map[string]string{"": "root is missing", "root: router x": "not an entry", "@a\ndirection: sideways": "not a direction", "@a\nwhat": "unknown line"} {
		if _, ps := Parse(src); len(ps) == 0 || !strings.Contains(ps[0].Message, want) {
			t.Errorf("Parse(%q) = %v, want %q", src, ps, want)
		}
	}
}

func TestBuildIn(t *testing.T) {
	tr, err := Build(network(), Spec{Root: "router", Relation: "wired_to", Direction: "in", Depth: 4})
	if err != nil {
		t.Fatal(err)
	}
	r := tr.Root
	if len(r.Children) != 2 || r.Children[0].Name != "Switch basement" || r.Children[1].Name != "Switch office" {
		t.Fatalf("children: %+v", r.Children)
	}
	if r.Status != "ok" || r.Children[0].Children[0].Slug != "nas" || r.Children[0].Children[0].Status != "down" {
		t.Fatalf("grandchildren/status: %+v", r.Children[0])
	}
	// The cycle router → nas is not followed again; located_in is left out.
	if len(tr.Boxes) != 5 {
		t.Fatalf("boxes: %d", len(tr.Boxes))
	}
	// Parents are centred over their children, leaves side by side.
	b := tr.Boxes
	if b[0].Parent != -1 || b[1].Parent != 0 || b[1].Y != BoxH+GapY {
		t.Fatalf("layout: %+v", b[:2])
	}
	if tr.Width != 2*BoxW+GapX || tr.Height != 3*BoxH+2*GapY {
		t.Fatalf("size: %d×%d", tr.Width, tr.Height)
	}
}

func TestBuildOutAllAndDepth(t *testing.T) {
	// Out from a switch along every relation: sw1 → router → nas.
	tr, _ := Build(network(), Spec{Root: "sw1", Direction: "out", Depth: 4})
	if len(tr.Root.Children) != 1 || tr.Root.Children[0].Slug != "router" || tr.Root.Children[0].Children[0].Slug != "nas" {
		t.Fatalf("out: %+v", tr.Root)
	}
	tr, _ = Build(network(), Spec{Root: "router", Relation: "wired_to", Direction: "in", Depth: 1})
	if len(tr.Boxes) != 3 {
		t.Fatalf("depth 1: %d boxes", len(tr.Boxes))
	}
	tr, _ = Build(network(), Spec{Root: "router", Direction: "in", Depth: 1})
	if len(tr.Root.Children) != 3 {
		t.Fatalf("all relations: %+v", tr.Root.Children)
	}
	if m, _ := Build(network(), Spec{Root: "nope", Depth: 4}); m.Missing != "nope" {
		t.Fatalf("missing: %+v", m)
	}
}

func TestRender(t *testing.T) {
	out, err := Render(network(), pdk.BlockRender{Kind: "tree", Source: "title: Home network\nroot: @router\nrelation: wired_to", Locale: "de"})
	if err != nil || len(out.Problems) != 0 {
		t.Fatalf("render: %v %+v", err, out.Problems)
	}
	for _, want := range []string{"Home network", "Switch basement", "server · Ausgefallen", "var(--tc-green)", "<path"} {
		if !strings.Contains(out.SVG, want) {
			t.Errorf("svg lacks %q", want)
		}
	}
	empty, _ := Render(network(), pdk.BlockRender{Source: "root: @tv\nrelation: wired_to"})
	if !strings.Contains(empty.SVG, "Nothing is linked") {
		t.Fatalf("empty: %s", empty.SVG)
	}
	pub, _ := Render(network(), pdk.BlockRender{Source: "@router", Public: true})
	if strings.Contains(pub.SVG, "Switch") || strings.Contains(pub.SVG, "router") || !strings.Contains(pub.SVG, "only shown inside the project") {
		t.Fatalf("public: %s", pub.SVG)
	}
	miss, _ := Render(network(), pdk.BlockRender{Source: "@gone"})
	if len(miss.Problems) != 1 || miss.Problems[0].Severity != "warning" {
		t.Fatalf("missing: %+v", miss)
	}
}

func TestTool(t *testing.T) {
	args, _ := json.Marshal(LayoutInput{Root: "router", Relation: "wired_to", Depth: 2})
	v, err := RunTool(network(), pdk.ToolCall{Name: "tree.layout", Args: args})
	if err != nil || len(v.(Tree).Boxes) != 5 {
		t.Fatalf("fields: %v %+v", err, v)
	}
	args, _ = json.Marshal(LayoutInput{Source: "@router\nrelation: wired_to\ndepth: 1"})
	if v, err := RunTool(network(), pdk.ToolCall{Name: "tree.layout", Args: args}); err != nil || len(v.(Tree).Boxes) != 3 {
		t.Fatalf("source: %v %+v", err, v)
	}
	if _, err := RunTool(network(), pdk.ToolCall{Name: "tree.layout", Args: []byte(`{}`)}); err == nil {
		t.Fatal("no root must fail")
	}
}
