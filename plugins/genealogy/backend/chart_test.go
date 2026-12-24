package main

import (
	"encoding/json"
	"fmt"
	"math"
	"math/rand"
	"slices"
	"strings"
	"testing"

	"github.com/phoedox/phoedox-sdk/go/pdk"
)

// bigFamily is a generated family like the prototype's (ADR-0114): a focus
// person with half siblings, partners, children and nine generations of
// ancestors whose siblings have families of their own.
func bigFamily(seed int64) (*Family, string) {
	r := rand.New(rand.NewSource(seed))
	var g pdk.Subgraph
	n := 0
	person := func(sex string, born int) string {
		n++
		slug := fmt.Sprintf("p%d-%d", n, born)
		g.Entities = append(g.Entities, pdk.Entity{ID: slug, Kind: kindRelative, Slug: slug, Name: slug,
			Attrs: map[string]any{"given_names": fmt.Sprintf("G%d", n), "surname": "S", "sex": sex, "birth_date": fmt.Sprint(born), "death_date": fmt.Sprint(born + 60)}})
		return slug
	}
	edge := func(from, rel, to string) {
		g.Edges = append(g.Edges, pdk.Edge{ID: fmt.Sprint(len(g.Edges)), From: from, Rel: rel, To: to})
	}
	var family func(s string, born, gen int)
	family = func(s string, born, gen int) {
		if r.Float64() < 0.3 || gen > 6 {
			return
		}
		q := person("female", born)
		edge(s, relPartner, q)
		for i := r.Intn(4); i > 0; i-- {
			k := person("male", born+20+r.Intn(10))
			edge(k, relChild, s)
			edge(k, relChild, q)
			family(k, born+25, gen+1)
		}
	}
	var ancestors func(c string, born, gen int)
	ancestors = func(c string, born, gen int) {
		if gen > 9 {
			return
		}
		f, m := person("male", born-30), person("female", born-28)
		edge(f, relPartner, m)
		edge(c, relChild, f)
		edge(c, relChild, m)
		for i := r.Intn(4); i > 0; i-- {
			s := person("male", born-5+r.Intn(10))
			edge(s, relChild, f)
			edge(s, relChild, m)
			family(s, born, gen)
		}
		ancestors(f, born-30, gen+1)
		ancestors(m, born-28, gen+1)
	}
	focus := person("female", 1985)
	ancestors(focus, 1985, 1)
	// A half brother from the father's first partnership.
	f := g.Edges[1].To
	first := person("female", 1955)
	edge(f, relPartner, first)
	half := person("male", 1979)
	edge(half, relChild, f)
	edge(half, relChild, first)
	jonas := person("male", 1983)
	edge(focus, relPartner, jonas)
	for _, y := range []int{2014, 2017} {
		k := person("female", y)
		edge(k, relChild, focus)
		edge(k, relChild, jonas)
	}
	return BuildFamily(g), focus
}

func checkChart(t *testing.T, name string, ch Chart) {
	t.Helper()
	ids := map[string]bool{}
	for i, a := range ch.Boxes {
		if ids[a.ID] {
			t.Fatalf("%s: %s twice", name, a.ID)
		}
		ids[a.ID] = true
		for _, b := range ch.Boxes[i+1:] {
			if a.Y == b.Y && a.X < b.X+b.W && b.X < a.X+a.W {
				t.Fatalf("%s: overlap %s %s", name, a.ID, b.ID)
			}
		}
		if a.X < 0 || a.Y < 0 || a.X+a.W > ch.Width || a.Y+a.H > ch.Height {
			t.Fatalf("%s: %s outside the chart", name, a.ID)
		}
	}
	for _, l := range ch.Links {
		for _, id := range append(append([]string{l.A, l.B, l.C}, l.Ps...), l.IDs...) {
			if id != "" && !ids[id] {
				t.Fatalf("%s: link to %s, which is not shown", name, id)
			}
		}
	}
}

func TestChartViewsAndBranches(t *testing.T) {
	for seed := int64(1); seed <= 20; seed++ {
		f, focus := bigFamily(seed)
		for _, view := range []string{"family", "ancestors", "descendants"} {
			for gens := 1; gens <= 8; gens++ {
				ch := Layout(f, Spec{Root: focus, View: view, Generations: gens}, open(), "en")
				checkChart(t, fmt.Sprintf("seed %d %s %d", seed, view, gens), ch)
			}
		}
		// Open every closed handle once, the way readers click through the tree.
		s := Spec{Root: focus, View: "family", Generations: 3, Toggles: map[string]map[string]bool{}}
		for round := 0; round < 4; round++ {
			ch := Layout(f, s, open(), "en")
			checkChart(t, fmt.Sprintf("seed %d round %d", seed, round), ch)
			for _, b := range ch.Boxes {
				for _, h := range b.Handles {
					what := map[string]string{"up": "parents", "sibs": "siblings", "down": "children"}[h.Act]
					if what != "" && !h.Open {
						if s.Toggles[b.Slug] == nil {
							s.Toggles[b.Slug] = map[string]bool{}
						}
						s.Toggles[b.Slug][what] = true
					}
				}
			}
		}
	}
}

