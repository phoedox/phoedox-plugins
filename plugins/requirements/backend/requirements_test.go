package main

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/phoedox/phoedox-sdk/go/pdk"
)

func xlsx(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	add := func(name, body string) {
		f, _ := w.Create(name)
		_, _ = f.Write([]byte(body))
	}
	add("xl/workbook.xml", `<workbook xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><sheets><sheet name="Info" r:id="rId1"/><sheet name="Anforderungen" r:id="rId2"/></sheets></workbook>`)
	add("xl/_rels/workbook.xml.rels", `<Relationships><Relationship Id="rId1" Target="worksheets/sheet1.xml"/><Relationship Id="rId2" Target="worksheets/sheet2.xml"/></Relationships>`)
	add("xl/sharedStrings.xml", `<sst><si><t>Nr.</t></si><si><t>Anforderung</t></si><si><t>Verbindlichkeit</t></si><si><t>Kapitel</t></si><si><r><t>Zugriffe werden </t></r><r><t>protokolliert.</t></r></si><si><t>MUSS</t></si><si><t>Passwörter laufen nach 90 Tagen ab.</t></si><si><t>SOLL</t></si></sst>`)
	add("xl/worksheets/sheet1.xml", `<worksheet><sheetData><row r="1"><c r="A1" t="inlineStr"><is><t>Readme</t></is></c></row></sheetData></worksheet>`)
	add("xl/worksheets/sheet2.xml", `<worksheet><sheetData>
		<row r="1"><c r="A1" t="s"><v>0</v></c><c r="B1" t="s"><v>1</v></c><c r="C1" t="s"><v>2</v></c><c r="D1" t="s"><v>3</v></c></row>
		<row r="2"><c r="A2"><v>1</v></c><c r="B2" t="s"><v>4</v></c><c r="C2" t="s"><v>5</v></c><c r="D2" t="inlineStr"><is><t>4.1</t></is></c></row>
		<row r="3"><c r="A3"><v>2</v></c><c r="B3" t="s"><v>6</v></c><c r="D3" t="inlineStr"><is><t>4.2</t></is></c><c r="C3" t="s"><v>7</v></c></row>
	</sheetData></worksheet>`)
	_ = w.Close()
	return buf.Bytes()
}

func TestTables(t *testing.T) {
	csvData := []byte("\xef\xbb\xbfID;Titel;Beschreibung;Priorität;Quelle\nREQ-1;Login;Nutzer melden sich mit zwei Faktoren an.;Muss;ISMS-Richtlinie\nREQ-2;Logs;Logs 1 Jahr aufbewahren;Soll;ISMS-Richtlinie\n;;;;\n")
	tab, err := ReadTable(csvData, "")
	if err != nil {
		t.Fatal(err)
	}
	cols, err := DetectColumns(tab.Header, nil)
	if err != nil || len(tab.Rows) != 2 {
		t.Fatalf("csv: %v %+v", err, tab)
	}
	reqs := FromTable(tab, cols, "fallback")
	if len(reqs) != 2 || reqs[0].Number != "REQ-1" || reqs[0].Level != "must" || reqs[1].Level != "should" || reqs[0].Source != "ISMS-Richtlinie" {
		t.Fatalf("csv reqs: %+v", reqs)
	}
	tab, err = ReadTable(xlsx(t), "Anforderungen")
	if err != nil {
		t.Fatal(err)
	}
	cols, err = DetectColumns(tab.Header, nil)
	if err != nil {
		t.Fatal(err)
	}
	reqs = FromTable(tab, cols, "IT-Grundschutz")
	if len(reqs) != 2 || reqs[0].Text != "Zugriffe werden protokolliert." || reqs[0].Level != "must" || reqs[1].Location != "4.2" || reqs[1].Level != "should" ||
		reqs[0].Title != "Zugriffe werden protokolliert" || reqs[0].Source != "IT-Grundschutz" {
		t.Fatalf("xlsx reqs: %+v", reqs)
	}
	if _, err := ReadTable(xlsx(t), "Nope"); err == nil || !strings.Contains(err.Error(), "Anforderungen") {
		t.Fatalf("unknown sheet: %v", err)
	}
	// Columns by name or letter; unknown headers need them.
	tab, _ = ReadTable([]byte("A,B,C\nx,Do it,must\n"), "")
	if _, err := DetectColumns(tab.Header, nil); err == nil {
		t.Fatal("no text column")
	}
	cols, err = DetectColumns(tab.Header, map[string]string{"text": "B", "level": "c"})
	if err != nil || FromTable(tab, cols, "S")[0].Level != "must" {
		t.Fatalf("explicit: %v", err)
	}
}

