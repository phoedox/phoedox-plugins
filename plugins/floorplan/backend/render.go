package main

import (
	"fmt"
	"html"
	"math"
	"strconv"
	"strings"
)

// Picture options: one room cuts the view to it, devices can be hidden,
// entries carry names and live status where the reader may see them.
type Picture struct {
	Title   string
	Room    *Room
	Devices bool
	// Entries: slug → name and status (ok, warn, down, unknown); empty in
	// public pictures, which show devices as plain dots.
	Entries map[string]Entry
	// Background draws the plan's image (phx-file reference).
	Background bool
}

// Entry is what a picture shows of an entry.
type Entry struct{ Name, Status string }

func esc(s string) string { return html.EscapeString(s) }

func num(v float64) string { return strconv.FormatFloat(math.Round(v*10)/10, 'f', -1, 64) }

func pts(p [][2]float64) string {
	out := make([]string, len(p))
	for i, q := range p {
		out[i] = num(q[0]) + "," + num(q[1])
	}
	return strings.Join(out, " ")
}

func wallLength(w Wall) float64 { return math.Hypot(w.B[0]-w.A[0], w.B[1]-w.A[1]) }

// wallOutline is the wall as a polygon around its centre line.
func wallOutline(w Wall) [][2]float64 {
	l := wallLength(w)
	if l == 0 {
		l = 1
	}
	nx, ny := -(w.B[1]-w.A[1])/l*(w.Thickness/2), (w.B[0]-w.A[0])/l*(w.Thickness/2)
	return [][2]float64{{w.A[0] + nx, w.A[1] + ny}, {w.B[0] + nx, w.B[1] + ny}, {w.B[0] - nx, w.B[1] - ny}, {w.A[0] - nx, w.A[1] - ny}}
}

// openingSpan is the start and end of an opening on its wall's centre line.
func openingSpan(w Wall, o Opening) ([2]float64, [2]float64) {
	l := wallLength(w)
	if l == 0 {
		l = 1
	}
	dx, dy := (w.B[0]-w.A[0])/l, (w.B[1]-w.A[1])/l
	s, e := o.Offset-o.Width/2, o.Offset+o.Width/2
	return [2]float64{w.A[0] + dx*s, w.A[1] + dy*s}, [2]float64{w.A[0] + dx*e, w.A[1] + dy*e}
}

// labelPoint is a point inside the polygon for its name: the centroid, or
// else the middle of the widest horizontal run.
func labelPoint(p [][2]float64) [2]float64 {
	a, cx, cy := 0.0, 0.0, 0.0
	for i := range p {
		x0, y0 := p[i][0], p[i][1]
		x1, y1 := p[(i+1)%len(p)][0], p[(i+1)%len(p)][1]
		f := x0*y1 - x1*y0
		a += f
		cx += (x0 + x1) * f
		cy += (y0 + y1) * f
	}
	if math.Abs(a) > 1e-9 && inPolygon(cx/(3*a), cy/(3*a), p) {
		return [2]float64{cx / (3 * a), cy / (3 * a)}
	}
	minY, maxY := p[0][1], p[0][1]
	for _, q := range p {
		minY, maxY = min(minY, q[1]), max(maxY, q[1])
	}
	best, bestW := p[0], -1.0
	for k := 1; k < 20; k++ {
		y := minY + (maxY-minY)*float64(k)/20
		var xs []float64
		for i, j := 0, len(p)-1; i < len(p); j, i = i, i+1 {
			if (p[i][1] > y) != (p[j][1] > y) {
				xs = append(xs, (p[j][0]-p[i][0])*(y-p[i][1])/(p[j][1]-p[i][1])+p[i][0])
			}
		}
		for i := 0; i+1 < len(xs); i += 2 {
			x0, x1 := min(xs[i], xs[i+1]), max(xs[i], xs[i+1])
			if x1-x0 > bestW {
				best, bestW = [2]float64{(x0 + x1) / 2, y}, x1-x0
			}
		}
	}
	return best
}

// bounds is the extent of everything drawn; ok is false for an empty plan.
func bounds(fp Floorplan) (minX, minY, maxX, maxY float64, ok bool) {
	add := func(x, y float64) {
		if !ok {
			minX, minY, maxX, maxY, ok = x, y, x, y, true
			return
		}
		minX, minY, maxX, maxY = min(minX, x), min(minY, y), max(maxX, x), max(maxY, y)
	}
	for _, r := range fp.Rooms {
		for _, q := range r.Points {
			add(q[0], q[1])
		}
	}
	for _, w := range fp.Walls {
		add(w.A[0], w.A[1])
		add(w.B[0], w.B[1])
	}
	for _, c := range fp.Cables {
		for _, q := range c.Points {
			add(q[0], q[1])
		}
	}
	for _, d := range fp.Devices {
		add(d.X, d.Y)
	}
	for _, f := range fp.Photos {
		add(f.X, f.Y)
	}
	return
}

// FindRoom finds a room by its name (any case) or its entry ("@slug").
func FindRoom(fp Floorplan, name string) *Room {
	n := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(name), "@"))
	for i, r := range fp.Rooms {
		if strings.ToLower(r.Name) == n {
			return &fp.Rooms[i]
		}
	}
	for i, r := range fp.Rooms {
		if r.Entity == n {
			return &fp.Rooms[i]
		}
	}
	return nil
}

// StatusColor is the colour of a live status (a theme token).
func StatusColor(s string) string {
	switch s {
	case "ok":
		return "var(--good,var(--tc-green))"
	case "warn":
		return "var(--signal,var(--tc-yellow))"
	case "down":
		return "var(--bad,var(--tc-red))"
	}
	return "var(--muted)"
}