func TestChartFamilyView(t *testing.T) {
	f, focus := bigFamily(7)
	ch := Layout(f, Spec{Root: focus, View: "family", Generations: 3}, open(), "en")
	roles := map[string]int{}
	var root Box
	for _, b := range ch.Boxes {
		roles[b.Role]++
		if b.Root {
			root = b
		}
	}
	if root.Role != "focus" || roles["sib"] == 0 || roles["line"] != 6 || roles["desc"] != 2 || roles["partner"] == 0 {
		t.Fatalf("roles %v, root %+v", roles, root)
	}
	half := 0
	for _, b := range ch.Boxes {
		if b.Half {
			half++
		}
	}
	if half != 1 {
		t.Fatalf("half siblings: %d", half)
	}
	// Closing the focus person's parents leaves siblings with a sibling line.
	s := Spec{Root: focus, View: "family", Generations: 3, Toggles: map[string]map[string]bool{focus: {"parents": false}}}
	ch = Layout(f, s, open(), "en")
	var sib bool
	for _, l := range ch.Links {
		sib = sib || l.T == "s"
	}
	for _, b := range ch.Boxes {
		if b.Role == "line" {
			t.Fatalf("parents still shown: %s", b.ID)
		}
		if b.Root && (len(b.Handles) == 0 || b.Handles[0].Act != "up" || b.Handles[0].Open) {
			t.Fatalf("root handles %+v", b.Handles)
		}
	}
	if !sib {
		t.Fatal("no sibling line")
	}
}

func TestSpecBranches(t *testing.T) {
	s, ps := ParseSpec("@anna\nansicht: familie\ngenerationen: 3\nopen: @georg siblings, @karl kinder\nclosed: @anna parents\noffen: @x")
	if len(ps) != 0 || s.View != "family" || s.Generations != 3 || !s.Toggles["georg"]["siblings"] || !s.Toggles["karl"]["children"] || s.Toggles["anna"]["parents"] {
		t.Fatalf("%+v %v", s, ps)
	}
	if v, ok := s.Toggles["anna"]["parents"]; !ok || v {
		t.Fatal("closed parents missing")
	}
	if len(s.Toggles["x"]) != 3 {
		t.Fatalf("all branches of @x: %v", s.Toggles["x"])
	}
	for _, bad := range []string{"@a\nopen: georg cousins", "@a\nopen: @georg siblings extra", "@a\nclosed: Georg Schmidt"} {
		if _, ps := ParseSpec(bad); len(ps) == 0 {
			t.Errorf("%q: no problem", bad)
		}
	}
}

func TestFamilyBlockSVGAndPrivacy(t *testing.T) {
	h := setup(t)
	src := "@lena-mueller-1985\nview: family\ngenerations: 3\nopen: @karl-mueller siblings"
	r, _ := RenderBlock(h, pdk.BlockRender{Kind: "familytree", Source: src, Locale: "de"})
	if len(r.Problems) != 0 || !strings.Contains(r.SVG, "Lena Müller") {
		t.Fatalf("block: %+v", r)
	}
	if err := pdk.CheckSVG([]byte(r.SVG)); err != nil {
		t.Fatalf("svg: %v", err)
	}
	pub, _ := RenderBlock(h, pdk.BlockRender{Kind: "familytree", Source: "@anna-maria-mueller-1921\nview: family", Locale: "de", Public: true})
	if strings.Contains(pub.SVG, "Lena") || strings.Contains(pub.SVG, "1985") {
		t.Fatalf("public picture shows living people: %s", pub.SVG)
	}
	// The chart tool takes the same branches.
	ch := call(t, h, "genealogy.chart", map[string]any{"person": "anna-maria-mueller-1921", "view": "family", "closed": []string{"@anna-maria-mueller-1921 children"}}).(Chart)
	for _, b := range ch.Boxes {
		if b.Role == "desc" {
			t.Fatalf("children shown: %s", b.ID)
		}
	}
	if _, err := RunTool(h, pdk.ToolCall{Name: "genealogy.chart", Args: []byte(`{"person":"anna-maria-mueller-1921","open":["anna cousins"]}`)}); err == nil {
		t.Fatal("bad branch accepted")
	}
}

func TestFind(t *testing.T) {
	h := setup(t)
	got := call(t, h, "genealogy.find", map[string]any{"query": "mueller 1921"}).([]Found)
	if len(got) != 1 || got[0].Slug != "anna-maria-mueller-1921" || got[0].Born == "" {
		t.Fatalf("%+v", got)
	}
	if got := call(t, h, "genealogy.find", map[string]any{"query": "Schmidt"}).([]Found); len(got) < 2 {
		t.Fatalf("birth name: %+v", got)
	}
	if got := call(t, h, "genealogy.find", map[string]any{"query": "  "}).([]Found); len(got) != 0 {
		t.Fatalf("empty: %+v", got)
	}
}

