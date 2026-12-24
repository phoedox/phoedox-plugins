package main

import (
	_ "embed"
	"fmt"
	"strings"
	"time"

	"github.com/phoedox/phoedox-sdk/go/pdk"
)

//go:embed guide.md
var guide string

// Host is what the plugin needs from Phoedox (pdk in WASM, a fake in tests).
type Host interface {
	Subgraph() (pdk.Subgraph, error)
	Settings() Options
	Apply(*pdk.GraphOps) (pdk.ApplyResult, error)
	Now() time.Time
	// Fetch asks a web service the manifest allows (net:fetch).
	Fetch(pdk.FetchRequest) (pdk.FetchResponse, error)
}

func load(h Host) (*Family, error) {
	g, err := h.Subgraph()
	if err != nil {
		return nil, err
	}
	return BuildFamily(g), nil
}

func lang(l string) string {
	if strings.HasPrefix(strings.ToLower(l), "de") {
		return "de"
	}
	return "en"
}

func find(f *Family, ref string) (*Person, error) {
	if strings.TrimSpace(ref) == "" {
		return nil, fmt.Errorf("person is required: the slug of a relative, e.g. @anna-mueller")
	}
	p := f.Find(ref)
	if p == nil {
		return nil, fmt.Errorf("no relative %q in this project (genealogy.gaps or list_entities kind relative lists them)", ref)
	}
	return p, nil
}

