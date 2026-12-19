package main

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/phoedox/phoedox-sdk/go/pdk"
)

// fakeHost keeps a graph in memory and applies ops like Phoedox does
// (upserts merge attributes, links refer to slugs).
type fakeHost struct {
	ents    []pdk.Entity
	edges   []pdk.Edge
	opts    Options
	suggest bool
	// fetched: query word → answer body; fetches: URLs asked.
	fetched map[string]string
	fetches []string
}

func (h *fakeHost) Subgraph() (pdk.Subgraph, error) {
	return pdk.Subgraph{Entities: append([]pdk.Entity(nil), h.ents...), Edges: append([]pdk.Edge(nil), h.edges...)}, nil
}
func (h *fakeHost) Settings() Options { return h.opts }
func (h *fakeHost) Now() time.Time    { return time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC) }

// Fetch answers like OpenStreetMap's search: places named in fetched.
func (h *fakeHost) Fetch(r pdk.FetchRequest) (pdk.FetchResponse, error) {
	h.fetches = append(h.fetches, r.URL)
	for name, body := range h.fetched {
		if strings.Contains(r.URL, url.QueryEscape(name)) {
			return pdk.FetchResponse{Status: 200, Body: body}, nil
		}
	}
	return pdk.FetchResponse{Status: 200, Body: "[]"}, nil
}

func (h *fakeHost) find(slug string) *pdk.Entity {
	for i := range h.ents {
		if h.ents[i].Slug == slug {
			return &h.ents[i]
		}
	}
	return nil
}

func (h *fakeHost) Apply(ops *pdk.GraphOps) (pdk.ApplyResult, error) {
	r := pdk.ApplyResult{Refs: map[string]string{}}
	for _, o := range ops.Ops {
		switch o.Op {
		case "upsert":
			if h.suggest && h.find(o.ID) == nil {
				r.Suggestions++
				continue
			}
			if e := h.find(o.ID); e != nil {
				if e.Kind != o.Kind {
					return r, fmt.Errorf("%s is a %s", o.ID, e.Kind)
				}
				for k, v := range o.Attrs {
					e.Attrs[k] = v
				}
			} else {
				attrs := map[string]any{}
				for k, v := range o.Attrs {
					attrs[k] = v
				}
				name := o.Name
				if name == "" {
					name = o.ID
				}
				h.ents = append(h.ents, pdk.Entity{ID: "id-" + o.ID, Kind: o.Kind, Slug: o.ID, Name: name, Attrs: attrs})
			}
			r.Applied++
		case "link":
			from, to := h.find(o.From), h.find(o.To)
			if from == nil || to == nil {
				return r, fmt.Errorf("link %s -%s-> %s: unknown entry", o.From, o.Rel, o.To)
			}
			// Like the host: linking again replaces the edge's attributes.
			found := false
			for i := range h.edges {
				if e := &h.edges[i]; e.From == from.ID && e.Rel == o.Rel && e.To == to.ID {
					e.Attrs, found = o.Attrs, true
				}
			}
			if !found {
				h.edges = append(h.edges, pdk.Edge{ID: fmt.Sprint(len(h.edges)), From: from.ID, Rel: o.Rel, To: to.ID, Attrs: o.Attrs})
			}
			r.Applied++
		}
	}
	return r, nil
}

func call(t *testing.T, h *fakeHost, name string, args any) any {
	t.Helper()
	raw, _ := json.Marshal(args)
	out, err := RunTool(h, pdk.ToolCall{Name: name, Args: raw})
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return out
}