// Adopted, foster and step children get their own line and a marker; the
// entry view, GEDCOM and private pictures follow (Jan, 2026-12-16).
func TestAdoptedChildren(t *testing.T) {
	h := setup(t)
	call(t, h, "genealogy.add_family", map[string]any{
		"people": []map[string]any{
			{"ref": "tim", "given_names": "Tim", "surname": "Müller", "sex": "male", "birth": map[string]any{"date": "1950"}, "death": map[string]any{"date": "2010"}},
			{"ref": "ida", "given_names": "Ida", "surname": "Brenner", "sex": "female", "birth": map[string]any{"date": "1955"}, "death": map[string]any{"date": "2015"}},
		},
		"parents": []map[string]any{
			{"child": "tim", "parent": "@anna-maria-mueller-1921", "type": "adopted"},
			{"child": "ida", "parent": "@anna-maria-mueller-1921", "type": "foster"},
		},
	})
	ch := call(t, h, "genealogy.chart", map[string]any{"person": "anna-maria-mueller-1921", "view": "descendants", "generations": 2}).(Chart)
	kinds := map[string]string{}
	for _, l := range ch.Links {
		if l.T == "c" {
			kinds[l.C] = l.K
		}
	}
	rels := map[string]string{}
	for _, b := range ch.Boxes {
		rels[b.ID] = b.Rel
	}
	if kinds["tim-mueller-1950"] != "adopted" || kinds["ida-brenner-1955"] != "foster" || rels["tim-mueller-1950"] != "adopted" || rels["ida-brenner-1955"] != "foster" {
		t.Fatalf("links %v boxes %v", kinds, rels)
	}
	for id, k := range kinds {
		if id != "tim-mueller-1950" && id != "ida-brenner-1955" && k != "" {
			t.Fatalf("%s marked %s", id, k)
		}
	}
	svg := SVG(ch, "en")
	if !strings.Contains(svg, "stroke-dasharray:6 4") || !strings.Contains(svg, ">adopted<") || !strings.Contains(svg, ">foster<") {
		t.Fatalf("svg: %s", svg)
	}
	if err := pdk.CheckSVG([]byte(svg)); err != nil {
		t.Fatal(err)
	}
	if de := SVG(ch, "de"); !strings.Contains(de, ">adoptiert<") || !strings.Contains(de, ">Pflegekind<") {
		t.Fatal("german markers missing")
	}
	// Entry view of the mother lists them with the kind.
	raw, _ := json.Marshal(call(t, h, "genealogy.person", map[string]any{"person": "anna-maria-mueller-1921", "format": "json"}))
	if !strings.Contains(string(raw), `"rel":"adopted"`) || !strings.Contains(string(raw), `"rel":"foster"`) {
		t.Fatalf("card: %s", raw)
	}
	md, _ := json.Marshal(call(t, h, "genealogy.person", map[string]any{"person": "anna-maria-mueller-1921"}))
	if !strings.Contains(string(md), "adopted child") || !strings.Contains(string(md), "foster child") {
		t.Fatalf("report: %s", md)
	}
	// GEDCOM keeps adoptions both ways.
	ged := call(t, h, "genealogy.export_gedcom", map[string]any{"living": "include"})
	gs, _ := json.Marshal(ged)
	if !strings.Contains(string(gs), "2 PEDI adopted") || !strings.Contains(string(gs), "2 PEDI foster") {
		t.Fatalf("export: %s", gs)
	}
	in, _, err := ImportGEDCOM("0 HEAD\n0 @I1@ INDI\n1 NAME A /X/\n1 FAMS @F1@\n0 @I2@ INDI\n1 NAME B /X/\n1 FAMC @F1@\n2 PEDI adopted\n0 @I3@ INDI\n1 NAME C /X/\n1 FAMC @F1@\n0 @F1@ FAM\n1 HUSB @I1@\n1 CHIL @I2@\n1 CHIL @I3@\n2 _FREL Foster\n0 TRLR\n", "test.ged")
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, p := range in.Parents {
		got[p.Child] = p.Type
	}
	if got["@I2@"] != "adopted" || got["@I3@"] != "foster" {
		t.Fatalf("import: %+v", in.Parents)
	}
}

// The children's handle of a couple sits in the middle between the two
// partners, where the line to the children starts.
func TestCoupleChildrenHandleCentred(t *testing.T) {
	centred := 0
	for seed := int64(1); seed <= 20; seed++ {
		f, focus := bigFamily(seed)
		ch := Layout(f, Spec{Root: focus, View: "family", Generations: 3}, open(), "en")
		at := map[string]Box{}
		for _, b := range ch.Boxes {
			at[b.ID] = b
		}
		for _, b := range ch.Boxes {
			for _, h := range b.Handles {
				if h.Act != "down" || h.Dx == 0 {
					continue
				}
				x, _, w := HandleRect(h, b.Side)
				mid := b.X + x + w/2
				var ok bool
				for _, l := range ch.Links {
					if l.T == "p" && (l.A == b.ID || l.B == b.ID) {
						o := at[l.A]
						if l.A == b.ID {
							o = at[l.B]
						}
						ok = math.Abs(mid-(min(b.X, o.X)+max(b.X, o.X)+boxW)/2) < 0.01
					}
				}
				if !ok {
					t.Fatalf("seed %d: handle of %s not between the partners (%v)", seed, b.ID, mid)
				}
				centred++
			}
		}
	}
	if centred == 0 {
		t.Fatal("no couple handle was centred")
	}
}