// RunTool answers the plugin's MCP tools.
func RunTool(h Host, tc pdk.ToolCall) (any, error) {
	opts := h.Settings().withDefaults()
	now := h.Now().Year()
	switch tc.Name {
	case "genealogy.guide":
		return guide, nil
	case "genealogy.person":
		in, err := decodeArgs[struct {
			Person string `json:"person"`
			Lang   string `json:"lang"`
			Format string `json:"format"`
		}](tc.Args)
		if err != nil {
			return nil, err
		}
		f, err := load(h)
		if err != nil {
			return nil, err
		}
		p, err := find(f, in.Person)
		if err != nil {
			return nil, err
		}
		if in.Format == "json" {
			return Card(f, p, now, opts.LivingYears, lang(in.Lang)), nil
		}
		return Profile(f, p, now, opts.LivingYears, lang(in.Lang)), nil
	case "genealogy.tree":
		in, err := decodeArgs[struct {
			Person      string `json:"person"`
			View        string `json:"view"`
			Generations int    `json:"generations"`
			Lang        string `json:"lang"`
		}](tc.Args)
		if err != nil {
			return nil, err
		}
		f, err := load(h)
		if err != nil {
			return nil, err
		}
		p, err := find(f, in.Person)
		if err != nil {
			return nil, err
		}
		view := "ancestors"
		if strings.HasPrefix(in.View, "desc") || strings.HasPrefix(strings.ToLower(in.View), "nach") {
			view = "descendants"
		}
		gens := in.Generations
		if gens < 1 || gens > 12 {
			gens = 5
		}
		return Outline(f, p, view, gens, lang(in.Lang)), nil
	case "genealogy.chart":
		in, err := decodeArgs[struct {
			Person      string   `json:"person"`
			View        string   `json:"view"`
			Generations int      `json:"generations"`
			Open        []string `json:"open"`
			Closed      []string `json:"closed"`
			Lang        string   `json:"lang"`
			Title       string   `json:"title"`
			Details     bool     `json:"details"`
			Side        string   `json:"side"`
		}](tc.Args)
		if err != nil {
			return nil, err
		}
		f, err := load(h)
		if err != nil {
			return nil, err
		}
		s := Spec{Root: strings.TrimPrefix(in.Person, "@"), View: "ancestors", Generations: in.Generations, Title: in.Title, Toggles: map[string]map[string]bool{}, Details: in.Details}
		if v, ok := ParseView(in.View); ok {
			s.View = v
		}
		if v, ok := ParseSide(in.Side); ok {
			s.Side = v
		}
		for _, o := range in.Open {
			if err := ParseToggles(o, true, s.Toggles); err != nil {
				return nil, err
			}
		}
		for _, c := range in.Closed {
			if err := ParseToggles(c, false, s.Toggles); err != nil {
				return nil, err
			}
		}
		return Layout(f, s, open(), lang(in.Lang)), nil
	case "genealogy.map":
		in, err := decodeArgs[struct {
			Person      string `json:"person"`
			Generations int    `json:"generations"`
			Lines       int    `json:"lines"`
			Lang        string `json:"lang"`
		}](tc.Args)
		if err != nil {
			return nil, err
		}
		f, err := load(h)
		if err != nil {
			return nil, err
		}
		p := f.Find(in.Person)
		if p == nil {
			return nil, fmt.Errorf("no relative %q", in.Person)
		}
		if in.Generations == 0 {
			in.Generations = 8
		}
		if in.Lines == 0 {
			in.Lines = 2
		}
		return OriginMap(f, p, in.Generations, in.Lines, open(), lang(in.Lang)), nil
	case "genealogy.geocode":
		in, err := decodeArgs[struct {
			Place string `json:"place"`
			Lang  string `json:"lang"`
		}](tc.Args)
		if err != nil {
			return nil, err
		}
		f, err := load(h)
		if err != nil {
			return nil, err
		}
		return Geocode(h, f, in.Place, lang(in.Lang))
	case "genealogy.people", "genealogy.sources":
		in, err := decodeArgs[struct {
			Lang string `json:"lang"`
		}](tc.Args)
		if err != nil {
			return nil, err
		}
		f, err := load(h)
		if err != nil {
			return nil, err
		}
		if tc.Name == "genealogy.sources" {
			return ListSources(f, lang(in.Lang)), nil
		}
		return AllPeople(f, lang(in.Lang)), nil
	case "genealogy.find":
		in, err := decodeArgs[struct {
			Query string `json:"query"`
			Limit int    `json:"limit"`
			Lang  string `json:"lang"`
		}](tc.Args)
		if err != nil {
			return nil, err
		}
		f, err := load(h)
		if err != nil {
			return nil, err
		}
		return FindPeople(f, in.Query, in.Limit, lang(in.Lang)), nil
	case "genealogy.gaps":
		in, err := decodeArgs[struct {
			Person string `json:"person"`
			Limit  int    `json:"limit"`
		}](tc.Args)
		if err != nil {
			return nil, err
		}
		f, err := load(h)
		if err != nil {
			return nil, err
		}
		var focus *Person
		if in.Person != "" {
			if focus, err = find(f, in.Person); err != nil {
				return nil, err
			}
		}
		gaps := Gaps(f, focus, now, opts.LivingYears)
		limit := in.Limit
		if limit <= 0 || limit > 300 {
			limit = 60
		}
		total := len(gaps)
		if len(gaps) > limit {
			gaps = gaps[:limit]
		}
		return map[string]any{"people": len(f.People), "open": total, "shown": len(gaps), "gaps": gaps, "truncated": f.Truncated}, nil
	case "genealogy.add_family":
		in, err := decodeArgs[AddInput](tc.Args)
		if err != nil {
			return nil, err
		}
		if len(in.People) == 0 && len(in.Parents) == 0 && len(in.Partners) == 0 && len(in.Siblings) == 0 {
			return nil, fmt.Errorf("nothing to add: give people, parents, partners or siblings")
		}
		f, err := load(h)
		if err != nil {
			return nil, err
		}
		return apply(PlanAdd(f, in), h.Apply)
	case "genealogy.import_gedcom":
		in, err := decodeArgs[struct {
			GEDCOM   string `json:"gedcom"`
			Content  string `json:"content"`
			Source   string `json:"source_title"`
			Filename string `json:"filename"`
			DryRun   bool   `json:"dry_run"`
		}](tc.Args)
		if err != nil {
			return nil, err
		}
		// The import dialog (ADR-0098) sends content and filename.
		if in.GEDCOM == "" {
			in.GEDCOM = in.Content
		}
		if in.Source == "" {
			in.Source = in.Filename
		}
		add, n, err := ImportGEDCOM(in.GEDCOM, in.Source)
		if err != nil {
			return nil, err
		}
		return importPlan(h, add, n, in.DryRun)
	case "genealogy.import_json":
		in, err := decodeArgs[struct {
			Content  string `json:"content"`
			Filename string `json:"filename"`
			DryRun   bool   `json:"dry_run"`
		}](tc.Args)
		if err != nil {
			return nil, err
		}
		add, err := ParseFamilyJSON(in.Content, in.Filename)
		if err != nil {
			return nil, err
		}
		return importPlan(h, add, len(add.People), in.DryRun)
	case "genealogy.export_gedcom":
		in, err := decodeArgs[struct {
			Person string `json:"person"`
			Living string `json:"living"`
		}](tc.Args)
		if err != nil {
			return nil, err
		}
		f, err := load(h)
		if err != nil {
			return nil, err
		}
		var root *Person
		if in.Person != "" {
			if root, err = find(f, in.Person); err != nil {
				return nil, err
			}
		}
		mode := opts.LivingExport
		switch in.Living {
		case "anonymous", "omit", "show":
			mode = in.Living
		}
		return ExportGEDCOM(f, mode, now, opts.LivingYears, root), nil
	}
	return nil, fmt.Errorf("unknown tool %s", tc.Name)
}