// family is three generations, written like an AI client would after
// reading a family book (Familienstammbuch).
const family = `{
  "sources": [{"ref": "fb", "title": "Familienstammbuch Müller", "source_type": "family_book", "repository": "Aunt Maria"}],
  "people": [
    {"ref": "anna", "given_names": "Anna Maria", "call_name": "Anna", "surname": "Müller", "birth_name": "Schmidt", "sex": "w",
     "birth": {"date": "12.03.1921", "place": {"name": "Kirchheim unter Teck", "district": "Landkreis Esslingen", "historical_district": "Oberamt Kirchheim"}},
     "baptism": {"date": "20.03.1921", "parish": {"name": "Ev. Kirchengemeinde Kirchheim", "denomination": "Protestant", "records": "Archion, Taufen 1650–1950", "place": {"name": "Kirchheim unter Teck", "district": "Landkreis Esslingen"}}},
     "death": {"date": "2003-11-02", "place": {"name": "Nürtingen", "district": "Landkreis Esslingen"}},
     "occupation": "seamstress", "sources": [{"source": "fb", "facts": "birth, baptism, marriage", "page": "3", "certainty": "certain"}]},
    {"ref": "karl", "given_names": "Karl", "surname": "Müller", "sex": "m", "birth": {"date": "um 1918"}, "death": {"date": "vor 1990"}},
    {"ref": "peter", "given_names": "Peter", "surname": "Müller", "sex": "m", "birth": {"date": "1950"}},
    {"ref": "eva", "given_names": "Eva", "surname": "Müller", "sex": "f", "birth": {"date": "1953-05"}},
    {"ref": "lena", "given_names": "Lena", "surname": "Müller", "sex": "f", "birth": {"date": "1985-07-01"}},
    {"ref": "georg", "given_names": "Georg", "surname": "Schmidt", "sex": "m", "birth": {"date": "1890"}, "death": {"date": "1944"}}
  ],
  "parents": [
    {"child": "peter", "parent": "anna"}, {"child": "peter", "parent": "karl"},
    {"child": "eva", "parent": "anna"}, {"child": "eva", "parent": "karl"},
    {"child": "lena", "parent": "peter"}, {"child": "anna", "parent": "georg"}
  ],
  "partners": [{"a": "anna", "b": "karl", "type": "marriage", "wedding_date": "1949-06-18", "wedding_place": {"name": "Kirchheim unter Teck", "district": "Landkreis Esslingen"}}]
}`

func setup(t *testing.T) *fakeHost {
	t.Helper()
	h := &fakeHost{}
	var in AddInput
	if err := json.Unmarshal([]byte(family), &in); err != nil {
		t.Fatal(err)
	}
	rep := call(t, h, "genealogy.add_family", in).(Report)
	if len(rep.Created) != 6+4 || len(rep.Problems) != 0 || rep.Links == 0 {
		t.Fatalf("add_family: %+v", rep)
	}
	return h
}