// A step father beside the parents by birth: the mother is not dropped,
// the step father stands beside her with his own line to the child.
func TestStepParentBesideParents(t *testing.T) {
	h := setup(t)
	call(t, h, "genealogy.add_family", map[string]any{
		"people": []map[string]any{
			{"ref": "lotte", "given_names": "Lotte", "surname": "Krause", "sex": "female", "birth": map[string]any{"date": "1890"}, "death": map[string]any{"date": "1970"}},
			{"ref": "emil", "given_names": "Emil", "surname": "Krause", "sex": "male", "birth": map[string]any{"date": "1860"}, "death": map[string]any{"date": "1892"}},
			{"ref": "frieda", "given_names": "Frieda", "surname": "Lenz", "sex": "female", "birth": map[string]any{"date": "1865"}, "death": map[string]any{"date": "1930"}},
			{"ref": "otto", "given_names": "Otto", "surname": "Lenz", "sex": "male", "birth": map[string]any{"date": "1858"}, "death": map[string]any{"date": "1925"}},
		},
		"parents": []map[string]any{
			{"child": "lotte", "parent": "emil"},
			{"child": "lotte", "parent": "otto", "type": "step"},
			{"child": "lotte", "parent": "frieda"},
		},
		"partners": []map[string]any{{"a": "emil", "b": "frieda"}, {"a": "frieda", "b": "otto"}},
	})
	ch := call(t, h, "genealogy.chart", map[string]any{"person": "lotte-krause-1890", "view": "family", "generations": 2}).(Chart)
	checkChart(t, "step", ch)
	box := map[string]Box{}
	for _, b := range ch.Boxes {
		box[b.ID] = b
	}
	emil, frieda, otto, lotte := box["emil-krause-1860"], box["frieda-lenz-1865"], box["otto-lenz-1858"], box["lotte-krause-1890"]
	if emil.ID == "" || frieda.ID == "" || otto.ID == "" {
		t.Fatalf("parents missing: %v", ch.Boxes)
	}
	if !(emil.X < frieda.X && frieda.X < otto.X) || otto.Y != frieda.Y || otto.Role != "partner" || lotte.Rel != "" {
		t.Fatalf("placement emil %v frieda %v otto %v lotte rel %q", emil.X, frieda.X, otto.X, lotte.Rel)
	}
	var main, extra, partner bool
	for _, l := range ch.Links {
		switch {
		case l.T == "c" && l.C == lotte.ID && !l.Extra:
			main = len(l.Ps) == 2 && l.K == "" && slices.Contains(l.Ps, emil.ID) && slices.Contains(l.Ps, frieda.ID)
		case l.T == "c" && l.C == lotte.ID && l.Extra:
			extra = len(l.Ps) == 1 && l.Ps[0] == otto.ID && l.K == "step"
		case l.T == "p" && (l.A == frieda.ID && l.B == otto.ID || l.A == otto.ID && l.B == frieda.ID):
			partner = true
		}
	}
	if !main || !extra || !partner {
		t.Fatalf("links main %v extra %v partner %v: %+v", main, extra, partner, ch.Links)
	}
	pos := map[string]pt{}
	for _, b := range ch.Boxes {
		pos[b.ID] = pt{b.X, b.Y}
	}
	for _, l := range ch.Links {
		if l.T == "c" && l.Extra && !strings.HasSuffix(LinkPath(l, pos), "V"+num(lotte.Y)) {
			t.Fatalf("extra path %s", LinkPath(l, pos))
		}
	}
	if !strings.Contains(SVG(ch, "en"), "8 3 1 3") {
		t.Fatal("step line not dash-dotted")
	}
}

// Partner lines are solid; only a divorced couple gets a dashed line.
func TestDivorcedPartnerLineDashed(t *testing.T) {
	h := setup(t)
	call(t, h, "genealogy.add_family", map[string]any{
		"people": []map[string]any{
			{"ref": "max", "given_names": "Max", "surname": "Brandt", "sex": "male", "birth": map[string]any{"date": "1880"}, "death": map[string]any{"date": "1950"}},
			{"ref": "ida", "given_names": "Ida", "surname": "Roth", "sex": "female", "birth": map[string]any{"date": "1882"}, "death": map[string]any{"date": "1960"}},
			{"ref": "eva", "given_names": "Eva", "surname": "Kühn", "sex": "female", "birth": map[string]any{"date": "1885"}, "death": map[string]any{"date": "1965"}},
		},
		"partners": []map[string]any{
			{"a": "max", "b": "ida", "divorce_date": "1910"},
			{"a": "max", "b": "eva"},
		},
	})
	ch := call(t, h, "genealogy.chart", map[string]any{"person": "max-brandt-1880", "view": "family", "generations": 2}).(Chart)
	ends := map[string]bool{}
	for _, l := range ch.Links {
		if l.T == "p" {
			other := l.A
			if other == "max-brandt-1880" {
				other = l.B
			}
			ends[other] = l.End
		}
	}
	if len(ends) != 2 || !ends["ida-roth-1882"] || ends["eva-kuhn-1885"] {
		t.Fatalf("partner links: %v", ends)
	}
	svg := SVG(ch, "en")
	if strings.Count(svg, "stroke-dasharray:3 3") != 1 {
		t.Fatalf("want exactly one dashed partner line:\n%s", svg)
	}
}

