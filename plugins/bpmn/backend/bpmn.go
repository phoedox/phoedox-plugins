package main

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"
)

// A small reader for BPMN 2.0 XML as Signavio, ARIS, Camunda, Bizagi and
// others export it. It reads the elements as a tree by their local names, so
// prefixes (bpmn:, bpmn2:, none) do not matter, and keeps what the import
// needs: processes, lanes, flow nodes, sequence and message flows, data
// stores, pools and the diagram's positions.

// node is an XML element by its local name.
type node struct {
	Name     string
	Attr     map[string]string
	Children []*node
	Text     string
}

func (n *node) attr(k string) string { return n.Attr[k] }

func (n *node) all(name string) []*node {
	var out []*node
	for _, c := range n.Children {
		if c.Name == name {
			out = append(out, c)
		}
	}
	return out
}

func (n *node) first(name string) *node {
	for _, c := range n.Children {
		if c.Name == name {
			return c
		}
	}
	return nil
}

// walk visits n and all elements below it.
func (n *node) walk(f func(*node)) {
	f(n)
	for _, c := range n.Children {
		c.walk(f)
	}
}

// MaxFile is the largest BPMN file the import reads.
const MaxFile = 8 << 20

func parseXML(data []byte) (*node, error) {
	if len(data) > MaxFile {
		return nil, fmt.Errorf("the file is larger than %d MB", MaxFile>>20)
	}
	d := xml.NewDecoder(bytes.NewReader(data))
	d.Strict = false
	var root *node
	var stack []*node
	for {
		tok, err := d.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("not readable as XML: %v", err)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			n := &node{Name: t.Name.Local, Attr: map[string]string{}}
			for _, a := range t.Attr {
				n.Attr[a.Name.Local] = a.Value
			}
			if len(stack) > 0 {
				p := stack[len(stack)-1]
				p.Children = append(p.Children, n)
			} else if root == nil {
				root = n
			}
			if len(stack) > 200 {
				return nil, errors.New("the XML is nested too deeply")
			}
			stack = append(stack, n)
		case xml.EndElement:
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
		case xml.CharData:
			if len(stack) > 0 {
				stack[len(stack)-1].Text += string(t)
			}
		}
	}
	if root == nil {
		return nil, errors.New("the file is empty")
	}
	return root, nil
}

// Model is what a BPMN file describes.
type Model struct {
	Processes []*Process
	// Pools without a process of their own (black boxes): partners or
	// external systems.
	Partners []Partner
	Messages []Flow
	// Shapes and Edges are the diagram's positions by element id.
	Shapes map[string]Box
	Edges  map[string][]Pt
}

// Process is one process (a pool).
type Process struct {
	ID, Name, Doc string
	Lanes         []Lane
	Nodes         []*FlowNode
	Flows         []Flow
	Stores        []Store
	// Parent is the subprocess this process is part of ("" for top-level).
	Parent string
}

// Lane is a role (a lane of a pool).
type Lane struct {
	ID, Name string
	Nodes    []string
}

// FlowNode is a step: task, event, gateway, subprocess or call activity.
type FlowNode struct {
	ID, Name, Kind, Doc string
	// Lane is the lane's id ("" outside lanes).
	Lane string
	// Calls is the process a call activity calls (its id).
	Calls string
	// Event is the trigger of an event (message, timer, error, signal …).
	Event string
	// Stores are data stores the step reads or writes (their ids).
	Stores []string
}

// Flow is a sequence or message flow.
type Flow struct {
	ID, Name, From, To, Condition string
}

// Store is a data store (a system the process uses).
type Store struct {
	ID, Name string
}

// Partner is a pool without a process.
type Partner struct {
	ID, Name string
}

// Box is a shape's position.
type Box struct{ X, Y, W, H float64 }

// Pt is a point.
type Pt struct{ X, Y float64 }