// RenderBlock draws a ```familytree block.
func RenderBlock(h Host, in pdk.BlockRender) (pdk.BlockResult, error) {
	s, ps := ParseSpec(in.Source)
	out := pdk.BlockResult{}
	for _, p := range ps {
		out.Problems = append(out.Problems, pdk.BlockProblem{Line: p.Line, Message: p.Message, Severity: "error"})
	}
	if len(ps) > 0 {
		return out, nil
	}
	f, err := load(h)
	if err != nil {
		return out, err
	}
	opts := h.Settings().withDefaults()
	pv := open()
	if in.Public {
		pv = Privacy{f: f, now: h.Now().Year(), years: opts.LivingYears, Mode: opts.LivingPublic}
	}
	ch := Layout(f, s, pv, lang(in.Locale))
	if ch.Missing != "" {
		out.Problems = append(out.Problems, pdk.BlockProblem{Line: 1, Message: "no relative @" + ch.Missing + " in this project", Severity: "error"})
		return out, nil
	}
	out.SVG = SVG(ch, lang(in.Locale))
	return out, nil
}

// CardData is a person for the entry view (genealogy.person, format json).
type CardData struct {
	Slug   string     `json:"slug"`
	Name   string     `json:"name"`
	Life   string     `json:"life,omitempty"`
	Living bool       `json:"living"`
	Events []CardItem `json:"events"`
	// Names over time, only when there are further surnames (ADR-0119).
	Names    []CardItem `json:"names,omitempty"`
	Parents  []CardItem `json:"parents"`
	Partners []CardItem `json:"partners"`
	Children []CardItem `json:"children"`
	Siblings []CardItem `json:"siblings"`
	Sources  []CardItem `json:"sources"`
	Gaps     []Gap      `json:"gaps"`
}

// CardItem is a line with an optional link to an entry.
type CardItem struct {
	Label string `json:"label,omitempty"`
	Text  string `json:"text"`
	Slug  string `json:"slug,omitempty"`
	Note  string `json:"note,omitempty"`
	// Rel: parent or child not by birth ("adopted", "foster", "step").
	Rel string `json:"rel,omitempty"`
}

