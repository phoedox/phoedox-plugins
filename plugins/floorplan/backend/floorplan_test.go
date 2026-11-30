package main

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/phoedox/phoedox-sdk/go/pdk"
)

// fakeGraph is an in-memory graph: entities by slug, edges with source,
// and a data model that allows only some relations.
type fakeGraph struct {
	ents    []pdk.Entity
	edges   []pdk.Edge
	allowed map[string]bool // "kind>rel>kind"
	ops     []pdk.GraphOp
	docs    map[string]pdk.Doc
	saved   []pdk.DocSave
}

func (g *fakeGraph) Subgraph() (pdk.Subgraph, error) {
	return pdk.Subgraph{Entities: slices.Clone(g.ents), Edges: slices.Clone(g.edges)}, nil
}

func (g *fakeGraph) ent(slug string) *pdk.Entity {
	for i := range g.ents {
		if g.ents[i].Slug == slug {
			return &g.ents[i]
		}
	}
	return nil
}

func (g *fakeGraph) Apply(op pdk.GraphOp) error {
	switch op.Op {
	case "link", "unlink":
		a, b := g.ent(op.From), g.ent(op.To)
		if a == nil || b == nil {
			return errors.New("not found")
		}
		if op.Op == "unlink" {
			g.edges = slices.DeleteFunc(g.edges, func(e pdk.Edge) bool { return e.From == a.ID && e.Rel == op.Rel && e.To == b.ID })
		} else {
			if !g.allowed[a.Kind+">"+op.Rel+">"+b.Kind] {
				return errors.New("relation not allowed")
			}
			g.edges = append(g.edges, pdk.Edge{From: a.ID, Rel: op.Rel, To: b.ID, Source: "plugin:" + PluginID})
		}
	case "upsert":
		e := g.ent(op.ID)
		if e == nil || e.Kind != op.Kind {
			return errors.New("not found")
		}
		for k, v := range op.Attrs {
			e.Attrs[k] = v
		}
	}
	g.ops = append(g.ops, op)
	return nil
}

func (g *fakeGraph) Status(refs []string) ([]pdk.EntryStatus, error) {
	var out []pdk.EntryStatus
	for _, r := range refs {
		out = append(out, pdk.EntryStatus{Ref: r, Slug: r, Status: map[bool]string{true: "down", false: "ok"}[r == "drucker"]})
	}
	return out, nil
}

func (g *fakeGraph) GetDoc(ref string) (pdk.Doc, error) {
	d, ok := g.docs[ref]
	if !ok {
		return d, errors.New("not found")
	}
	return d, nil
}

func (g *fakeGraph) SaveDoc(d pdk.DocSave) (pdk.DocResult, error) {
	g.saved = append(g.saved, d)
	return pdk.DocResult{Applied: true}, nil
}

func (g *fakeGraph) rels(slug string) map[string]string {
	a := g.ent(slug)
	out := map[string]string{}
	for _, e := range g.edges {
		if e.From == a.ID {
			for _, b := range g.ents {
				if b.ID == e.To {
					out[e.Rel+">"+b.Slug] = e.Source
				}
			}
		}
	}
	return out
}

func house() *fakeGraph {
	g := &fakeGraph{allowed: map[string]bool{
		"room>part_of>floor": true, "router>located_in>room": true, "device>located_in>room": true,
		"device>wired_to>router": true, "device>powered_by>ups": true,
	}, docs: map[string]pdk.Doc{}}
	for _, e := range []pdk.Entity{
		{ID: "1", Kind: "floor", Slug: "eg", Name: "EG"},
		{ID: "2", Kind: "room", Slug: "kueche", Name: "Küche"},
		{ID: "3", Kind: "room", Slug: "flur", Name: "Flur"},
		{ID: "4", Kind: "router", Slug: "fritzbox", Name: "Fritzbox"},
		{ID: "5", Kind: "device", Slug: "drucker", Name: "Drucker"},
		{ID: "6", Kind: "ups", Slug: "usv", Name: "USV"},
	} {
		e.Attrs = map[string]any{}
		g.ents = append(g.ents, e)
	}
	// A hand-drawn edge must survive the sync.
	g.edges = append(g.edges, pdk.Edge{From: "5", Rel: "located_in", To: "3", Source: "manual"})
	return g
}

