package main

import (
	"fmt"
	"math"
)

// The whiteboard of a process: lanes (or the pool) as frames, tasks as
// boxes, events as circles, gateways as diamonds, data stores and the flows
// between them. Positions come from the file's diagram; without one the
// steps are laid out left to right by flow, one row per lane. Shapes link
// to their entries, so the board leads to the knowledge graph.

// Default sizes as BPMN modelers draw them.
const (
	taskW, taskH       = 140.0, 80.0
	eventSize          = 40.0
	gatewaySize        = 50.0
	colGap, rowH       = 190.0, 170.0
	lanePad, labelLane = 30.0, 40.0
)

type wbEl = map[string]any

type boardBuilder struct {
	els   []wbEl
	ids   map[string]string // BPMN id -> element id
	boxes map[string]Box    // BPMN id -> box on the board
	n     int
}

func (b *boardBuilder) add(bpmnID string, e wbEl) string {
	b.n++
	id := fmt.Sprintf("e%d", b.n)
	e["id"] = id
	e["order"] = fmt.Sprintf("%06d", b.n)
	if bpmnID != "" {
		b.ids[bpmnID] = id
	}
	b.els = append(b.els, e)
	return id
}

// BoardFor draws a top-level process with its embedded subprocesses.
func BoardFor(m *Model, pr *Process, stepSlug, sysSlug map[string]string) map[string]any {
	b := &boardBuilder{ids: map[string]string{}, boxes: map[string]Box{}}
	procs := []*Process{pr}
	for i := 0; i < len(procs); i++ {
		for _, p := range m.Processes {
			if p.Parent == procs[i].ID {
				procs = append(procs, p)
			}
		}
	}
	// Positions: the diagram's, or a layout of our own.
	haveDI := false
	for _, n := range pr.Nodes {
		if _, ok := m.Shapes[n.ID]; ok {
			haveDI = true
			break
		}
	}
	laneBoxes := map[string]Box{}
	if haveDI {
		for _, p := range procs {
			for _, n := range p.Nodes {
				if s, ok := m.Shapes[n.ID]; ok {
					b.boxes[n.ID] = s
				}
			}
			for _, s := range p.Stores {
				if sh, ok := m.Shapes[s.ID]; ok {
					b.boxes[s.ID] = sh
				}
			}
			for _, l := range p.Lanes {
				if sh, ok := m.Shapes[l.ID]; ok {
					laneBoxes[l.ID] = sh
				}
			}
		}
	} else {
		autoLayout(pr, b.boxes, laneBoxes)
	}
	// Frames first, so they lie behind the steps.
	laneFrame := map[string]string{}
	for _, l := range pr.Lanes {
		box, ok := laneBoxes[l.ID]
		if !ok || l.Name == "" {
			continue
		}
		laneFrame[l.ID] = b.add(l.ID, wbEl{"type": "frame", "x": box.X, "y": box.Y, "w": box.W, "h": box.H, "text": l.Name})
	}
	if len(laneFrame) == 0 {
		// No lanes: the pool (or the steps' bounds) as one frame with the process's name.
		if x0, y0, x1, y1, ok := bounds(b.boxes); ok {
			laneFrame[""] = b.add("", wbEl{"type": "frame", "x": x0 - lanePad, "y": y0 - lanePad - 20, "w": x1 - x0 + 2*lanePad, "h": y1 - y0 + 2*lanePad + 40, "text": pr.Name})
		}
	}
	frameOf := func(n *FlowNode) string {
		if f := laneFrame[n.Lane]; f != "" {
			return f
		}
		return laneFrame[""]
	}
	for _, p := range procs {
		for _, n := range p.Nodes {
			box, ok := b.boxes[n.ID]
			if !ok {
				continue
			}
			e := wbEl{"x": box.X, "y": box.Y, "w": box.W, "h": box.H, "smooth": true}
			if s := stepSlug[n.ID]; s != "" {
				e["entity"] = s
			}
			if f := frameOf(n); f != "" && p == pr {
				e["frame"] = f
			}
			label := ""
			switch {
			case IsEvent(n.Kind):
				e["type"], e["stroke"] = "ellipse", map[string]string{"start_event": "green", "end_event": "red"}[n.Kind]
				if e["stroke"] == "" {
					e["stroke"] = "orange"
				}
				if n.Kind == "end_event" {
					e["width"] = 4
				}
				label = n.Name
			case IsGateway(n.Kind):
				e["type"], e["stroke"] = "diamond", "yellow"
				e["text"] = map[string]string{"exclusive_gateway": "×", "parallel_gateway": "+", "inclusive_gateway": "○", "event_gateway": "◇", "complex_gateway": "✱"}[n.Kind]
				e["fontSize"] = 22
				label = n.Name
			default:
				e["type"], e["stroke"], e["text"] = "rect", "blue", n.Name
				e["fontSize"] = 15
				if n.Kind == "subprocess" || n.Kind == "call_activity" {
					e["stroke"] = "purple"
				}
				if n.Kind == "call_activity" {
					e["width"] = 4
				}
			}
			b.add(n.ID, e)
			if label != "" {
				// Names of events go below the shape, of gateways above it (as BPMN modelers draw them).
				t := wbEl{"type": "text", "x": box.X + box.W/2 - 70, "y": box.Y + box.H + 4, "w": 140, "h": 36, "text": label, "align": "center", "fontSize": 13, "smooth": true}
				if IsGateway(n.Kind) {
					// Above and left of the diamond: incoming flows usually come from above or the left.
					t["x"], t["y"], t["align"] = box.X-146, box.Y-34, "right"
				}
				if f, ok := e["frame"]; ok {
					t["frame"] = f
				}
				b.add("", t)
			}
		}
		for _, s := range p.Stores {
			box, ok := b.boxes[s.ID]
			if !ok {
				continue
			}
			e := wbEl{"type": "rect", "x": box.X, "y": box.Y, "w": math.Max(box.W, 80), "h": math.Max(box.H, 50), "stroke": "gray", "text": s.Name, "fontSize": 13, "smooth": true}
			if sl := sysSlug[s.ID]; sl != "" {
				e["entity"] = sl
			}
			b.add(s.ID, e)
		}
	}
	for _, p := range procs {
		for _, f := range p.Flows {
			b.arrow(m, f, "")
		}
	}
	for _, f := range m.Messages {
		if b.ids[f.From] != "" && b.ids[f.To] != "" {
			b.arrow(m, f, "dashed")
		}
	}
	return map[string]any{"version": 1, "background": "dots", "elements": b.els}
}