func TestDates(t *testing.T) {
	for in, want := range map[string]string{
		"12.03.1850": "1850-03-12", "1850-3-2": "1850-03-02", "03.1850": "1850-03", "um 1850": "about 1850", "ABT 1850": "about 1850",
		"vor 1900": "before 1900", "BEF 1900": "before 1900", "nach 1850": "after 1850", "zwischen 1850 und 1855": "between 1850 and 1855",
		"BET 1850 AND 1855": "between 1850 and 1855", "12 MAR 1850": "1850-03-12", "12. März 1850": "1850-03-12", "1850–1852": "between 1850 and 1852",
		"ca. 1700": "about 1700", "Ostern 1850": "Ostern 1850",
	} {
		if got := ParseDate(in).ISO(); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
	if s := ParseDate("1850-03-12").Format("de"); s != "12. März 1850" {
		t.Errorf("format de: %q", s)
	}
	if s := ParseDate("about 1850").Format("de"); s != "um 1850" {
		t.Errorf("format about: %q", s)
	}
	if s := ParseDate("between 1850 and 1855").GEDCOM(); s != "BET 1850 AND 1855" {
		t.Errorf("gedcom: %q", s)
	}
}

func TestAddFamilyAndTree(t *testing.T) {
	h := setup(t)
	f, _ := load(h)
	anna := f.Find("anna-maria-mueller-1921")
	if anna == nil || len(anna.Children) != 2 || len(anna.Partners) != 1 || len(anna.Parents) != 1 || len(anna.Parishes) != 1 {
		t.Fatalf("anna: %+v", anna)
	}
	if anna.DisplayName("de") != "Anna Maria Müller geb. Schmidt" || anna.PlaceOf(relBorn) == nil || anna.PlaceOf(relBorn).Place.Name != "Kirchheim unter Teck" {
		t.Fatalf("anna name/place: %q %+v", anna.DisplayName("de"), anna.PlaceOf(relBorn))
	}
	// One place for birth, parish and wedding.
	places := 0
	for _, e := range f.Entries {
		if e.Kind == kindPlace {
			places++
		}
	}
	if places != 2 {
		t.Fatalf("places: %d", places)
	}
	peter := f.Find("peter-mueller-1950")
	if sib := f.Siblings(peter); len(sib) != 1 || sib[0].Given() != "Eva" {
		t.Fatalf("siblings: %v", sib)
	}
	out := call(t, h, "genealogy.tree", map[string]any{"person": "@lena-mueller-1985", "generations": 4}).(string)
	for _, want := range []string{"Lena Müller", "father: Peter Müller", "mother: Anna Maria Müller (born Schmidt)", "father: Georg Schmidt (@georg-schmidt-1890, 1890–1944)"} {
		if !strings.Contains(out, want) {
			t.Errorf("tree lacks %q:\n%s", want, out)
		}
	}
	prof := call(t, h, "genealogy.person", map[string]any{"person": "anna-maria-mueller-1921"}).(string)
	for _, want := range []string{"Birth:** 12 March 1921 in Kirchheim unter Teck, Landkreis Esslingen", "Partner:** Karl Müller", "married 18 June 1949 in Kirchheim unter Teck", "Familienstammbuch Müller", "Parish:** Ev. Kirchengemeinde Kirchheim"} {
		if !strings.Contains(prof, want) {
			t.Errorf("profile lacks %q:\n%s", want, prof)
		}
	}

	// Again with more and differing facts: empty fields are filled, others kept.
	rep := call(t, h, "genealogy.add_family", AddInput{People: []PersonIn{{Slug: "karl-mueller-1918", Occupation: "carpenter", Birth: &EventIn{Date: "1917-02-03"}},
		{GivenNames: "Anna", Surname: "Müller", BirthName: "Schmidt", Birth: &EventIn{Date: "1921"}, Grave: "Waldfriedhof Nürtingen"}}}).(Report)
	if len(rep.Created) != 0 || len(rep.Updated) != 2 || len(rep.Kept) != 0 {
		t.Fatalf("update: %+v", rep)
	}
	if e := h.find("karl-mueller-1918"); e.Attrs["birth_date"] != "1917-02-03" || e.Attrs["occupation"] != "carpenter" {
		t.Fatalf("a more exact date replaces about 1918: %+v", e.Attrs)
	}
	rep = call(t, h, "genealogy.add_family", AddInput{People: []PersonIn{{Slug: "karl-mueller-1918", Birth: &EventIn{Date: "1930"}}}}).(Report)
	if len(rep.Kept) != 1 || !strings.Contains(rep.Kept[0], "birth_date stays “1917-02-03”") {
		t.Fatalf("contradiction kept: %+v", rep)
	}
	if e := h.find("anna-maria-mueller-1921"); e.Attrs["grave"] != "Waldfriedhof Nürtingen" {
		t.Fatalf("matched by name and year: %+v", e.Attrs)
	}
}

func TestGapsAndLiving(t *testing.T) {
	h := setup(t)
	f, _ := load(h)
	now := 2026
	if !f.Living(f.Find("lena-mueller-1985"), now, 110) || f.Living(f.Find("georg-schmidt-1890"), now, 110) || f.Living(f.Find("karl-mueller-1918"), now, 110) {
		t.Fatal("living")
	}
	// Peter (1950) has no death: living. Anna died.
	if !f.Living(f.Find("peter-mueller-1950"), now, 110) || f.Living(f.Find("anna-maria-mueller-1921"), now, 110) {
		t.Fatal("living 2")
	}
	res := call(t, h, "genealogy.gaps", map[string]any{"person": "lena-mueller-1985"}).(map[string]any)
	gaps := res["gaps"].([]Gap)
	text := fmt.Sprint(gaps)
	for _, want := range []string{"1 of 2 parents known", "birthplace", "no source for"} {
		if !strings.Contains(text, want) {
			t.Errorf("gaps lack %q: %s", want, text)
		}
	}
	// A child born before the mother was 13 is a conflict.
	call(t, h, "genealogy.add_family", AddInput{People: []PersonIn{{Ref: "x", GivenNames: "Fritz", Surname: "Müller", Birth: &EventIn{Date: "1925"}}}, Parents: []ParentIn{{Child: "x", Parent: "@anna-maria-mueller-1921"}}})
	f, _ = load(h)
	if c := conflicts(f, f.Find("fritz-mueller-1925")); len(c) != 1 || !strings.Contains(c[0], "was 4") {
		t.Fatalf("conflict: %v", c)
	}
}

func TestBlockAndPrivacy(t *testing.T) {
	h := setup(t)
	src := "@anna-maria-mueller-1921\nview: descendants\ngenerations: 3\ntitle: Annas Familie"
	r, _ := RenderBlock(h, pdk.BlockRender{Kind: "familytree", Source: src, Locale: "de"})
	if len(r.Problems) != 0 || !strings.Contains(r.SVG, "Lena Müller") || !strings.Contains(r.SVG, "Karl Müller") || !strings.Contains(r.SVG, "Annas Familie") {
		t.Fatalf("block: %+v", r)
	}
	if err := pdk.CheckSVG([]byte(r.SVG)); err != nil {
		t.Fatalf("svg: %v", err)
	}
	pub, _ := RenderBlock(h, pdk.BlockRender{Kind: "familytree", Source: src, Locale: "de", Public: true})
	if strings.Contains(pub.SVG, "Lena") || strings.Contains(pub.SVG, "1985") || !strings.Contains(pub.SVG, "Lebende Person") || !strings.Contains(pub.SVG, "Anna Maria") {
		t.Fatalf("public picture shows living people: %s", pub.SVG)
	}
	h.opts.LivingPublic = "omit"
	pub, _ = RenderBlock(h, pdk.BlockRender{Kind: "familytree", Source: src, Locale: "de", Public: true})
	if strings.Contains(pub.SVG, "Lebende Person") || strings.Contains(pub.SVG, "Peter") {
		t.Fatalf("omitted: %s", pub.SVG)
	}
	for _, bad := range []string{"", "view: sideways\n@x", "@x\ngenerations: 20", "@nobody"} {
		if r, _ := RenderBlock(h, pdk.BlockRender{Kind: "familytree", Source: bad}); len(r.Problems) == 0 {
			t.Errorf("%q: no problem", bad)
		}
	}
	// Boxes never overlap.
	ch := Layout(BuildFamily(must(h.Subgraph())), Spec{Root: "georg-schmidt-1890", View: "descendants", Generations: 4}, open(), "en")
	for i, a := range ch.Boxes {
		for _, b := range ch.Boxes[i+1:] {
			if a.Y == b.Y && a.X < b.X+b.W && b.X < a.X+a.W {
				t.Fatalf("overlap: %+v %+v", a, b)
			}
		}
	}
}

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

const ged = `0 HEAD
1 GEDC
2 VERS 5.5.1
1 CHAR UTF-8
0 @I1@ INDI
1 NAME Johann Georg /Weber/
2 GIVN Johann Georg
2 SURN Weber
1 SEX M
1 BIRT
2 DATE ABT 1820
2 PLAC Owen, Esslingen, Baden-Württemberg, Deutschland
1 OCCU Weber
1 DEAT
2 DATE 3 FEB 1880
1 FAMS @F1@
0 @I2@ INDI
1 NAME Katharina /Bauer/
1 SEX F
1 CHR
2 DATE 14 MAY 1825
2 PLAC Owen, Esslingen, Baden-Württemberg, Deutschland
2 SOUR @S1@
3 PAGE Taufbuch 1825, Nr. 12
1 DEAT Y
1 FAMS @F1@
0 @I3@ INDI
1 NAME Christian /Weber/
1 SEX M
1 BIRT
2 DATE 1850
1 FAMC @F1@
1 NOTE Moved to Stuttgart,
2 CONT worked at the railway.
0 @F1@ FAM
1 HUSB @I1@
1 WIFE @I2@
1 MARR
2 DATE 1848
2 PLAC Owen, Esslingen, Baden-Württemberg, Deutschland
1 CHIL @I3@
0 @S1@ SOUR
1 TITL Kirchenbuch Owen, Taufen 1808-1850
0 TRLR`

func TestGEDCOM(t *testing.T) {
	h := &fakeHost{}
	dry := call(t, h, "genealogy.import_gedcom", map[string]any{"gedcom": ged, "dry_run": true}).(map[string]any)
	if dry["people"] != 3 || len(h.ents) != 0 {
		t.Fatalf("dry run: %+v", dry)
	}
	rep := call(t, h, "genealogy.import_gedcom", map[string]any{"gedcom": ged, "source_title": "Weber family (Gramps)"}).(Report)
	if len(rep.Problems) != 0 {
		t.Fatalf("import: %+v", rep)
	}
	f, _ := load(h)
	kath := f.Find("katharina-bauer")
	chris := f.Find("christian-weber-1850")
	if kath == nil || chris == nil || len(chris.Parents) != 2 || f.Living(kath, 2026, 110) || kath.Baptism.ISO() != "1825-05-14" || len(kath.Sources) != 2 {
		t.Fatalf("imported: %+v %+v", kath, chris)
	}
	if attr(chris.Entity, "notes") != "Moved to Stuttgart,\nworked at the railway." {
		t.Fatalf("note: %q", attr(chris.Entity, "notes"))
	}
	if pl := kath.PlaceOf(relBaptized); pl == nil || attr(pl.Place.Entity, "district") != "Esslingen" || attr(pl.Place.Entity, "country") != "Deutschland" {
		t.Fatalf("place: %+v", pl)
	}
	// Importing again changes nothing.
	again := call(t, h, "genealogy.import_gedcom", map[string]any{"gedcom": ged, "source_title": "Weber family (Gramps)"}).(Report)
	if len(again.Created) != 0 || again.Links != 0 {
		t.Fatalf("second import: %+v", again)
	}
	out := call(t, h, "genealogy.export_gedcom", map[string]any{}).(string)
	for _, want := range []string{"0 HEAD", "1 NAME Johann Georg /Weber/", "2 DATE ABT 1820", "2 PLAC Owen, Esslingen, Baden-Württemberg, Deutschland", "1 DEAT Y", "1 MARR", "1 CHIL @I", "TITL Kirchenbuch Owen", "3 PAGE Taufbuch 1825, Nr. 12", "2 CONT worked at the railway.", "0 TRLR"} {
		if !strings.Contains(out, want) {
			t.Errorf("export lacks %q:\n%s", want, out)
		}
	}
	// The export reads back the same people.
	back, n, err := ImportGEDCOM(out, "")
	if err != nil || n != 3 || len(back.Parents) != 2 || len(back.Partners) != 1 {
		t.Fatalf("round trip: %v %d %+v", err, n, back)
	}
}

func TestExportHidesLiving(t *testing.T) {
	h := setup(t)
	out := call(t, h, "genealogy.export_gedcom", map[string]any{}).(string)
	if strings.Contains(out, "Lena") || strings.Contains(out, "1985") || !strings.Contains(out, "1 NAME Living /Müller/") || !strings.Contains(out, "Georg") {
		t.Fatalf("export of living people:\n%s", out)
	}
	if out := call(t, h, "genealogy.export_gedcom", map[string]any{"living": "show"}).(string); !strings.Contains(out, "Lena") {
		t.Fatal("show")
	}
}

func TestSuggestions(t *testing.T) {
	h := &fakeHost{suggest: true}
	var in AddInput
	_ = json.Unmarshal([]byte(family), &in)
	rep := call(t, h, "genealogy.add_family", in).(Report)
	if rep.Suggestions == 0 || rep.Links != 0 || rep.Note == "" {
		t.Fatalf("suggestions: %+v", rep)
	}
}

// The import dialog (ADR-0098) sends {content, filename, dry_run}.
func TestImportDialog(t *testing.T) {
	h := &fakeHost{}
	dry := call(t, h, "genealogy.import_json", map[string]any{"content": family, "filename": "family.json", "dry_run": true}).(map[string]any)
	if dry["people"] != 6 || dry["created"] != 10 || len(h.ents) != 0 {
		t.Fatalf("dry run: %+v", dry)
	}
	rep := call(t, h, "genealogy.import_json", map[string]any{"content": family, "filename": "family.json"}).(Report)
	if len(rep.Created) != 10 || len(rep.Problems) != 0 {
		t.Fatalf("import: %+v", rep)
	}
	again := call(t, h, "genealogy.import_json", map[string]any{"content": family}).(Report)
	if len(again.Created) != 0 || again.Links != 0 {
		t.Fatalf("second import: %+v", again)
	}
	// Just an array of people works too.
	if in, err := ParseFamilyJSON(`[{"given_names": "Ida", "surname": "Roth"}]`, "x.json"); err != nil || len(in.People) != 1 {
		t.Fatalf("array: %v %+v", err, in)
	}
	for _, bad := range []string{"", "{}", "not json", `{"people": 3}`} {
		if _, err := ParseFamilyJSON(bad, "x.json"); err == nil {
			t.Errorf("%q: accepted", bad)
		}
	}
	// GEDCOM through the dialog: content and filename (the source title).
	h2 := &fakeHost{}
	rep2 := call(t, h2, "genealogy.import_gedcom", map[string]any{"content": ged, "filename": "weber.ged"}).(Report)
	f, _ := load(h2)
	if len(rep2.Problems) != 0 || f.Find("katharina-bauer") == nil {
		t.Fatalf("gedcom via dialog: %+v", rep2)
	}
}
