package main

// Floor plans (ADR-0034, moved into this plugin by ADR-0087): a document of
// type "floorplan" holds rooms as polygons and devices as points, all in
// millimetres, plus walls with doors and windows, cables, photos and Wi-Fi
// measurements. Rooms and devices refer to entries; saving the plan keeps
// the graph in step (sync.go).

import (
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"strings"

	"github.com/phoedox/phoedox-sdk/go/pdk"
)

// Floorplan is the content of a floor plan document.
type Floorplan struct {
	Description string `json:"description,omitempty"`
	// Floor is the slug of a floor entry the rooms are part of.
	Floor string `json:"floor,omitempty"`
	// Image is an optional background (a project file id) drawn from the
	// origin; ImageWidth is its width in millimetres, set by calibration.
	Image      string  `json:"image,omitempty"`
	ImageWidth float64 `json:"imageWidth,omitempty"`
	// Width and Height are the drawing area in millimetres.
	Width        float64       `json:"width"`
	Height       float64       `json:"height"`
	Rooms        []Room        `json:"rooms"`
	Devices      []Device      `json:"devices"`
	Walls        []Wall        `json:"walls,omitempty"`
	Openings     []Opening     `json:"openings,omitempty"`
	Photos       []Photo       `json:"photos,omitempty"`
	Cables       []Cable       `json:"cables,omitempty"`
	Measurements []Measurement `json:"measurements,omitempty"`
}

// Measurement is a Wi-Fi measurement at a point: signal strength (dBm,
// negative) and/or a speed test (Mbit/s, ms). Zero means not measured.
type Measurement struct {
	ID   string  `json:"id"`
	X    float64 `json:"x"`
	Y    float64 `json:"y"`
	RSSI float64 `json:"rssi,omitempty"`
	Down float64 `json:"down,omitempty"`
	Up   float64 `json:"up,omitempty"`
	Ping float64 `json:"ping,omitempty"`
	SSID string  `json:"ssid,omitempty"`
	At   string  `json:"at,omitempty"` // RFC 3339
}

// Cable is a cable route: points with x, y and the height above this floor
// (mm). From and To are the entries at its ends.
type Cable struct {
	ID     string       `json:"id"`
	Kind   string       `json:"kind"` // network | power | coax | other
	Label  string       `json:"label,omitempty"`
	Points [][3]float64 `json:"points"`
	From   string       `json:"from,omitempty"`
	To     string       `json:"to,omitempty"`
	Entity string       `json:"entity,omitempty"` // the cable itself as an entry, optional
}

// Wall is a straight wall from A to B (centre line).
type Wall struct {
	ID        string     `json:"id"`
	A         [2]float64 `json:"a"`
	B         [2]float64 `json:"b"`
	Thickness float64    `json:"thickness"`        // mm
	Height    float64    `json:"height,omitempty"` // mm, 0 = plan default
}

// Opening is a door or window in a wall.
type Opening struct {
	ID     string  `json:"id"`
	Wall   string  `json:"wall"`
	Kind   string  `json:"kind"`   // door or window
	Offset float64 `json:"offset"` // mm from the wall's start to the opening's centre
	Width  float64 `json:"width"`  // mm
}

// Photo places a project image on the plan.
type Photo struct {
	ID      string  `json:"id"`
	File    string  `json:"file"`
	X       float64 `json:"x"`
	Y       float64 `json:"y"`
	Caption string  `json:"caption,omitempty"`
}

// Room is a room polygon.
type Room struct {
	ID     string       `json:"id"`
	Name   string       `json:"name"`
	Entity string       `json:"entity,omitempty"`
	Color  string       `json:"color,omitempty"`
	Points [][2]float64 `json:"points"`
}

// Device places an entry on the plan.
type Device struct {
	ID     string  `json:"id"`
	Entity string  `json:"entity"`
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
}

var (
	idRe    = regexp.MustCompile(`^[A-Za-z0-9_-]{1,40}$`)
	colorRe = regexp.MustCompile(`^(gray|red|orange|yellow|green|blue|purple|pink)?$`)
)

const (
	maxSize       = 1_000_000 // 1 km in mm
	maxRooms      = 500
	maxDevices    = 2000
	maxRoomPoints = 200
	maxWalls      = 5000
	maxOpenings   = 2000
	maxPhotos     = 500
	maxCables     = 1000
	maxMeasures   = 2000
	maxCablePts   = 200
)

func finite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }

