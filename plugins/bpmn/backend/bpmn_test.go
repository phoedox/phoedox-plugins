package main

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/phoedox/phoedox-sdk/go/pdk"
)

func read(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestParse(t *testing.T) {
	m, err := Parse(read(t, "order.bpmn"))
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Processes) != 1 || m.Processes[0].Name != "Purchase order" || len(m.Processes[0].Lanes) != 2 || len(m.Processes[0].Nodes) != 6 {
		t.Fatalf("model: %+v", m.Processes[0])
	}
	var names []string
	for _, n := range m.Processes[0].Order() {
		names = append(names, n.Name)
	}
	if got := strings.Join(names, "|"); got != "Need arises|Fill in order form|Over 5000 €?|Approve order|Send order|Ordered" {
		t.Fatalf("order: %s", got)
	}
	if len(m.Partners) != 1 || m.Partners[0].Name != "Supplier" || len(m.Messages) != 1 {
		t.Fatalf("pools: %+v %+v", m.Partners, m.Messages)
	}
	if b := m.Shapes["Task_Fill"]; b.X != 270 || b.W != 100 || len(m.Edges["F2"]) != 3 {
		t.Fatalf("diagram: %+v", b)
	}
	if _, err := Parse([]byte("<html/>")); err == nil || !strings.Contains(err.Error(), "definitions") {
		t.Fatalf("not BPMN: %v", err)
	}
	if _, err := Parse([]byte("<definitions/>")); err == nil {
		t.Fatal("no process")
	}
	if _, err := Parse([]byte("<definitions><process")); err == nil {
		t.Fatal("broken XML")
	}
}

func TestPlan(t *testing.T) {
	m, _ := Parse(read(t, "order.bpmn"))
	p := BuildPlan(m, "order.bpmn")
	c := p.Counts()
	if c != (Counts{Processes: 1, Steps: 6, Roles: 2, Systems: 2, Flows: 6, Boards: 1}) {
		t.Fatalf("counts: %+v", c)
	}
	slugs := map[string]Entry{}
	for _, e := range p.Entries {
		slugs[e.Slug] = e
	}
	fill, ok := slugs["purchase-order-fill-in-order-form"]
	if !ok || fill.Kind != KindStep || fill.Attrs["step_type"] != "user_task" || fill.Attrs["order"] != 2 || fill.Attrs["description"] != "Article, amount, cost centre." {
		t.Fatalf("step: %+v (%v)", fill, keys(slugs))
	}
	has := func(from, rel, to string) bool {
		for _, l := range p.Links {
			if l.From == from && l.Rel == rel && l.To == to {
				return true
			}
		}
		return false
	}
	for _, l := range [][3]string{
		{"purchase-order-fill-in-order-form", RelStepOf, "purchase-order"},
		{"purchase-order-fill-in-order-form", RelPerformedBy, "requester"},
		{"purchase-order-send-order", RelUses, "sap-erp"},
		{"purchase-order-over-5000", RelFlowsTo, "purchase-order-approve-order"},
		{"purchase-order-send-order", RelMessage, "supplier"},
	} {
		if !has(l[0], l[1], l[2]) {
			t.Errorf("missing link %v", l)
		}
	}
	for _, l := range p.Links {
		if l.Rel == RelFlowsTo && l.To == "purchase-order-approve-order" && (l.Attrs["label"] != "yes" || l.Attrs["condition"] != "${amount > 5000}") {
			t.Errorf("flow attrs: %+v", l.Attrs)
		}
	}
	// The same file again gives the same slugs (a second import updates).
	if q := BuildPlan(m, "order.bpmn"); q.Entries[3].Slug != p.Entries[3].Slug {
		t.Fatal("slugs must be stable")
	}
	ops := p.Ops()
	if len(ops.Ops) != len(p.Entries)+len(p.Links) || ops.Ops[0].Name != "Purchase order" {
		t.Fatalf("ops: %d", len(ops.Ops))
	}
}

func keys(m map[string]Entry) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	return out
}

func boardElements(t *testing.T, b Board) []map[string]any {
	t.Helper()
	raw, _ := json.Marshal(b.Content)
	var wb struct {
		Elements []map[string]any `json:"elements"`
	}
	if err := json.Unmarshal(raw, &wb); err != nil {
		t.Fatal(err)
	}
	return wb.Elements
}

func TestBoardFromDiagram(t *testing.T) {
	m, _ := Parse(read(t, "order.bpmn"))
	p := BuildPlan(m, "")
	els := boardElements(t, p.Boards[0])
	by := map[string]int{}
	ids := map[string]bool{}
	for _, e := range els {
		by[e["type"].(string)]++
		id := e["id"].(string)
		if ids[id] || len(id) > 40 {
			t.Fatalf("bad id %q", id)
		}
		ids[id] = true
	}
	// 2 lanes, 3 tasks + 1 store, 2 events, 1 gateway, 3 labels, 6 flows.
	if by["frame"] != 2 || by["rect"] != 4 || by["ellipse"] != 2 || by["diamond"] != 1 || by["text"] != 3 || by["arrow"] != 6 {
		t.Fatalf("elements: %v", by)
	}
	for _, e := range els {
		if e["text"] == "Fill in order form" {
			if e["x"].(float64) != 270 || e["entity"] != "purchase-order-fill-in-order-form" || e["frame"] == nil {
				t.Fatalf("task: %v", e)
			}
		}
		if e["type"] == "arrow" && e["text"] == "yes" {
			if pts := e["points"].([]any); len(pts) != 2 {
				t.Fatalf("waypoints: %v", e)
			}
		}
	}
}

