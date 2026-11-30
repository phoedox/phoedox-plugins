package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"regexp"
	"strings"

	"github.com/phoedox/phoedox-sdk/go/pdk"
)

// Host is what the backend needs from Phoedox (pdk in WASM, fakes in tests).
type Host interface {
	Graph
	// Status gives the live status of entries.
	Status(refs []string) ([]pdk.EntryStatus, error)
	GetDoc(ref string) (pdk.Doc, error)
	SaveDoc(d pdk.DocSave) (pdk.DocResult, error)
}

// ---- the ```floorplan block ----------------------------------------------

// Spec is a parsed block: the plan document, optionally a room, a title and
// whether devices show.
type Spec struct {
	Plan    string
	Room    string
	Title   string
	Devices bool
}

var (
	docSlug = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)
	keyRe   = regexp.MustCompile(`^(?i)(plan|grundriss|room|raum|title|titel|devices|geraete|geräte)\s*:\s*(.*)$`)
	noRe    = regexp.MustCompile(`(?i)^(no|nein|false|off|0|aus)$`)
)

// ParseBlock reads a block: "plan: ground-floor", "room: Kitchen",
// "title: …", "devices: no", or just the plan's slug.
func ParseBlock(src string) (Spec, []pdk.BlockProblem) {
	s := Spec{Devices: true}
	var ps []pdk.BlockProblem
	for i, l := range strings.Split(src, "\n") {
		l = strings.TrimSpace(l)
		if l == "" || strings.HasPrefix(l, "#") {
			continue
		}
		m := keyRe.FindStringSubmatch(l)
		if m == nil {
			if docSlug.MatchString(l) && s.Plan == "" {
				s.Plan = l
				continue
			}
			ps = append(ps, pdk.BlockProblem{Line: i + 1, Message: fmt.Sprintf("unknown line %q", l)})
			continue
		}
		v := strings.TrimSpace(m[2])
		switch strings.ToLower(m[1]) {
		case "plan", "grundriss":
			if docSlug.MatchString(v) {
				s.Plan = v
			} else {
				ps = append(ps, pdk.BlockProblem{Line: i + 1, Message: fmt.Sprintf("%q is not a page slug (plan: <floor plan>)", v)})
			}
		case "room", "raum":
			s.Room = v
		case "title", "titel":
			s.Title = v
		default:
			s.Devices = !noRe.MatchString(v)
		}
	}
	if s.Plan == "" && len(ps) == 0 {
		ps = append(ps, pdk.BlockProblem{Line: 1, Message: "which floor plan? plan: <page>"})
	}
	return s, ps
}

// loadPlan reads a floor plan document.
func loadPlan(h Host, ref string) (pdk.Doc, Floorplan, error) {
	d, err := h.GetDoc(ref)
	if err != nil {
		return d, Floorplan{}, fmt.Errorf("there is no floor plan %q", ref)
	}
	if d.Type != "floorplan" {
		return d, Floorplan{}, fmt.Errorf("%q is not a floor plan", ref)
	}
	fp, err := Parse(d.Content)
	return d, fp, err
}

// entries gives names and live status of the devices (nil in public pictures).
func entries(h Host, fp Floorplan, devs []Device, public bool) map[string]Entry {
	if public || len(devs) == 0 {
		return nil
	}
	out := map[string]Entry{}
	if sub, err := h.Subgraph(); err == nil {
		for _, e := range sub.Entities {
			out[e.Slug] = Entry{Name: e.Name, Status: "unknown"}
		}
	}
	var refs []string
	for _, d := range devs {
		refs = append(refs, d.Entity)
	}
	if st, err := h.Status(refs); err == nil {
		for _, s := range st {
			if e, ok := out[s.Slug]; ok {
				e.Status = s.Status
				out[s.Slug] = e
			}
		}
	}
	for _, d := range devs {
		if _, ok := out[d.Entity]; !ok {
			out[d.Entity] = Entry{Name: d.Entity, Status: "unknown"}
		}
	}
	return out
}