// Parse reads a plan; missing lists become empty ones.
func Parse(raw json.RawMessage) (Floorplan, error) {
	var fp Floorplan
	if len(raw) > 0 && string(raw) != "null" {
		if err := json.Unmarshal(raw, &fp); err != nil {
			return fp, fmt.Errorf("the floor plan is not valid JSON: %v", err)
		}
	}
	return fp, nil
}

// Validate checks a plan and cleans it up (defaults, trimmed texts). It
// returns the problems, the cleaned plan and the search text: the
// description and "@slug" of every entry on the plan (mentions link them
// to the plan).
func Validate(raw json.RawMessage) (pdk.DocValidateResult, Floorplan) {
	fp, err := Parse(raw)
	if err != nil {
		return pdk.DocValidateResult{Problems: []pdk.DocProblem{{Message: err.Error()}}}, fp
	}
	var probs []pdk.DocProblem
	bad := func(path, msg string) { probs = append(probs, pdk.DocProblem{Path: path, Message: msg}) }
	if fp.Width <= 0 {
		fp.Width = 20000
	}
	if fp.Height <= 0 {
		fp.Height = 15000
	}
	if !finite(fp.Width) || !finite(fp.Height) || fp.Width > maxSize || fp.Height > maxSize {
		bad("width", "the size must be at most 1 km")
	}
	if !finite(fp.ImageWidth) || fp.ImageWidth < 0 || fp.ImageWidth > maxSize {
		bad("imageWidth", "invalid width of the background")
	}
	if fp.Image != "" && !idRe.MatchString(fp.Image) {
		bad("image", "invalid file id")
	}
	if len(fp.Rooms) > maxRooms || len(fp.Devices) > maxDevices || len(fp.Walls) > maxWalls || len(fp.Openings) > maxOpenings ||
		len(fp.Photos) > maxPhotos || len(fp.Cables) > maxCables || len(fp.Measurements) > maxMeasures {
		bad("", "too many elements")
	}
	if fp.Rooms == nil {
		fp.Rooms = []Room{}
	}
	if fp.Devices == nil {
		fp.Devices = []Device{}
	}
	inside := func(x, y float64) bool {
		return finite(x) && finite(y) && x >= -maxSize && y >= -maxSize && x <= maxSize && y <= maxSize
	}
	ids := map[string]bool{}
	newID := func(id string) bool {
		if !idRe.MatchString(id) || ids[id] {
			return false
		}
		ids[id] = true
		return true
	}
	var refs []string
	for i := range fp.Rooms {
		r := &fp.Rooms[i]
		path := fmt.Sprintf("rooms[%d]", i)
		r.Name = strings.TrimSpace(r.Name)
		if !newID(r.ID) {
			bad(path, "needs a unique id (A–Z, 0–9, _ and -)")
		}
		if len(r.Points) < 3 || len(r.Points) > maxRoomPoints {
			bad(path, fmt.Sprintf("needs 3 to %d points", maxRoomPoints))
		}
		if len(r.Name) > 200 || !colorRe.MatchString(r.Color) {
			bad(path, "invalid name or color")
		}
		for _, pt := range r.Points {
			if !inside(pt[0], pt[1]) {
				bad(path, "a point is outside the plan")
				break
			}
		}
		if r.Entity != "" {
			refs = append(refs, r.Entity)
		}
	}
	for i := range fp.Devices {
		d := &fp.Devices[i]
		path := fmt.Sprintf("devices[%d]", i)
		if !newID(d.ID) || d.Entity == "" || !inside(d.X, d.Y) {
			bad(path, "needs a unique id, an entry and a position on the plan")
			continue
		}
		refs = append(refs, d.Entity)
	}
	walls := map[string]float64{} // id → length
	for i := range fp.Walls {
		w := &fp.Walls[i]
		path := fmt.Sprintf("walls[%d]", i)
		if w.Thickness == 0 {
			w.Thickness = 120
		}
		length := math.Hypot(w.B[0]-w.A[0], w.B[1]-w.A[1])
		if !newID(w.ID) || !inside(w.A[0], w.A[1]) || !inside(w.B[0], w.B[1]) || !(length > 0) ||
			!finite(w.Thickness) || w.Thickness < 10 || w.Thickness > 2000 || !finite(w.Height) || w.Height < 0 || w.Height > 100_000 {
			bad(path, "needs a unique id, two different ends on the plan, a thickness of 10–2000 mm and a height up to 100 m")
			continue
		}
		walls[w.ID] = length
	}
	for i := range fp.Openings {
		o := &fp.Openings[i]
		path := fmt.Sprintf("openings[%d]", i)
		length, ok := walls[o.Wall]
		if !newID(o.ID) || !ok || (o.Kind != "door" && o.Kind != "window") ||
			!finite(o.Width) || o.Width < 100 || o.Width > length || !finite(o.Offset) || o.Offset-o.Width/2 < -1 || o.Offset+o.Width/2 > length+1 {
			bad(path, "needs a unique id, a wall, kind door or window and must fit into the wall")
		}
	}
	cableKinds := map[string]bool{"network": true, "power": true, "coax": true, "other": true}
	for i := range fp.Cables {
		c := &fp.Cables[i]
		path := fmt.Sprintf("cables[%d]", i)
		c.Label = strings.TrimSpace(c.Label)
		if c.Kind == "" {
			c.Kind = "network"
		}
		ok := newID(c.ID) && cableKinds[c.Kind] && len(c.Points) >= 2 && len(c.Points) <= maxCablePts && len(c.Label) <= 200
		for _, pt := range c.Points {
			ok = ok && inside(pt[0], pt[1]) && finite(pt[2]) && pt[2] >= -20000 && pt[2] <= 100000
		}
		if !ok {
			bad(path, "needs a unique id, kind network, power, coax or other and 2 to 200 points")
			continue
		}
		for _, r := range []string{c.From, c.To, c.Entity} {
			if r != "" {
				refs = append(refs, r)
			}
		}
	}
	for i := range fp.Photos {
		ph := &fp.Photos[i]
		ph.Caption = strings.TrimSpace(ph.Caption)
		if !newID(ph.ID) || !idRe.MatchString(ph.File) || !inside(ph.X, ph.Y) || len(ph.Caption) > 500 {
			bad(fmt.Sprintf("photos[%d]", i), "needs a unique id, a file and a position on the plan")
		}
	}
	for i := range fp.Measurements {
		m := &fp.Measurements[i]
		m.SSID = strings.TrimSpace(m.SSID)
		ok := newID(m.ID) && inside(m.X, m.Y) && len(m.SSID) <= 64 && len(m.At) <= 40
		for _, v := range []float64{m.RSSI, m.Down, m.Up, m.Ping} {
			ok = ok && finite(v)
		}
		ok = ok && m.RSSI >= -130 && m.RSSI <= 0 && m.Down >= 0 && m.Down <= 100000 && m.Up >= 0 && m.Up <= 100000 && m.Ping >= 0 && m.Ping <= 60000
		if !ok {
			bad(fmt.Sprintf("measurements[%d]", i), "invalid measurement")
		}
	}
	if fp.Floor != "" {
		refs = append(refs, fp.Floor)
	}
	if len(probs) > 0 {
		return pdk.DocValidateResult{Problems: probs}, fp
	}
	j, _ := json.Marshal(fp)
	text := fp.Description
	seen := map[string]bool{}
	for _, r := range refs {
		if idRe.MatchString(r) && !seen[r] {
			seen[r] = true
			text += " @" + r
		}
	}
	for _, r := range fp.Rooms {
		if r.Name != "" {
			text += " " + r.Name
		}
	}
	return pdk.DocValidateResult{Content: j, Text: strings.TrimSpace(text)}, fp
}