// Further parents stand right beside their partner; the opened siblings of
// the main parents move outwards instead of pushing the couple apart.
func TestExtraParentsBesideTheirPartner(t *testing.T) {
	h := setup(t)
	person := func(ref, given, sur, sex, born string) map[string]any {
		return map[string]any{"ref": ref, "given_names": given, "surname": sur, "sex": sex, "birth": map[string]any{"date": born}}
	}
	call(t, h, "genealogy.add_family", map[string]any{
		"people": []map[string]any{
			person("kid", "Ben", "Hahn", "male", "2005"),
			person("fa", "Ralf", "Hahn", "male", "1968"), person("mo", "Nina", "Ost", "female", "1968"),
			person("st", "Udo", "Pohl", "male", "1966"), person("sm", "Vera", "Kranz", "female", "1970"),
			person("gf", "Egon", "Hahn", "male", "1940"), person("gm", "Gisela", "Fink", "female", "1942"),
			person("of", "Horst", "Ost", "male", "1938"), person("om", "Inge", "Wahl", "female", "1940"),
			person("b1", "Jens", "Hahn", "male", "1965"), person("b2", "Lea", "Hahn", "female", "1971"),
			person("s1", "Kurt", "Ost", "male", "1964"), person("s2", "Pia", "Ost", "female", "1972"),
		},
		"parents": []map[string]any{
			{"child": "kid", "parent": "fa"}, {"child": "kid", "parent": "mo"},
			{"child": "kid", "parent": "st", "type": "step"}, {"child": "kid", "parent": "sm", "type": "step"},
			{"child": "fa", "parent": "gf"}, {"child": "fa", "parent": "gm"}, {"child": "b1", "parent": "gf"}, {"child": "b1", "parent": "gm"}, {"child": "b2", "parent": "gf"}, {"child": "b2", "parent": "gm"},
			{"child": "mo", "parent": "of"}, {"child": "mo", "parent": "om"}, {"child": "s1", "parent": "of"}, {"child": "s1", "parent": "om"}, {"child": "s2", "parent": "of"}, {"child": "s2", "parent": "om"},
		},
		"partners": []map[string]any{{"a": "fa", "b": "mo", "divorce_date": "2008"}, {"a": "mo", "b": "st"}, {"a": "fa", "b": "sm"}},
	})
	ch := call(t, h, "genealogy.chart", map[string]any{"person": "ben-hahn-2005", "view": "family", "generations": 3,
		"open": []string{"@ralf-hahn-1968 siblings", "@nina-ost-1968 siblings"}}).(Chart)
	checkChart(t, "extras", ch)
	x := map[string]float64{}
	for _, b := range ch.Boxes {
		x[b.ID] = b.X
	}
	fa, mo, st, sm := x["ralf-hahn-1968"], x["nina-ost-1968"], x["udo-pohl-1966"], x["vera-kranz-1970"]
	step := boxW + partnerGap
	if math.Abs(st-mo-step) > 0.01 || math.Abs(fa-sm-step) > 0.01 {
		t.Fatalf("extras not beside their partner: sm %v fa %v mo %v st %v", sm, fa, mo, st)
	}
	for _, s := range []string{"kurt-ost-1964", "pia-ost-1972"} {
		if x[s] <= st {
			t.Fatalf("%s between the parents: %v (step father %v)", s, x[s], st)
		}
	}
	for _, s := range []string{"jens-hahn-1965", "lea-hahn-1971"} {
		if x[s] >= sm {
			t.Fatalf("%s between the parents: %v (step mother %v)", s, x[s], sm)
		}
	}
	if mo-fa > step+branchGap+0.01 {
		t.Fatalf("parents pushed apart: fa %v mo %v", fa, mo)
	}
}

// A third parent of unknown sex does not win over the father just by order.
func TestMainParentsPreferKnownSexPair(t *testing.T) {
	mk := func(slug, sex string) *Person {
		q := &Person{}
		q.Slug, q.Attrs = slug, map[string]any{"sex": sex}
		return q
	}
	kid, mo, x, fa := mk("kid", "female"), mk("mo", "female"), mk("x", ""), mk("fa", "male")
	mo.Partners = []Partnership{{With: x}, {With: fa}}
	x.Partners = []Partnership{{With: mo}}
	fa.Partners = []Partnership{{With: mo}}
	main, extras := mainParents(kid, []*Person{mo, x, fa})
	if main[0] != fa || main[1] != mo || len(extras) != 1 || extras[0] != x {
		t.Fatalf("main %s %s, extras %v", main[0].Slug, main[1].Slug, extras)
	}
}

