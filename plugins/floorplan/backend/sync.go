package main

import (
	"math"

	"github.com/phoedox/phoedox-sdk/go/pdk"
)

// PluginID is this plugin; edges it draws carry "plugin:<id>" as source.
const PluginID = "com.phoedox.floorplan"

// ownEdge: an edge a floor plan drew (this plugin, or the core before the
// move, which wrote "floorplan").
func ownEdge(e pdk.Edge) bool { return e.Source == "plugin:"+PluginID || e.Source == "floorplan" }

// Graph is what syncing needs from the host.
type Graph interface {
	Subgraph() (pdk.Subgraph, error)
	// Apply applies one change; it fails when the data model does not
	// allow a relation, which the sync then skips.
	Apply(op pdk.GraphOp) error
}

// SyncResult counts what a sync changed.
type SyncResult struct{ Linked, Unlinked, Updated int }

// Sync brings the graph in line with a saved plan. It only adds what the
// plan shows and removes edges a floor plan added itself earlier; edges
// people drew by hand stay:
//   - rooms part_of the plan's floor, rooms of kind room get their area (m²);
//   - devices located_in the room they stand in;
//   - network cables wired_to, power cables powered_by between their ends.
func Sync(g Graph, fp Floorplan) (SyncResult, error) {
	var res SyncResult
	sub, err := g.Subgraph()
	if err != nil {
		return res, err
	}
	bySlug := map[string]pdk.Entity{}
	byID := map[string]pdk.Entity{}
	for _, e := range sub.Entities {
		bySlug[e.Slug] = e
		byID[e.ID] = e
	}
	from := map[string][]pdk.Edge{}
	for _, e := range sub.Edges {
		from[e.From] = append(from[e.From], e)
	}
	get := func(slug string) (pdk.Entity, bool) {
		if slug == "" {
			return pdk.Entity{}, false
		}
		e, ok := bySlug[slug]
		return e, ok
	}
	// ensure links a → to with rel (when ok) and removes older plan edges of that rel.
	ensure := func(a pdk.Entity, rel string, to pdk.Entity, ok bool) {
		have := false
		for _, e := range from[a.ID] {
			if e.Rel != rel {
				continue
			}
			if ok && e.To == to.ID {
				have = true
			} else if ownEdge(e) {
				if t, found := byID[e.To]; found && g.Apply(pdk.GraphOp{Op: "unlink", From: a.Slug, Rel: rel, To: t.Slug}) == nil {
					res.Unlinked++
				}
			}
		}
		if ok && !have && g.Apply(pdk.GraphOp{Op: "link", From: a.Slug, Rel: rel, To: to.Slug}) == nil {
			res.Linked++
		}
	}
	linked := func(a, b pdk.Entity, rel string) bool {
		for _, e := range from[a.ID] {
			if e.Rel == rel && e.To == b.ID {
				return true
			}
		}
		return false
	}
	floor, hasFloor := get(fp.Floor)
	for _, r := range fp.Rooms {
		room, ok := get(r.Entity)
		if !ok {
			continue
		}
		ensure(room, "part_of", floor, hasFloor)
		if room.Kind == "room" {
			area := math.Round(polygonArea(r.Points)/1e5) / 10 // mm² → m², one decimal
			if cur, _ := room.Attrs["area"].(float64); cur != area {
				if g.Apply(pdk.GraphOp{Op: "upsert", Kind: "room", ID: room.Slug, Attrs: map[string]any{"area": area}}) == nil {
					res.Updated++
				}
			}
		}
	}
	for _, d := range fp.Devices {
		dev, ok := get(d.Entity)
		if !ok {
			continue
		}
		r, in := fp.RoomAt(d.X, d.Y)
		room, ok := get(r.Entity)
		ensure(dev, "located_in", room, in && ok)
	}
	// Cables link their ends in whichever direction the data model allows;
	// they never remove edges (an entry can have several cables).
	for _, c := range fp.Cables {
		rel := map[string]string{"network": "wired_to", "power": "powered_by"}[c.Kind]
		a, ok1 := get(c.From)
		b, ok2 := get(c.To)
		if rel == "" || !ok1 || !ok2 || a.ID == b.ID || linked(a, b, rel) || linked(b, a, rel) {
			continue
		}
		if g.Apply(pdk.GraphOp{Op: "link", From: a.Slug, Rel: rel, To: b.Slug}) == nil ||
			g.Apply(pdk.GraphOp{Op: "link", From: b.Slug, Rel: rel, To: a.Slug}) == nil {
			res.Linked++
		}
	}
	return res, nil
}