// polygonArea is the area of a polygon (shoelace formula).
func polygonArea(pts [][2]float64) float64 {
	a := 0.0
	for i := range pts {
		j := (i + 1) % len(pts)
		a += pts[i][0]*pts[j][1] - pts[j][0]*pts[i][1]
	}
	return math.Abs(a) / 2
}

// inPolygon reports whether (x, y) lies inside the polygon (ray casting).
func inPolygon(x, y float64, pts [][2]float64) bool {
	in := false
	for i, j := 0, len(pts)-1; i < len(pts); j, i = i, i+1 {
		xi, yi, xj, yj := pts[i][0], pts[i][1], pts[j][0], pts[j][1]
		if (yi > y) != (yj > y) && x < (xj-xi)*(y-yi)/(yj-yi)+xi {
			in = !in
		}
	}
	return in
}

// RoomAt returns the room containing the point; the smallest one wins when
// rooms overlap.
func (fp Floorplan) RoomAt(x, y float64) (Room, bool) {
	var best Room
	found, bestArea := false, math.MaxFloat64
	for _, r := range fp.Rooms {
		if inPolygon(x, y, r.Points) {
			if a := polygonArea(r.Points); a < bestArea {
				best, bestArea, found = r, a, true
			}
		}
	}
	return best, found
}