func plan(t *testing.T, fp Floorplan) json.RawMessage {
	t.Helper()
	j, err := json.Marshal(fp)
	if err != nil {
		t.Fatal(err)
	}
	return j
}

func TestValidate(t *testing.T) {
	bad := []string{
		`{"rooms":[{"id":"r1","points":[[0,0],[1,1]]}]}`,
		`{"rooms":[{"id":"r1","points":[[0,0],[1,0],[1,1]],"color":"#fff"}]}`,
		`{"devices":[{"id":"d1"}]}`,
		`{"devices":[{"id":"x","entity":"a"},{"id":"x","entity":"b"}]}`,
		`{"width":2000000}`,
		`{"walls":[{"id":"w","a":[0,0],"b":[0,0]}]}`,
		`{"walls":[{"id":"w","a":[0,0],"b":[1000,0]}],"openings":[{"id":"o","wall":"w","kind":"door","offset":900,"width":900}]}`,
		`{"cables":[{"id":"c","kind":"fibre","points":[[0,0,0],[1,1,0]]}]}`,
		`{"photos":[{"id":"p","file":"../x","x":0,"y":0}]}`,
		`{"measurements":[{"id":"m","x":0,"y":0,"rssi":10}]}`,
		`not json`,
	}
	for _, s := range bad {
		if res, _ := Validate(json.RawMessage(s)); len(res.Problems) == 0 {
			t.Errorf("accepted %s", s)
		}
	}
	res, fp := Validate(json.RawMessage(`{"description":"EG","floor":"eg","rooms":[{"id":"r1","name":" Küche ","entity":"kueche","points":[[0,0],[4000,0],[4000,3000]]}],
		"devices":[{"id":"d1","entity":"fritzbox","x":1,"y":1}],"walls":[{"id":"w","a":[0,0],"b":[4000,0]}],
		"cables":[{"id":"c","points":[[0,0,0],[10,0,2400]],"from":"fritzbox","to":"drucker"}]}`))
	if len(res.Problems) > 0 {
		t.Fatalf("problems: %+v", res.Problems)
	}
	if fp.Width != 20000 || fp.Height != 15000 || fp.Rooms[0].Name != "Küche" || fp.Walls[0].Thickness != 120 || fp.Cables[0].Kind != "network" {
		t.Fatalf("defaults: %+v", fp)
	}
	for _, want := range []string{"EG", "@kueche", "@fritzbox", "@drucker", "@eg", "Küche"} {
		if !strings.Contains(res.Text, want) {
			t.Errorf("text %q lacks %q", res.Text, want)
		}
	}
	if strings.Count(res.Text, "@fritzbox") != 1 {
		t.Errorf("mentions once: %q", res.Text)
	}
	if !strings.Contains(string(res.Content), `"thickness":120`) {
		t.Errorf("content: %s", res.Content)
	}
}

func TestPolygon(t *testing.T) {
	l := [][2]float64{{0, 0}, {4, 0}, {4, 1}, {1, 1}, {1, 4}, {0, 4}} // L shape
	if a := polygonArea(l); a != 7 {
		t.Fatalf("area %v", a)
	}
	if !inPolygon(0.5, 3, l) || inPolygon(3, 3, l) {
		t.Fatal("point in L")
	}
	if p := labelPoint(l); !inPolygon(p[0], p[1], l) {
		t.Fatalf("label outside: %v", p)
	}
}