// step kinds by element name.
var stepKinds = map[string]string{
	"task": "task", "userTask": "user_task", "serviceTask": "service_task", "manualTask": "manual_task",
	"scriptTask": "script_task", "sendTask": "send_task", "receiveTask": "receive_task", "businessRuleTask": "business_rule_task",
	"callActivity": "call_activity", "subProcess": "subprocess", "adHocSubProcess": "subprocess", "transaction": "subprocess",
	"startEvent": "start_event", "endEvent": "end_event", "intermediateCatchEvent": "intermediate_event",
	"intermediateThrowEvent": "intermediate_event", "boundaryEvent": "boundary_event",
	"exclusiveGateway": "exclusive_gateway", "parallelGateway": "parallel_gateway", "inclusiveGateway": "inclusive_gateway",
	"eventBasedGateway": "event_gateway", "complexGateway": "complex_gateway",
}

// IsEvent tells whether a step kind is an event.
func IsEvent(kind string) bool { return strings.HasSuffix(kind, "_event") }

// IsGateway tells whether a step kind is a gateway.
func IsGateway(kind string) bool { return strings.HasSuffix(kind, "_gateway") }

// Parse reads a BPMN 2.0 file.
func Parse(data []byte) (*Model, error) {
	root, err := parseXML(data)
	if err != nil {
		return nil, err
	}
	if root.Name != "definitions" {
		return nil, fmt.Errorf("not a BPMN 2.0 file: the root element is <%s>, expected <definitions>", root.Name)
	}
	m := &Model{Shapes: map[string]Box{}, Edges: map[string][]Pt{}}
	poolName := map[string]string{} // process id -> participant name
	pooled := map[string]bool{}
	for _, col := range root.all("collaboration") {
		for _, p := range col.all("participant") {
			if ref := p.attr("processRef"); ref != "" {
				poolName[ref] = p.attr("name")
				pooled[ref] = true
			} else {
				m.Partners = append(m.Partners, Partner{ID: p.attr("id"), Name: clean(p.attr("name"))})
			}
		}
		for _, f := range col.all("messageFlow") {
			m.Messages = append(m.Messages, Flow{ID: f.attr("id"), Name: clean(f.attr("name")), From: f.attr("sourceRef"), To: f.attr("targetRef")})
		}
	}
	for _, p := range root.all("process") {
		name := clean(p.attr("name"))
		if name == "" {
			name = clean(poolName[p.attr("id")])
		}
		m.readProcess(p, p.attr("id"), name, "")
	}
	if len(m.Processes) == 0 {
		return nil, errors.New("the file has no process")
	}
	root.walk(func(n *node) {
		switch n.Name {
		case "BPMNShape":
			if b := n.first("Bounds"); b != nil {
				m.Shapes[n.attr("bpmnElement")] = Box{num(b.attr("x")), num(b.attr("y")), num(b.attr("width")), num(b.attr("height"))}
			}
		case "BPMNEdge":
			var pts []Pt
			for _, w := range n.all("waypoint") {
				pts = append(pts, Pt{num(w.attr("x")), num(w.attr("y"))})
			}
			if len(pts) >= 2 {
				m.Edges[n.attr("bpmnElement")] = pts
			}
		}
	})
	return m, nil
}

// readProcess reads a process or an embedded subprocess (as a process of
// its own, part of its parent).
func (m *Model) readProcess(p *node, id, name, parent string) {
	if name == "" {
		name = id
	}
	pr := &Process{ID: id, Name: name, Doc: docOf(p), Parent: parent}
	m.Processes = append(m.Processes, pr)
	laneOf := map[string]string{}
	for _, ls := range p.all("laneSet") {
		readLanes(ls, pr, laneOf)
	}
	stores := map[string]bool{}
	for _, c := range p.Children {
		switch {
		case c.Name == "sequenceFlow":
			f := Flow{ID: c.attr("id"), Name: clean(c.attr("name")), From: c.attr("sourceRef"), To: c.attr("targetRef")}
			if ce := c.first("conditionExpression"); ce != nil {
				f.Condition = clean(ce.Text)
			}
			pr.Flows = append(pr.Flows, f)
		case c.Name == "dataStoreReference" || c.Name == "dataStore":
			if !stores[c.attr("id")] {
				stores[c.attr("id")] = true
				pr.Stores = append(pr.Stores, Store{ID: c.attr("id"), Name: clean(c.attr("name"))})
			}
		case stepKinds[c.Name] != "":
			fn := &FlowNode{ID: c.attr("id"), Name: clean(c.attr("name")), Kind: stepKinds[c.Name], Doc: docOf(c), Lane: laneOf[c.attr("id")], Calls: c.attr("calledElement")}
			for _, ch := range c.Children {
				if strings.HasSuffix(ch.Name, "EventDefinition") {
					fn.Event = strings.TrimSuffix(ch.Name, "EventDefinition")
				}
				if ch.Name == "dataInputAssociation" || ch.Name == "dataOutputAssociation" {
					for _, r := range append(ch.all("sourceRef"), ch.all("targetRef")...) {
						if t := strings.TrimSpace(r.Text); t != "" {
							fn.Stores = append(fn.Stores, t)
						}
					}
				}
			}
			pr.Nodes = append(pr.Nodes, fn)
			if fn.Kind == "subprocess" {
				// Its steps form a process of their own, part of this one.
				fn.Calls = fn.ID
				m.readProcess(c, fn.ID, fn.Name, id)
			}
		}
	}
}