// Devices returns the devices of the plan, or of one room.
func (fp Floorplan) DevicesIn(room *Room) []Device {
	var out []Device
	for _, d := range fp.Devices {
		if room == nil || inPolygon(d.X, d.Y, room.Points) {
			out = append(out, d)
		}
	}
	return out
}

// SVG draws the plan: background, rooms with name and area, walls with
// doors and windows, cables, and the devices with their live status.
func SVG(fp Floorplan, o Picture) string {
	var x0, y0, x1, y1 float64
	if o.Room != nil && len(o.Room.Points) > 0 {
		x0, y0, x1, y1 = o.Room.Points[0][0], o.Room.Points[0][1], o.Room.Points[0][0], o.Room.Points[0][1]
		for _, q := range o.Room.Points {
			x0, y0, x1, y1 = min(x0, q[0]), min(y0, q[1]), max(x1, q[0]), max(y1, q[1])
		}
	} else if a, b, c, d, ok := bounds(fp); ok {
		x0, y0, x1, y1 = a, b, c, d
	} else {
		x1, y1 = fp.Width, fp.Height
	}
	span := max(x1-x0, y1-y0, 1000)
	pad := span * 0.06
	vx, vy, vw, vh := x0-pad, y0-pad, x1-x0+2*pad, y1-y0+2*pad
	font := span / 32
	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="%s %s %s %s" width="100%%" role="img" aria-label="%s" style="font-family:var(--font-body,system-ui,sans-serif);display:block">`,
		num(vx), num(vy), num(vw), num(vh), esc(o.Title))
	if o.Background && fp.Image != "" && fp.ImageWidth > 0 && idRe.MatchString(fp.Image) {
		fmt.Fprintf(&b, `<image href="phx-file:%s" x="0" y="0" width="%s" opacity=".55"/>`, fp.Image, num(fp.ImageWidth))
	}
	for _, r := range fp.Rooms {
		if len(r.Points) < 3 {
			continue
		}
		on := o.Room == nil || r.ID == o.Room.ID
		color := r.Color
		if color == "" {
			color = "gray"
		}
		op := "1"
		if !on {
			op = ".35"
		}
		fmt.Fprintf(&b, `<polygon points="%s" style="fill:var(--tb-%s);stroke:var(--tc-%s)" stroke-width="%s" opacity="%s"/>`, pts(r.Points), color, color, num(span/400), op)
		if !on {
			continue
		}
		lp := labelPoint(r.Points)
		fmt.Fprintf(&b, `<text x="%s" y="%s" text-anchor="middle" style="font-size:%spx;font-weight:600;fill:var(--fg)">%s</text>`, num(lp[0]), num(lp[1]), num(font), esc(r.Name))
		if sqm := polygonArea(r.Points) / 1e6; sqm >= 1 {
			fmt.Fprintf(&b, `<text x="%s" y="%s" text-anchor="middle" style="font-size:%spx;fill:var(--muted)">%s m²</text>`, num(lp[0]), num(lp[1]+font*1.2), num(font*0.75), num(sqm))
		}
	}
	for _, w := range fp.Walls {
		fmt.Fprintf(&b, `<polygon points="%s" style="fill:var(--fg)" opacity=".75"/>`, pts(wallOutline(w)))
	}
	walls := map[string]Wall{}
	for _, w := range fp.Walls {
		walls[w.ID] = w
	}
	for _, op := range fp.Openings {
		w, ok := walls[op.Wall]
		if !ok {
			continue
		}
		a, c := openingSpan(w, op)
		fmt.Fprintf(&b, `<line x1="%s" y1="%s" x2="%s" y2="%s" style="stroke:var(--surface)" stroke-width="%s"/>`, num(a[0]), num(a[1]), num(c[0]), num(c[1]), num(w.Thickness*1.05))
		if op.Kind == "window" {
			fmt.Fprintf(&b, `<line x1="%s" y1="%s" x2="%s" y2="%s" style="stroke:var(--tc-blue)" stroke-width="%s"/>`, num(a[0]), num(a[1]), num(c[0]), num(c[1]), num(w.Thickness/3))
		}
	}
	for _, c := range fp.Cables {
		if len(c.Points) < 2 {
			continue
		}
		line := make([][2]float64, len(c.Points))
		for i, q := range c.Points {
			line[i] = [2]float64{q[0], q[1]}
		}
		color := map[string]string{"network": "var(--wire,var(--tc-blue))", "power": "var(--bad,var(--tc-red))", "coax": "var(--tc-purple)"}[c.Kind]
		if color == "" {
			color = "var(--muted)"
		}
		fmt.Fprintf(&b, `<polyline points="%s" style="fill:none;stroke:%s" stroke-width="%s" stroke-dasharray="%s" opacity=".8"/>`, pts(line), color, num(span/300), num(span/80))
	}
	if o.Devices {
		r := span / 70
		for _, d := range fp.DevicesIn(o.Room) {
			e, named := o.Entries[d.Entity]
			fmt.Fprintf(&b, `<g id="dev-%s"><circle cx="%s" cy="%s" r="%s" style="fill:%s;stroke:var(--surface)" stroke-width="%s"/>`,
				esc(d.Entity), num(d.X), num(d.Y), num(r), StatusColor(e.Status), num(r/3))
			if named {
				fmt.Fprintf(&b, `<text x="%s" y="%s" style="font-size:%spx;fill:var(--fg);paint-order:stroke;stroke:var(--surface);stroke-width:%spx">%s</text><title>%s</title>`,
					num(d.X+r*1.5), num(d.Y+r*0.45), num(font*0.8), num(font/5), esc(e.Name), esc(e.Name))
			}
			b.WriteString(`</g>`)
		}
	}
	b.WriteString(`</svg>`)
	return b.String()
}