// Opened siblings of a father's mother or a mother's father stand outside
// the whole branch: no other family comes between the parents.
func TestInnerAncestorsSiblingsOutside(t *testing.T) {
	h := setup(t)
	pp := func(ref, g, s, sex, b string) map[string]any {
		return map[string]any{"ref": ref, "given_names": g, "surname": s, "sex": sex, "birth": map[string]any{"date": b}}
	}
	par := func(c, p string) map[string]any { return map[string]any{"child": c, "parent": p} }
	call(t, h, "genealogy.add_family", map[string]any{
		"people": []map[string]any{
			pp("finn", "Finn", "Albers", "male", "2005"), pp("paul", "Paul", "Albers", "male", "1968"), pp("sara", "Sara", "Vogt", "female", "1968"),
			pp("gerd", "Gerd", "Albers", "male", "1940"), pp("hanna", "Hanna", "Brueck", "female", "1942"),
			pp("bernd", "Bernd", "Vogt", "male", "1938"), pp("ute", "Ute", "Lang", "female", "1941"),
			pp("hv", "Heinz", "Brueck", "male", "1910"), pp("hm", "Hilde", "Brueck", "female", "1915"),
			pp("olga", "Olga", "Brueck", "female", "1945"), pp("werner", "Werner", "Stein", "male", "1943"),
			pp("kerstin", "Kerstin", "Stein", "female", "1963"), pp("herbert", "Herbert", "Lutz", "male", "1961"),
			pp("andi", "Andi", "Lutz", "male", "1990"),
			pp("bv", "Bruno", "Vogt", "male", "1905"), pp("bm", "Berta", "Vogt", "female", "1908"),
			pp("fritz", "Fritz", "Vogt", "male", "1935"), pp("knut", "Knut", "Vogt", "male", "1967"),
			pp("rita", "Rita", "Vogt", "female", "1970"),
		},
		"parents": []map[string]any{
			par("finn", "paul"), par("finn", "sara"), par("paul", "gerd"), par("paul", "hanna"), par("sara", "bernd"), par("sara", "ute"), par("rita", "bernd"), par("rita", "ute"),
			par("hanna", "hv"), par("hanna", "hm"), par("olga", "hv"), par("olga", "hm"),
			par("kerstin", "olga"), par("kerstin", "werner"), par("andi", "kerstin"), par("andi", "herbert"),
			par("bernd", "bv"), par("bernd", "bm"), par("fritz", "bv"), par("fritz", "bm"), par("knut", "fritz"),
		},
		"partners": []map[string]any{{"a": "paul", "b": "sara"}, {"a": "gerd", "b": "hanna"}, {"a": "bernd", "b": "ute"}, {"a": "olga", "b": "werner"}, {"a": "kerstin", "b": "herbert"}},
	})
	for _, gens := range []int{3, 4} {
		ch := call(t, h, "genealogy.chart", map[string]any{"person": "finn-albers-2005", "view": "family", "generations": gens,
			"open": []string{"@hanna-brueck-1942 siblings", "@olga-brueck-1945 children", "@kerstin-stein-1963 children", "@bernd-vogt-1938 siblings", "@fritz-vogt-1935 children", "@sara-vogt-1968 siblings"}}).(Chart)
		checkChart(t, "inner", ch)
		x, y := map[string]float64{}, map[string]float64{}
		for _, b := range ch.Boxes {
			x[b.ID], y[b.ID] = b.X, b.Y
		}
		paul, sara := x["paul-albers-1968"], x["sara-vogt-1968"]
		for id := range x {
			if y[id] == y["paul-albers-1968"] && x[id] > paul && x[id] < sara {
				t.Fatalf("gens %d: %s between the parents: %v", gens, id, x)
			}
		}
		if gens == 3 && sara-paul > 2*boxW+partnerGap+branchGap+0.01 {
			t.Fatalf("gens %d: parents apart: paul %v sara %v (%v)", gens, paul, sara, x)
		}
		for _, id := range []string{"olga-brueck-1945", "kerstin-stein-1963", "andi-lutz-1990"} {
			if _, ok := x[id]; !ok || x[id] >= x["gerd-albers-1940"] && x[id] >= paul {
				t.Fatalf("gens %d: %s not on the father's outer side: %v", gens, id, x)
			}
		}
		for _, id := range []string{"fritz-vogt-1935", "knut-vogt-1967"} {
			if _, ok := x[id]; !ok || x[id] <= x["ute-lang-1941"] && x[id] <= sara {
				t.Fatalf("gens %d: %s not on the mother's outer side: %v", gens, id, x)
			}
		}
	}
}

func TestFarApartParentsForkToChild(t *testing.T) {
	pos := map[string]pt{"f": {0, 0}, "m": {600, 0}, "c": {300, 120}}
	l := Link{T: "c", Ps: []string{"f", "m"}, C: "c"}
	if got := LinkPath(l, pos); got != "M88.0 60.0V94.0H688.0V60.0M388.0 94.0V120.0" {
		t.Fatalf("fork: %s", got)
	}
	pos["m"] = pt{188, 0}
	pos["c"] = pt{94, 120}
	if got := LinkPath(l, pos); got != "M182.0 30.0V94.0H182.0M182.0 94.0V120.0" {
		t.Fatalf("couple side by side: %s", got)
	}
}