const regulation = `Verordnung über sichere Konten

§ 1 Anwendungsbereich
Diese Verordnung gilt für alle Konten.

§ 2 Anmeldung
(1) Jedes Konto muss mit zwei Faktoren geschützt sein.
(2) Passwörter sollen mindestens 12 Zeichen haben.
(3) Der Betreiber hat fehlgeschlagene Anmeldungen zu protokollieren.

§ 3 Begriffe
Ein Konto ist ein Zugang.`

func TestHeuristic(t *testing.T) {
	reqs := Heuristic(regulation, nil, "KontoVO")
	if len(reqs) != 3 {
		t.Fatalf("clauses: %+v", reqs)
	}
	if reqs[0].Number != "§ 2 (1)" || reqs[0].Level != "must" || reqs[1].Level != "should" || reqs[2].Level != "must" {
		t.Fatalf("levels: %+v", reqs)
	}
	reqs = Heuristic("", []string{"Intro", "4.2.1 The system shall log every access.\n4.2.2 Definitions only."}, "Spec")
	if len(reqs) != 1 || reqs[0].Location != "4.2.1, p. 2" {
		t.Fatalf("pages: %+v", reqs)
	}
}

type fakeHost struct {
	sub      pdk.Subgraph
	saves    []pdk.DocSave
	ops      []pdk.GraphOp
	asks     int
	noAI     bool
	kv       map[string]json.RawMessage
	answered string
}

func (f *fakeHost) Apply(o *pdk.GraphOps) (pdk.ApplyResult, error) {
	f.ops = append(f.ops, o.Ops...)
	return pdk.ApplyResult{Applied: len(o.Ops)}, nil
}
func (f *fakeHost) Extract(data []byte, name string) (pdk.TextResult, error) {
	if bytes.HasPrefix(data, []byte("%PDF")) {
		return pdk.TextResult{Format: "pdf", Text: regulation, Pages: []string{regulation}}, nil
	}
	return pdk.TextResult{Format: "text", Text: string(data)}, nil
}
func (f *fakeHost) Ask(system, prompt string, max int) (string, error) {
	if f.noAI {
		return "", errors.New("the project has no AI for background jobs")
	}
	f.asks++
	if strings.Contains(system, "match process steps") {
		return `[{"step":"order-check","requirement":"kontovo-2-1","reason":"checks two factors","confidence":"high"},{"step":"nope","requirement":"kontovo-2-1"},{"step":"order-send","requirement":"kontovo-2-2"}]`, nil
	}
	if !strings.Contains(system, "JSON list") || !strings.Contains(prompt, "[Page 1]") {
		return "", errors.New("unexpected prompt")
	}
	return "```json\n" + f.answered + "\n```", nil
}
func (f *fakeHost) KVGet(k string, out any) (bool, error) {
	v, ok := f.kv[k]
	if ok {
		return true, json.Unmarshal(v, out)
	}
	return false, nil
}
func (f *fakeHost) Subgraph(...string) (pdk.Subgraph, error) { return f.sub, nil }
func (f *fakeHost) SaveDoc(d pdk.DocSave) (pdk.DocResult, error) {
	f.saves = append(f.saves, d)
	return pdk.DocResult{Applied: true, Document: &pdk.Doc{ID: "P1", Slug: "coverage-kontovo"}}, nil
}
func (f *fakeHost) KVSet(k string, v any) error {
	f.kv[k], _ = json.Marshal(v)
	return nil
}

func call(t *testing.T, h Host, name string, args map[string]any) Result {
	t.Helper()
	raw, _ := json.Marshal(args)
	res, err := RunTool(h, pdk.ToolCall{Name: name, Args: raw})
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return res.(Result)
}