// Card collects a person's facts and relatives for the entry view.
func Card(f *Family, p *Person, now, years int, lg string) CardData {
	c := CardData{Slug: p.Slug, Name: p.DisplayName(lg), Life: p.Life(), Living: f.Living(p, now, years), Events: []CardItem{}, Parents: []CardItem{}, Partners: []CardItem{}, Children: []CardItem{}, Siblings: []CardItem{}, Sources: []CardItem{}}
	ev := func(key string, d Date, rel, extra string) {
		text := d.Format(lg)
		item := CardItem{Label: key}
		if pl := p.PlaceOf(rel); pl != nil {
			item.Slug = pl.Place.Slug
			item.Note = PlaceName(pl.Place, lg)
		}
		if extra != "" {
			text = strings.TrimSpace(text + " · " + extra)
		}
		if text == "" && item.Note == "" {
			return
		}
		item.Text = text
		c.Events = append(c.Events, item)
	}
	if ns := p.Surnames(); len(ns) > 0 {
		if bn := attr(p.Entity, "birth_name"); bn != "" {
			c.Names = append(c.Names, CardItem{Label: "birth_name", Text: bn})
		}
		for _, n := range ns {
			c.Names = append(c.Names, CardItem{Label: firstNonEmpty(n.Kind, "surname"), Text: n.Name, Note: strings.Join(p.nameDetails(f, n, lg, false), " · ")})
		}
		if s := attr(p.Entity, "surname"); s != "" {
			c.Names = append(c.Names, CardItem{Label: "current", Text: s})
		}
	}
	ev("birth", p.Birth, relBorn, "")
	ev("baptism", p.Baptism, relBaptized, attr(p.Entity, "godparents"))
	for _, pa := range p.Parishes {
		c.Events = append(c.Events, CardItem{Label: "parish", Text: pa.Name, Slug: pa.Slug, Note: attr(pa.Entity, "denomination")})
	}
	if o := attr(p.Entity, "occupation"); o != "" {
		c.Events = append(c.Events, CardItem{Label: "occupation", Text: o})
	}
	for _, pl := range p.Places {
		if pl.Rel == relLived {
			c.Events = append(c.Events, CardItem{Label: "residence", Text: strings.Trim(edgeAttr(pl.Attrs, "from")+"–"+edgeAttr(pl.Attrs, "to"), "–"), Slug: pl.Place.Slug, Note: PlaceName(pl.Place, lg)})
		}
	}
	ev("death", p.Death, relDied, attr(p.Entity, "cause_of_death"))
	ev("burial", p.Burial, relBuried, attr(p.Entity, "grave"))
	person := func(q *Person, label string) CardItem {
		return CardItem{Label: label, Text: q.DisplayName(lg), Slug: q.Slug, Note: q.Life()}
	}
	for _, q := range parentsOrdered(p) {
		it := person(q, attr(q.Entity, "sex"))
		it.Rel = p.RelTo(q)
		c.Parents = append(c.Parents, it)
	}
	for _, pa := range p.Partners {
		it := person(pa.With, edgeAttr(pa.Attrs, "type"))
		if w := edgeAttr(pa.Attrs, "wedding_date"); w != "" {
			it.Note = strings.TrimSpace(it.Note + " · ⚭ " + ParseDate(w).Format(lg))
		}
		c.Partners = append(c.Partners, it)
	}
	for _, q := range p.Children {
		it := person(q, "")
		it.Rel = q.RelTo(p)
		c.Children = append(c.Children, it)
	}
	for _, q := range f.Siblings(p) {
		label := p.SibRel(q)
		if label == "" && HalfSibling(p, q) {
			label = "half"
		}
		c.Siblings = append(c.Siblings, person(q, label))
	}
	for _, s := range p.Sources {
		c.Sources = append(c.Sources, CardItem{Label: edgeAttr(s.Attrs, "certainty"), Text: s.Source.Name, Slug: s.Source.Slug, Note: strings.Trim(strings.Join(factWords(splitFacts(edgeAttr(s.Attrs, "facts")), lg == "de"), ", ")+" · "+edgeAttr(s.Attrs, "page"), " ·")})
	}
	c.Gaps = Gaps(&Family{People: []*Person{p}, BySlug: f.BySlug}, nil, now, years, lg)
	if c.Gaps == nil {
		c.Gaps = []Gap{}
	}
	return c
}

func splitFacts(s string) []string {
	return strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return r == ',' || r == ';' || r == ' ' })
}

// importPlan completes the family tree from an import: with dryRun it only
// counts what would change.
func importPlan(h Host, add AddInput, people int, dryRun bool) (any, error) {
	f, err := load(h)
	if err != nil {
		return nil, err
	}
	plan := PlanAdd(f, add)
	if dryRun {
		return map[string]any{"people": people, "created": len(plan.Created), "updated": len(plan.Updated), "links": len(plan.Links), "kept": plan.Kept, "problems": plan.Problems}, nil
	}
	rep, err := apply(plan, h.Apply)
	rep.Refs = nil
	return rep, err
}