// RenderBlock draws a ```floorplan block.
func RenderBlock(h Host, in pdk.BlockRender) (pdk.BlockResult, error) {
	s, ps := ParseBlock(in.Source)
	if len(ps) > 0 {
		return pdk.BlockResult{Problems: ps}, nil
	}
	d, fp, err := loadPlan(h, s.Plan)
	if err != nil {
		return pdk.BlockResult{Problems: []pdk.BlockProblem{{Line: 1, Message: err.Error(), Severity: "warning"}}}, nil
	}
	var room *Room
	if s.Room != "" {
		if room = FindRoom(fp, s.Room); room == nil {
			return pdk.BlockResult{Problems: []pdk.BlockProblem{{Line: 1, Message: fmt.Sprintf("the floor plan %q has no room %q", s.Plan, s.Room), Severity: "warning"}}}, nil
		}
	}
	title := s.Title
	if title == "" {
		title = d.Title
		if room != nil {
			title = room.Name + " · " + d.Title
		}
	}
	pic := Picture{Title: title, Room: room, Devices: s.Devices}
	if s.Devices {
		pic.Entries = entries(h, fp, fp.DevicesIn(room), in.Public)
	}
	return pdk.BlockResult{SVG: SVG(fp, pic)}, nil
}

// RenderDoc draws a floor plan document; options name a room to cut to.
func RenderDoc(h Host, in pdk.DocRenderInput) (pdk.DocRenderResult, error) {
	fp, err := Parse(in.Content)
	if err != nil {
		return pdk.DocRenderResult{}, err
	}
	var room *Room
	if strings.TrimSpace(in.Options) != "" {
		if room = FindRoom(fp, in.Options); room == nil {
			return pdk.DocRenderResult{}, nil
		}
	}
	pic := Picture{Title: in.Title, Room: room, Devices: true, Background: room == nil}
	pic.Entries = entries(h, fp, fp.DevicesIn(room), in.Public)
	return pdk.DocRenderResult{SVG: SVG(fp, pic)}, nil
}

// ---- tools -----------------------------------------------------------------

// SaveInput creates or replaces a plan (floorplan.save).
type SaveInput struct {
	Document  string          `json:"document"`
	Title     string          `json:"title"`
	Category  string          `json:"category"`
	Floorplan json.RawMessage `json:"floorplan"`
}

// RoomSummary is a room of floorplan.get with its area and devices.
type RoomSummary struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Entity  string   `json:"entity,omitempty"`
	AreaM2  float64  `json:"areaM2"`
	Devices []string `json:"devices"`
}

// RunTool answers the plugin's tools.
func RunTool(h Host, tc pdk.ToolCall) (any, error) {
	switch tc.Name {
	case "floorplan.save":
		var in SaveInput
		if err := json.Unmarshal(tc.Args, &in); err != nil {
			return nil, fmt.Errorf("invalid input: %w", err)
		}
		v, _ := Validate(in.Floorplan)
		if len(v.Problems) > 0 {
			var msgs []string
			for _, p := range v.Problems {
				msgs = append(msgs, strings.TrimSpace(p.Path+" "+p.Message))
			}
			return nil, errors.New("the floor plan is not valid: " + strings.Join(msgs, "; "))
		}
		save := pdk.DocSave{Ref: in.Document, Title: in.Title, Category: in.Category, Content: v.Content}
		if in.Document == "" {
			if strings.TrimSpace(in.Title) == "" {
				return nil, errors.New("a new floor plan needs a title")
			}
			save.Type = "floorplan"
		}
		return h.SaveDoc(save)
	case "floorplan.get":
		var in struct {
			Document string `json:"document"`
		}
		if err := json.Unmarshal(tc.Args, &in); err != nil || in.Document == "" {
			return nil, errors.New("document is required")
		}
		d, fp, err := loadPlan(h, in.Document)
		if err != nil {
			return nil, err
		}
		rooms := []RoomSummary{}
		for _, r := range fp.Rooms {
			rs := RoomSummary{ID: r.ID, Name: r.Name, Entity: r.Entity, AreaM2: math.Round(polygonArea(r.Points)/1e5) / 10, Devices: []string{}}
			rooms = append(rooms, rs)
		}
		var outside []string
		for _, dv := range fp.Devices {
			r, ok := fp.RoomAt(dv.X, dv.Y)
			if !ok {
				outside = append(outside, dv.Entity)
				continue
			}
			for i := range rooms {
				if rooms[i].ID == r.ID {
					rooms[i].Devices = append(rooms[i].Devices, dv.Entity)
				}
			}
		}
		return map[string]any{"document": d.Slug, "title": d.Title, "version": d.Version, "floorplan": fp, "rooms": rooms, "outside": outside}, nil
	}
	return nil, fmt.Errorf("unknown tool %q", tc.Name)
}