func TestChartDetailsForPrint(t *testing.T) {
	h := setup(t)
	call(t, h, "genealogy.add_family", map[string]any{
		"people": []map[string]any{
			{"ref": "kai", "given_names": "Kai", "surname": "Ostrow", "sex": "male", "occupation": "Baker", "birth": map[string]any{"date": "1901-03-12", "place": map[string]any{"name": "Lindenau"}}, "death": map[string]any{"date": "1970"}},
			{"ref": "mia", "given_names": "Mia", "surname": "Ostrow", "sex": "female", "birth": map[string]any{"date": "1905"}},
		},
		"partners": []map[string]any{{"a": "kai", "b": "mia", "wedding_date": "1925-06-01"}},
	})
	ch := call(t, h, "genealogy.chart", map[string]any{"person": "kai-ostrow-1901", "view": "family", "details": true}).(Chart)
	var kai *Box
	for i := range ch.Boxes {
		if ch.Boxes[i].ID == "kai-ostrow-1901" {
			kai = &ch.Boxes[i]
		}
	}
	if kai == nil || len(kai.Facts) != 3 || kai.Facts[0].K != "birth" || kai.Facts[0].Place != "Lindenau" || kai.Facts[0].Date == "" || kai.Facts[1].K != "death" || kai.Facts[2].Text != "Baker" {
		t.Fatalf("facts: %+v", kai)
	}
	wed := false
	for _, l := range ch.Links {
		if l.T == "p" && l.Wed != nil && l.Wed.Date != "" {
			wed = true
		}
	}
	if !wed {
		t.Fatalf("no wedding on the partner line: %+v", ch.Links)
	}
	plain := call(t, h, "genealogy.chart", map[string]any{"person": "kai-ostrow-1901", "view": "family"}).(Chart)
	for _, b := range plain.Boxes {
		if len(b.Facts) > 0 {
			t.Fatalf("facts without details: %+v", b)
		}
	}
}

func TestStepSiblings(t *testing.T) {
	h := setup(t)
	pp := func(ref, g, s, sex, b string) map[string]any {
		return map[string]any{"ref": ref, "given_names": g, "surname": s, "sex": sex, "birth": map[string]any{"date": b}}
	}
	call(t, h, "genealogy.add_family", map[string]any{
		"people": []map[string]any{pp("ella", "Ella", "Kron", "female", "1920"), pp("otto", "Otto", "Kron", "male", "1890"), pp("rosa", "Rosa", "Kron", "female", "1895"),
			pp("emil", "Emil", "Brack", "male", "1915"), pp("lore", "Lore", "Kron", "female", "1922")},
		"parents":  []map[string]any{{"child": "ella", "parent": "otto"}, {"child": "ella", "parent": "rosa"}, {"child": "lore", "parent": "otto"}, {"child": "lore", "parent": "rosa"}},
		"siblings": []map[string]any{{"a": "ella", "b": "emil"}},
	})
	// The type comes later: it updates the existing link.
	call(t, h, "genealogy.add_family", map[string]any{"siblings": []map[string]any{{"a": "emil-brack-1915", "b": "ella-kron-1920", "type": "Stiefbruder"}}})
	ch := call(t, h, "genealogy.chart", map[string]any{"person": "ella-kron-1920", "view": "family", "open": []string{"@ella-kron-1920 siblings"}}).(Chart)
	var emil *Box
	for i := range ch.Boxes {
		if ch.Boxes[i].ID == "emil-brack-1915" {
			emil = &ch.Boxes[i]
		}
	}
	if emil == nil || emil.Sib != "step" || emil.Half {
		t.Fatalf("step sibling box: %+v", emil)
	}
	step := false
	for _, l := range ch.Links {
		if l.T == "s" && l.K == "step" && len(l.IDs) == 2 {
			step = true
		}
	}
	if !step {
		t.Fatalf("no step sibling line: %+v", ch.Links)
	}
	if svg := SVG(ch, "de"); !strings.Contains(svg, "Stiefbruder") {
		t.Fatalf("no marker in the picture")
	}
	f, _ := load(h)
	c := Card(f, f.BySlug["ella-kron-1920"], 2026, 100, "de")
	got := map[string]string{}
	for _, s := range c.Siblings {
		got[s.Slug] = s.Label
	}
	if got["emil-brack-1915"] != "step" || got["lore-kron-1922"] != "" {
		t.Fatalf("card siblings: %v", got)
	}
}