// arrow draws a flow between two drawn shapes.
func (b *boardBuilder) arrow(m *Model, f Flow, dash string) {
	from, to := b.ids[f.From], b.ids[f.To]
	if from == "" || to == "" {
		return
	}
	var pts [][2]float64
	if wp, ok := m.Edges[f.ID]; ok && len(m.Shapes) > 0 {
		for _, p := range wp {
			pts = append(pts, [2]float64{p.X, p.Y})
		}
	} else {
		a, c := b.boxes[f.From], b.boxes[f.To]
		pts = [][2]float64{{a.X + a.W/2, a.Y + a.H/2}, {c.X + c.W/2, c.Y + c.H/2}}
	}
	e := wbEl{"type": "arrow", "points": pts, "stroke": "gray", "smooth": true, "fontSize": 13,
		"start": map[string]any{"element": from}, "end": map[string]any{"element": to}}
	label := f.Name
	if label == "" && f.Condition != "" {
		label = f.Condition
		if len([]rune(label)) > 40 {
			label = string([]rune(label)[:39]) + "…"
		}
	}
	if label != "" {
		e["text"] = label
	}
	if dash != "" {
		e["dash"] = dash
	}
	b.add(f.ID, e)
}

// autoLayout places steps left to right by flow, one row per lane.
func autoLayout(pr *Process, boxes map[string]Box, laneBoxes map[string]Box) {
	level := pr.Levels()
	laneRow := map[string]int{}
	for i, l := range pr.Lanes {
		laneRow[l.ID] = i
	}
	rows := len(pr.Lanes)
	if rows == 0 {
		rows = 1
	}
	taken := map[[2]int]int{}
	maxCol := 0
	for _, n := range pr.Order() {
		col, row := level[n.ID], laneRow[n.Lane]
		k := [2]int{col, row}
		slot := taken[k]
		taken[k]++
		w, h := taskW, taskH
		switch {
		case IsEvent(n.Kind):
			w, h = eventSize, eventSize
		case IsGateway(n.Kind):
			w, h = gatewaySize, gatewaySize
		}
		cx := labelLane + lanePad + float64(col)*colGap + taskW/2
		cy := float64(row)*rowH + rowH/2 + float64(slot)*(taskH+30)
		boxes[n.ID] = Box{X: cx - w/2, Y: cy - h/2, W: w, H: h}
		if col > maxCol {
			maxCol = col
		}
	}
	// Rows grow with steps stacked in one column.
	extra := map[int]float64{}
	for k, c := range taken {
		if e := float64(c-1) * (taskH + 30); e > extra[k[1]] {
			extra[k[1]] = e
		}
	}
	offset := 0.0
	shift := map[int]float64{}
	for r := 0; r < rows; r++ {
		shift[r] = offset
		offset += extra[r]
	}
	for _, n := range pr.Nodes {
		if bx, ok := boxes[n.ID]; ok {
			bx.Y += shift[laneRow[n.Lane]]
			boxes[n.ID] = bx
		}
	}
	width := labelLane + 2*lanePad + float64(maxCol)*colGap + taskW
	for i, l := range pr.Lanes {
		laneBoxes[l.ID] = Box{X: 0, Y: float64(i)*rowH + shift[i], W: width, H: rowH + extra[i]}
	}
	// Data stores below the steps.
	for i, s := range pr.Stores {
		boxes[s.ID] = Box{X: labelLane + lanePad + float64(i)*colGap, Y: float64(rows)*rowH + offset + 40, W: 80, H: 60}
	}
}

func bounds(m map[string]Box) (x0, y0, x1, y1 float64, ok bool) {
	x0, y0, x1, y1 = math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for _, b := range m {
		x0, y0, x1, y1 = math.Min(x0, b.X), math.Min(y0, b.Y), math.Max(x1, b.X+b.W), math.Max(y1, b.Y+b.H)
		ok = true
	}
	return
}