// TestSync covers located_in by position, part_of floor, room area, cables
// and that only the plan's own edges are replaced.
func TestSync(t *testing.T) {
	g := house()
	kitchen := Room{ID: "r1", Name: "Küche", Entity: "kueche", Color: "green", Points: [][2]float64{{0, 0}, {4000, 0}, {4000, 3000}, {0, 3000}}}
	hall := Room{ID: "r2", Name: "Flur", Entity: "flur", Points: [][2]float64{{4000, 0}, {6000, 0}, {6000, 3000}, {4000, 3000}}}
	fp := Floorplan{Floor: "eg", Rooms: []Room{kitchen, hall}, Devices: []Device{{ID: "d1", Entity: "fritzbox", X: 1000, Y: 1000}, {ID: "d2", Entity: "drucker", X: 1500, Y: 2000}},
		Cables: []Cable{{ID: "c1", Kind: "network", From: "fritzbox", To: "drucker", Points: [][3]float64{{0, 0, 0}, {1, 1, 0}}}, {ID: "c2", Kind: "power", From: "drucker", To: "usv", Points: [][3]float64{{0, 0, 0}, {1, 1, 0}}}}}
	if _, err := Sync(g, fp); err != nil {
		t.Fatal(err)
	}
	own := "plugin:" + PluginID
	if r := g.rels("fritzbox"); r["located_in>kueche"] != own {
		t.Fatalf("router in kitchen: %v", r)
	}
	if r := g.rels("drucker"); r["located_in>kueche"] != own || r["located_in>flur"] != "manual" || r["wired_to>fritzbox"] != own || r["powered_by>usv"] != own {
		t.Fatalf("printer: %v", r)
	}
	if r := g.rels("kueche"); r["part_of>eg"] != own {
		t.Fatalf("room on floor: %v", r)
	}
	if a := g.ent("kueche").Attrs["area"]; a != 12.0 {
		t.Fatalf("area: %v", a)
	}

	// Moving the router to the hall replaces only the plan's own edge; edges
	// the core drew before the move ("floorplan") count as the plan's.
	g.edges = append(g.edges, pdk.Edge{From: "2", Rel: "part_of", To: "1", Source: "floorplan"})
	fp.Devices[0].X = 5000
	fp.Devices[1].X = 9000 // outside every room
	fp.Floor = ""
	n := len(g.ops)
	res, err := Sync(g, fp)
	if err != nil {
		t.Fatal(err)
	}
	if r := g.rels("fritzbox"); r["located_in>flur"] != own || r["located_in>kueche"] != "" {
		t.Fatalf("moved router: %v", r)
	}
	if r := g.rels("drucker"); r["located_in>kueche"] != "" || r["located_in>flur"] != "manual" {
		t.Fatalf("printer outside: %v", r)
	}
	if r := g.rels("kueche"); len(r) != 0 {
		t.Fatalf("no floor any more: %v", r)
	}
	if res.Updated != 0 || len(g.ops)-n != res.Linked+res.Unlinked {
		t.Fatalf("area stays, ops: %+v %d", res, len(g.ops)-n)
	}
}

func TestBlockAndRender(t *testing.T) {
	g := house()
	fp := Floorplan{Width: 6000, Height: 3000, Image: "IMG1", ImageWidth: 6000,
		Rooms:    []Room{{ID: "r1", Name: "Küche", Entity: "kueche", Points: [][2]float64{{0, 0}, {4000, 0}, {4000, 3000}, {0, 3000}}}},
		Devices:  []Device{{ID: "d1", Entity: "drucker", X: 1000, Y: 1000}, {ID: "d2", Entity: "fritzbox", X: 5000, Y: 1000}},
		Walls:    []Wall{{ID: "w1", A: [2]float64{0, 0}, B: [2]float64{4000, 0}, Thickness: 120}},
		Openings: []Opening{{ID: "o1", Wall: "w1", Kind: "window", Offset: 2000, Width: 1200}}}
	g.docs["eg"] = pdk.Doc{Slug: "eg", Type: "floorplan", Title: "Erdgeschoss", Content: plan(t, fp)}
	g.docs["page"] = pdk.Doc{Slug: "page", Type: "markdown"}

	s, ps := ParseBlock("plan: eg\nraum: küche\ndevices: ja")
	if len(ps) > 0 || s.Plan != "eg" || s.Room != "küche" || !s.Devices {
		t.Fatalf("parse: %+v %+v", s, ps)
	}
	if _, ps := ParseBlock("plan: Not A Slug\nFoo Bar"); len(ps) != 2 {
		t.Fatalf("problems: %+v", ps)
	}
	if _, ps := ParseBlock(""); len(ps) != 1 {
		t.Fatal("a plan is needed")
	}
	r, err := RenderBlock(g, pdk.BlockRender{Source: "plan: eg\nroom: Küche"})
	if err != nil || len(r.Problems) > 0 {
		t.Fatalf("render: %v %+v", err, r.Problems)
	}
	if !strings.Contains(r.SVG, "Drucker") || strings.Contains(r.SVG, "Fritzbox") || !strings.Contains(r.SVG, "var(--bad") || !strings.Contains(r.SVG, `id="dev-drucker"`) {
		t.Fatalf("the room shows its devices with status: %s", r.SVG)
	}
	if strings.Contains(r.SVG, "phx-file") {
		t.Fatal("room excerpts leave the background out")
	}
	if r, _ := RenderBlock(g, pdk.BlockRender{Source: "eg", Public: true}); strings.Contains(r.SVG, "Drucker") || !strings.Contains(r.SVG, "dev-drucker") {
		t.Fatalf("public pictures show dots without names: %s", r.SVG)
	}
	for src, want := range map[string]string{"plan: nope": "no floor plan", "plan: page": "not a floor plan", "plan: eg\nroom: Bad": "no room"} {
		if r, _ := RenderBlock(g, pdk.BlockRender{Source: src}); len(r.Problems) != 1 || !strings.Contains(r.Problems[0].Message, want) {
			t.Errorf("%s: %+v", src, r.Problems)
		}
	}
	d, err := RenderDoc(g, pdk.DocRenderInput{Title: "Erdgeschoss", Content: plan(t, fp)})
	if err != nil || !strings.Contains(d.SVG, `href="phx-file:IMG1"`) || !strings.Contains(d.SVG, "Fritzbox") || !strings.Contains(d.SVG, "var(--tc-blue)") {
		t.Fatalf("document: %v %s", err, d.SVG)
	}
	if d, _ := RenderDoc(g, pdk.DocRenderInput{Content: plan(t, fp), Options: "Bad"}); d.SVG != "" {
		t.Fatal("unknown room: no picture")
	}
}