// Many siblings of an inner ancestor with one known parent (a mother's
// father's mother) once stood between her son and his wife's parents and
// pushed the wife far away: a long empty partner line (ADR-0117).
func TestInnerSiblingsOutsideTheWholeSide(t *testing.T) {
	h := setup(t)
	pp := func(ref, g, s, sex, b string) map[string]any {
		return map[string]any{"ref": ref, "given_names": g, "surname": s, "sex": sex, "birth": map[string]any{"date": b}}
	}
	par := func(c, p string) map[string]any { return map[string]any{"child": c, "parent": p} }
	people := []map[string]any{
		pp("finn", "Finn", "Albers", "male", "2005"), pp("paul", "Paul", "Albers", "male", "1968"), pp("sara", "Sara", "Vogt", "female", "1968"),
		pp("bernd", "Bernd", "Vogt", "male", "1938"), pp("ute", "Ute", "Lang", "female", "1941"),
		pp("anna", "Anna", "Vogt", "female", "1910"), pp("jo", "Johann", "Rau", "male", "1870"), pp("ma", "Maria", "Rau", "female", "1880"),
		pp("uv", "Udo", "Lang", "male", "1912"), pp("um", "Uta", "Lang", "female", "1915"),
	}
	parents := []map[string]any{par("finn", "paul"), par("finn", "sara"), par("sara", "bernd"), par("sara", "ute"),
		par("bernd", "anna"), par("anna", "jo"), par("anna", "ma"), par("ute", "uv"), par("ute", "um")}
	for i := 0; i < 12; i++ {
		id := fmt.Sprintf("s%d", i)
		people = append(people, pp(id, fmt.Sprintf("Kind%d", i), "Rau", "male", fmt.Sprint(1895+i)))
		parents = append(parents, par(id, "jo"))
	}
	call(t, h, "genealogy.add_family", map[string]any{"people": people, "parents": parents,
		"partners": []map[string]any{{"a": "paul", "b": "sara"}, {"a": "bernd", "b": "ute"}, {"a": "jo", "b": "ma"}, {"a": "uv", "b": "um"}}})
	ch := call(t, h, "genealogy.chart", map[string]any{"person": "finn-albers-2005", "view": "family", "generations": 5,
		"open": []string{"@anna-vogt-1910 siblings"}}).(Chart)
	checkChart(t, "inner sibs", ch)
	x, y := map[string]float64{}, map[string]float64{}
	for _, b := range ch.Boxes {
		x[b.ID], y[b.ID] = b.X, b.Y
	}
	if _, ok := x["kind0-rau-1895"]; !ok {
		t.Fatalf("siblings not shown: %v", x)
	}
	bernd, ute := x["bernd-vogt-1938"], x["ute-lang-1941"]
	if ute-bernd > 2*boxW+partnerGap+2*branchGap {
		t.Fatalf("Bernd and Ute far apart: %v %v", bernd, ute)
	}
	for i := 0; i < 12; i++ {
		id := fmt.Sprintf("kind%d-rau-%d", i, 1895+i)
		if x[id] <= x["um-lang-1915"] && x[id] <= x["uta-lang-1915"] {
			t.Fatalf("%s not outside the mother's side: %v", id, x)
		}
	}
}

// side: mother keeps the mother's ancestors and leaves the father's side out.
func TestChartSide(t *testing.T) {
	for seed := int64(1); seed <= 10; seed++ {
		f, focus := bigFamily(seed)
		root := f.Find(focus)
		par := parentsOrdered(root)
		father, mother := par[0], par[1]
		for _, view := range []string{"family", "ancestors"} {
			both := Layout(f, Spec{Root: focus, View: view, Generations: 4}, open(), "en")
			ch := Layout(f, Spec{Root: focus, View: view, Generations: 4, Side: "mother"}, open(), "en")
			checkChart(t, fmt.Sprintf("seed %d %s mother", seed, view), ch)
			ids := map[string]bool{}
			for _, b := range ch.Boxes {
				ids[b.Slug] = true
			}
			if !ids[mother.Slug] || ids[father.Slug] || len(ch.Boxes) >= len(both.Boxes) {
				t.Fatalf("seed %d %s: mother %v father %v, %d of %d boxes", seed, view, ids[mother.Slug], ids[father.Slug], len(ch.Boxes), len(both.Boxes))
			}
			for _, gp := range father.Parents {
				if ids[gp.Slug] {
					t.Fatalf("seed %d %s: father's parent %s shown", seed, view, gp.Slug)
				}
			}
			for _, gp := range mother.Parents {
				if !ids[gp.Slug] {
					t.Fatalf("seed %d %s: mother's parent %s missing", seed, view, gp.Slug)
				}
			}
			fa := Layout(f, Spec{Root: focus, View: view, Generations: 4, Side: "father"}, open(), "en")
			checkChart(t, fmt.Sprintf("seed %d %s father", seed, view), fa)
			for _, b := range fa.Boxes {
				if b.Slug == mother.Slug {
					t.Fatalf("seed %d %s: mother on the father's side", seed, view)
				}
			}
		}
	}
	if s, ps := ParseSpec("@anna\nseite: mütterlicherseits"); len(ps) != 0 || s.Side != "mother" {
		t.Fatalf("parse: %+v %v", s, ps)
	}
	if _, ps := ParseSpec("@anna\nside: uncle"); len(ps) != 1 {
		t.Fatalf("bad side accepted: %v", ps)
	}
}