func TestImportDocument(t *testing.T) {
	h := &fakeHost{kv: map[string]json.RawMessage{}, answered: `[{"number":"§ 2 Abs. 1","title":"Zwei Faktoren","text":"Jedes Konto muss mit zwei Faktoren geschützt sein.","level":"muss","location":"§ 2 Abs. 1, p. 1"},
		{"number":"§ 2 Abs. 2","title":"Passwortlänge","text":"Passwörter sollen mindestens 12 Zeichen haben.","level":"should"}]`}
	pdf := base64.StdEncoding.EncodeToString([]byte("%PDF-1.7 ..."))
	r := call(t, h, "requirements.import_document", map[string]any{"content_base64": pdf, "filename": "KontoVO.pdf", "dry_run": true})
	if r.Method != "ai" || r.Requirements != 2 || r.Must != 1 || len(h.ops) != 0 || h.asks != 1 {
		t.Fatalf("preview: %+v (asks %d)", r, h.asks)
	}
	// The import after the preview uses the AI's answer again.
	r = call(t, h, "requirements.import_document", map[string]any{"content_base64": pdf, "filename": "KontoVO.pdf"})
	if h.asks != 1 || r.Applied == 0 {
		t.Fatalf("import: %+v asks %d", r, h.asks)
	}
	var kinds []string
	for _, o := range h.ops {
		if o.Op == "upsert" {
			kinds = append(kinds, o.Kind+":"+o.ID)
		}
	}
	if got := strings.Join(kinds, " "); got != "regulation:kontovo requirement:kontovo-2-abs-1 requirement:kontovo-2-abs-2" {
		t.Fatalf("entries: %s", got)
	}
	// Without AI: read by rules.
	h2 := &fakeHost{kv: map[string]json.RawMessage{}, noAI: true}
	r = call(t, h2, "requirements.import_document", map[string]any{"content": regulation, "filename": "konto.txt", "dry_run": true})
	if r.Method != "rules" || r.Requirements != 3 || r.Hint == "" {
		t.Fatalf("rules: %+v", r)
	}
}

func TestImportTableAndAdd(t *testing.T) {
	h := &fakeHost{kv: map[string]json.RawMessage{}}
	r := call(t, h, "requirements.import_table", map[string]any{"content_base64": base64.StdEncoding.EncodeToString(xlsx(t)), "filename": "grundschutz_2026.xlsx", "sheet": "Anforderungen"})
	if r.Requirements != 2 || len(r.Columns) != 4 || r.Applied == 0 || h.ops[0].Name != "grundschutz 2026" {
		t.Fatalf("table: %+v %+v", r, h.ops[0])
	}
	r = call(t, h, "requirements.add", map[string]any{"source": "DSGVO", "requirements": []map[string]any{{"number": "Art. 32 (1) b", "text": "Vertraulichkeit … sicherstellen", "level": "must"}, {"text": ""}}})
	if r.Requirements != 1 || r.Must != 1 {
		t.Fatalf("add: %+v", r)
	}
	if _, err := RunTool(h, pdk.ToolCall{Name: "requirements.import_table", Args: json.RawMessage(`{}`)}); err == nil {
		t.Fatal("empty")
	}
}

func TestSlugs(t *testing.T) {
	ops := Plan([]Requirement{{Number: "4.1", Title: "A", Source: "Verordnung über Medizinprodukte 2017/745"}, {Number: "4.1", Title: "B", Source: "Verordnung über Medizinprodukte 2017/745"}})
	if ops.Ops[0].ID != "verordnung-ueber-medizinprodukte-2017-745" || ops.Ops[1].ID != "vuem-2017-745-4-1" || ops.Ops[3].ID != "vuem-2017-745-4-1-2" {
		t.Fatalf("slugs: %s %s %s", ops.Ops[0].ID, ops.Ops[1].ID, ops.Ops[3].ID)
	}
}

// A small graph: regulation KontoVO with two requirements; a process with
// three steps, one of which satisfies § 2 (1).
func coverageGraph() pdk.Subgraph {
	e := func(id, kind, name string, attrs map[string]any) pdk.Entity {
		return pdk.Entity{ID: id, Kind: kind, Slug: id, Name: name, Attrs: attrs}
	}
	return pdk.Subgraph{
		Entities: []pdk.Entity{
			e("kontovo", KindRegulation, "KontoVO", nil),
			e("kontovo-2-1", KindRequirement, "§ 2 (1) Zwei Faktoren", map[string]any{"number": "§ 2 (1)", "level": "must", "text": "Jedes Konto muss mit zwei Faktoren geschützt sein."}),
			e("kontovo-2-2", KindRequirement, "§ 2 (2) Passwortlänge", map[string]any{"number": "§ 2 (2)", "level": "should", "text": "Passwörter sollen 12 Zeichen haben.", "status": "changed"}),
			e("order", "process", "Order", nil),
			e("order-check", "process_step", "Check sign-in", map[string]any{"step_type": "user_task"}),
			e("order-send", "process_step", "Send order", map[string]any{"step_type": "service_task"}),
			e("order-start", "process_step", "Start", map[string]any{"step_type": "start_event"}),
		},
		Edges: []pdk.Edge{
			{From: "kontovo-2-1", Rel: RelRequirementOf, To: "kontovo"}, {From: "kontovo-2-2", Rel: RelRequirementOf, To: "kontovo"},
			{From: "order-check", Rel: "step_of", To: "order"}, {From: "order-send", Rel: "step_of", To: "order"}, {From: "order-start", Rel: "step_of", To: "order"},
			{From: "order-check", Rel: RelSatisfies, To: "kontovo-2-1"},
		},
	}
}