func TestBoardWithoutDiagram(t *testing.T) {
	m, err := Parse(read(t, "urlaub.bpmn"))
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Processes) != 2 || m.Processes[1].Parent != "urlaub" || m.Processes[1].Name != "Vertretung klären" {
		t.Fatalf("subprocess: %+v", m.Processes)
	}
	p := BuildPlan(m, "")
	if len(p.Boards) != 1 {
		t.Fatalf("one board per top-level process: %d", len(p.Boards))
	}
	slugs := map[string]bool{}
	for _, e := range p.Entries {
		slugs[e.Slug] = true
	}
	for _, s := range []string{"urlaubsantrag", "urlaubsantrag-antrag-pruefen", "fuehrungskraft", "vertretung-klaeren", "vertretung-klaeren-vertretung-fragen"} {
		if !slugs[s] {
			t.Errorf("slug %s missing (%v)", s, slugs)
		}
	}
	els := boardElements(t, p.Boards[0])
	x := map[string]float64{}
	for _, e := range els {
		if s, ok := e["text"].(string); ok && e["x"] != nil {
			x[s] = e["x"].(float64)
		}
	}
	// Left to right by flow; the loop back ("nein") does not move steps.
	if !(x["Antrag stellen"] < x["Antrag prüfen"] && x["Antrag prüfen"] < x["Vertretung klären"]) {
		t.Fatalf("layout: %v", x)
	}
}

type fakeHost struct {
	ops   int
	saves []pdk.DocSave
	kv    map[string]any
	sub   pdk.Subgraph
}

func (f *fakeHost) Apply(o *pdk.GraphOps) (pdk.ApplyResult, error) {
	f.ops += len(o.Ops)
	return pdk.ApplyResult{Applied: len(o.Ops)}, nil
}
func (f *fakeHost) Subgraph(...string) (pdk.Subgraph, error) { return f.sub, nil }
func (f *fakeHost) SaveDoc(d pdk.DocSave) (pdk.DocResult, error) {
	f.saves = append(f.saves, d)
	return pdk.DocResult{Applied: true, Document: &pdk.Doc{ID: "DOC1", Slug: "purchase-order", Type: "whiteboard"}}, nil
}
func (f *fakeHost) KVGet(k string, out any) (bool, error) {
	v, ok := f.kv[k]
	if ok {
		*(out.(*string)) = v.(string)
	}
	return ok, nil
}
func (f *fakeHost) KVSet(k string, v any) error { f.kv[k] = v; return nil }

func TestImport(t *testing.T) {
	h := &fakeHost{kv: map[string]any{}}
	args, _ := json.Marshal(map[string]any{"content": string(read(t, "order.bpmn")), "filename": "order.bpmn", "dry_run": true})
	res, err := RunTool(h, pdk.ToolCall{Name: "bpmn.import", Args: args})
	if err != nil || h.ops != 0 || len(h.saves) != 0 || res.(ImportResult).Steps != 6 {
		t.Fatalf("dry run: %v %+v", err, res)
	}
	args, _ = json.Marshal(map[string]any{"bpmn": string(read(t, "order.bpmn")), "filename": "order.bpmn"})
	res, err = RunTool(h, pdk.ToolCall{Name: "bpmn.import", Args: args})
	r := res.(ImportResult)
	if err != nil || h.ops == 0 || len(h.saves) != 1 || h.saves[0].Type != "whiteboard" || h.saves[0].Category != "Processes" || r.Boards[0].Status != "created" || h.kv["board:purchase-order"] != "DOC1" {
		t.Fatalf("import: %v %+v %+v", err, r, h.saves)
	}
	// A second import updates the same board.
	res, _ = RunTool(h, pdk.ToolCall{Name: "bpmn.import", Args: args})
	if len(h.saves) != 2 || h.saves[1].Ref != "DOC1" || res.(ImportResult).Boards[0].Status != "updated" {
		t.Fatalf("second import: %+v", h.saves)
	}
	if _, err := RunTool(h, pdk.ToolCall{Name: "bpmn.import", Args: json.RawMessage(`{}`)}); err == nil {
		t.Fatal("empty import")
	}
}

func TestOutline(t *testing.T) {
	m, _ := Parse(read(t, "order.bpmn"))
	p := BuildPlan(m, "")
	// A subgraph as Phoedox returns it (ids = slugs here).
	var g pdk.Subgraph
	for _, e := range p.Entries {
		attrs := map[string]any{}
		for k, v := range e.Attrs {
			if n, ok := v.(int); ok {
				v = float64(n)
			}
			attrs[k] = v
		}
		g.Entities = append(g.Entities, pdk.Entity{ID: e.Slug, Kind: e.Kind, Slug: e.Slug, Name: e.Name, Attrs: attrs})
	}
	for _, l := range p.Links {
		g.Edges = append(g.Edges, pdk.Edge{From: l.From, Rel: l.Rel, To: l.To, Attrs: l.Attrs})
	}
	list, _ := Outline(g, "")
	if !strings.Contains(list, "@purchase-order Purchase order") {
		t.Fatalf("list: %s", list)
	}
	out, err := Outline(g, "@purchase-order")
	if err != nil || !strings.Contains(out, "2. @purchase-order-fill-in-order-form **Fill in order form** (user task) – role: Requester") ||
		!strings.Contains(out, "@purchase-order-approve-order [yes]") || !strings.Contains(out, "systems: @sap-erp") {
		t.Fatalf("outline: %v\n%s", err, out)
	}
	if _, err := Outline(g, "nope"); err == nil {
		t.Fatal("unknown process")
	}
}