func readLanes(ls *node, pr *Process, laneOf map[string]string) {
	for _, l := range ls.all("lane") {
		ln := Lane{ID: l.attr("id"), Name: clean(l.attr("name"))}
		for _, r := range l.all("flowNodeRef") {
			ref := strings.TrimSpace(r.Text)
			ln.Nodes = append(ln.Nodes, ref)
			laneOf[ref] = ln.ID
		}
		pr.Lanes = append(pr.Lanes, ln)
		// Lanes inside lanes: the innermost one is the role.
		if cs := l.first("childLaneSet"); cs != nil {
			readLanes(cs, pr, laneOf)
		}
	}
}

func docOf(n *node) string {
	var parts []string
	for _, d := range n.all("documentation") {
		if t := strings.TrimSpace(d.Text); t != "" {
			parts = append(parts, t)
		}
	}
	return strings.Join(parts, "\n\n")
}

// clean turns line breaks in names (common in diagrams) into spaces.
func clean(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

func num(s string) float64 {
	f, _ := strconv.ParseFloat(strings.TrimSpace(s), 64)
	return f
}

// Order returns a process's steps in flow order: from the start events
// along the sequence flows (breadth first), then the steps nothing reaches.
func (p *Process) Order() []*FlowNode {
	byID := map[string]*FlowNode{}
	for _, n := range p.Nodes {
		byID[n.ID] = n
	}
	next := map[string][]string{}
	for _, f := range p.Flows {
		next[f.From] = append(next[f.From], f.To)
	}
	var out []*FlowNode
	seen := map[string]bool{}
	var queue []string
	for _, n := range p.Nodes {
		if n.Kind == "start_event" {
			queue = append(queue, n.ID)
		}
	}
	for len(queue) > 0 || len(out) < len(p.Nodes) {
		if len(queue) == 0 {
			for _, n := range p.Nodes {
				if !seen[n.ID] {
					queue = append(queue, n.ID)
					break
				}
			}
		}
		id := queue[0]
		queue = queue[1:]
		if seen[id] || byID[id] == nil {
			continue
		}
		seen[id] = true
		out = append(out, byID[id])
		queue = append(queue, next[id]...)
	}
	return out
}

// Levels gives each step its column for a left-to-right layout: the
// longest path from a start (loops are cut at steps already placed).
func (p *Process) Levels() map[string]int {
	next := map[string][]string{}
	for _, f := range p.Flows {
		next[f.From] = append(next[f.From], f.To)
	}
	level := map[string]int{}
	order := p.Order()
	pos := map[string]int{}
	for i, n := range order {
		pos[n.ID] = i
	}
	for _, n := range order {
		if _, ok := level[n.ID]; !ok {
			level[n.ID] = 0
		}
		for _, to := range next[n.ID] {
			if pos[to] > pos[n.ID] && level[to] < level[n.ID]+1 {
				level[to] = level[n.ID] + 1
			}
		}
	}
	return level
}

// sortedKeys returns a map's keys in order (stable output for tests).
func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