func TestTools(t *testing.T) {
	g := house()
	fp := Floorplan{Rooms: []Room{{ID: "r1", Name: "Küche", Entity: "kueche", Points: [][2]float64{{0, 0}, {4000, 0}, {4000, 3000}, {0, 3000}}}},
		Devices: []Device{{ID: "d1", Entity: "drucker", X: 1000, Y: 1000}, {ID: "d2", Entity: "fritzbox", X: 9000, Y: 1000}}}
	g.docs["eg"] = pdk.Doc{Slug: "eg", Type: "floorplan", Title: "Erdgeschoss", Version: 3, Content: plan(t, fp)}
	out, err := RunTool(g, pdk.ToolCall{Name: "floorplan.get", Args: json.RawMessage(`{"document":"eg"}`)})
	if err != nil {
		t.Fatal(err)
	}
	m := out.(map[string]any)
	rooms := m["rooms"].([]RoomSummary)
	if len(rooms) != 1 || rooms[0].AreaM2 != 12 || len(rooms[0].Devices) != 1 || rooms[0].Devices[0] != "drucker" || m["outside"].([]string)[0] != "fritzbox" {
		t.Fatalf("get: %+v", m)
	}
	if _, err := RunTool(g, pdk.ToolCall{Name: "floorplan.save", Args: json.RawMessage(`{"floorplan":{}}`)}); err == nil || !strings.Contains(err.Error(), "title") {
		t.Fatalf("new plans need a title: %v", err)
	}
	if _, err := RunTool(g, pdk.ToolCall{Name: "floorplan.save", Args: json.RawMessage(`{"title":"OG","floorplan":{"devices":[{"id":"d"}]}}`)}); err == nil || !strings.Contains(err.Error(), "devices[0]") {
		t.Fatalf("invalid plans are refused: %v", err)
	}
	if _, err := RunTool(g, pdk.ToolCall{Name: "floorplan.save", Args: json.RawMessage(`{"title":"OG","category":"Haus","floorplan":{"rooms":[]}}`)}); err != nil {
		t.Fatal(err)
	}
	if s := g.saved[0]; s.Type != "floorplan" || s.Title != "OG" || s.Category != "Haus" || !strings.Contains(string(s.Content), `"width":20000`) {
		t.Fatalf("saved: %+v", s)
	}
	if _, err := RunTool(g, pdk.ToolCall{Name: "floorplan.save", Args: json.RawMessage(`{"document":"eg","floorplan":{"rooms":[]}}`)}); err != nil || g.saved[1].Ref != "eg" || g.saved[1].Type != "" {
		t.Fatalf("replace: %v %+v", err, g.saved)
	}
}