func TestCoverage(t *testing.T) {
	g := coverageGraph()
	rep, err := Coverage(g, "@kontovo", "")
	if err != nil || len(rep.Requirements) != 2 || rep.Satisfied != 1 || rep.Open != 1 || rep.OpenMust != 0 || rep.Changed != 1 {
		t.Fatalf("regulation: %v %+v", err, rep)
	}
	if rep.Requirements[0].SatisfiedBy[0] != "order-check" {
		t.Fatalf("satisfied by: %+v", rep.Requirements[0])
	}
	rep, _ = Coverage(g, "order", "")
	if len(rep.Requirements) != 1 || len(rep.StepsWithout) != 1 || rep.StepsWithout[0] != "order-send" {
		t.Fatalf("process (events do not count): %+v", rep)
	}
	if rep, _ := Coverage(g, "", "must"); len(rep.Requirements) != 1 {
		t.Fatalf("level: %+v", rep)
	}
	if _, err := Coverage(g, "order-check", ""); err == nil {
		t.Fatal("a step is no scope")
	}
	full, _ := Coverage(g, "kontovo", "")
	md := full.Markdown("Coverage: KontoVO")
	if !strings.Contains(md, "**1 of 2 requirements satisfied**") || !strings.Contains(md, "| § 2 (1) | @kontovo-2-1 | must | @order-check | ✅ satisfied |") || !strings.Contains(md, "⚠️ changed") {
		t.Fatalf("markdown:\n%s", md)
	}
	if c := full.CSV(); !strings.Contains(c, "KontoVO,§ 2 (1),Zwei Faktoren,must,order-check,satisfied") {
		t.Fatalf("csv:\n%s", c)
	}
	if svg := full.SVG(720); !strings.Contains(svg, "1 of 2 satisfied (50 %)") || !strings.Contains(svg, "Check sign-in") {
		t.Fatalf("svg: %s", svg)
	}
	if !natLess("4.2", "4.10") || natLess("§ 10", "§ 2") {
		t.Fatal("natural order")
	}
}

func TestBlockReportSuggest(t *testing.T) {
	h := &fakeHost{kv: map[string]json.RawMessage{}, sub: coverageGraph()}
	r, err := RenderBlock(h, pdk.BlockRender{Kind: "coverage", Source: "@kontovo\nlevel: muss", Width: 600})
	if err != nil || !strings.Contains(r.SVG, "<svg") || len(r.Problems) != 0 {
		t.Fatalf("block: %v %+v", err, r.Problems)
	}
	if r, _ := RenderBlock(h, pdk.BlockRender{Source: "@nope"}); len(r.Problems) == 0 {
		t.Fatal("unknown scope")
	}
	raw, _ := json.Marshal(map[string]any{"scope": "kontovo"})
	out, err := RunTool(h, pdk.ToolCall{Name: "requirements.report", Args: raw})
	if err != nil || len(h.saves) != 1 || h.saves[0].Title != "Coverage: KontoVO" || h.saves[0].Category != "Requirements" || out.(map[string]any)["page"] != "coverage-kontovo" {
		t.Fatalf("report: %v %+v", err, out)
	}
	_, _ = RunTool(h, pdk.ToolCall{Name: "requirements.report", Args: raw})
	if h.saves[1].Ref != "P1" {
		t.Fatal("the report page is updated")
	}
	raw, _ = json.Marshal(map[string]any{"process": "order", "regulation": "kontovo", "apply": true})
	res, err := RunTool(h, pdk.ToolCall{Name: "requirements.suggest_links", Args: raw})
	sugs := res.(map[string]any)["suggestions"].([]Suggestion)
	// Existing links and unknown ids are dropped.
	if err != nil || len(sugs) != 1 || sugs[0].Step != "order-send" || len(h.ops) != 1 || h.ops[0].Rel != RelSatisfies {
		t.Fatalf("suggest: %v %+v %+v", err, sugs, h.ops)
	}
}

func TestChangedOnReimport(t *testing.T) {
	g := coverageGraph()
	ops := Plan([]Requirement{{Number: "§ 2 (1)", Title: "Zwei Faktoren", Text: "Jedes Konto muss mit drei Faktoren geschützt sein.", Source: "KontoVO"}})
	if n := markChanged(ops, g); n != 1 || ops.Ops[1].Attrs["status"] != "changed" || !strings.Contains(ops.Ops[1].Attrs["previous_text"].(string), "zwei") {
		t.Fatalf("changed: %d %+v", n, ops.Ops[1])
	}
}
