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
