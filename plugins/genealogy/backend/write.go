package main

import (
	"encoding/json"
	"fmt"
	"strings"
	"unicode"

	"github.com/phoedox/phoedox-sdk/go/pdk"
)

// AddInput is genealogy.add_family: people, how they are related and the
// sources, in one call. "ref" names a person, place or source inside the
// call; an existing entry is named by its slug ("@anna-mueller").
type AddInput struct {
	People   []PersonIn  `json:"people"`
	Parents  []ParentIn  `json:"parents"`
	Partners []PartnerIn `json:"partners"`
	Siblings []PairIn    `json:"siblings"`
	Sources  []SourceIn  `json:"sources"`
}

type PersonIn struct {
	Ref          string   `json:"ref"`
	Slug         string   `json:"slug"`
	GivenNames   string   `json:"given_names"`
	CallName     string   `json:"call_name"`
	Surname      string   `json:"surname"`
	BirthName    string   `json:"birth_name"`
	OtherNames   string   `json:"other_names"`
	Sex          string   `json:"sex"`
	Birth        *EventIn `json:"birth"`
	Baptism      *EventIn `json:"baptism"`
	Death        *EventIn `json:"death"`
	Burial       *EventIn `json:"burial"`
	Godparents   string   `json:"godparents"`
	Denomination string   `json:"denomination"`
	Occupation   string   `json:"occupation"`
	Cause        string   `json:"cause_of_death"`
	Grave        string   `json:"grave"`
	Living       string   `json:"living"`
	Notes        string   `json:"notes"`
	// Surnames are further surnames (marriages, name changes); a partner may be a ref of people.
	Surnames   []NameUse     `json:"surnames"`
	Parish     *ParishIn     `json:"parish"`
	Residences []ResidenceIn `json:"residences"`
	Cites      []CiteIn      `json:"sources"`
	// Overwrite replaces values that differ (else only empty fields are filled).
	Overwrite bool `json:"overwrite"`
	// Extra are further attributes (fields the project added to the kind).
	Extra map[string]any `json:"extra"`
}

type EventIn struct {
	Date   string    `json:"date"`
	Place  *PlaceIn  `json:"place"`
	Parish *ParishIn `json:"parish"`
}

// PlaceIn is a place by today's name; Name may also be "@slug".
type PlaceIn struct {
	Name               string   `json:"name"`
	District           string   `json:"district"`
	HistoricalNames    string   `json:"historical_names"`
	HistoricalDistrict string   `json:"historical_district"`
	State              string   `json:"state"`
	HistoricalState    string   `json:"historical_state"`
	Country            string   `json:"country"`
	GovID              string   `json:"gov_id"`
	Lat                *float64 `json:"lat"`
	Lon                *float64 `json:"lon"`
	// AsWritten is the place as the record writes it (kept on the relation).
	AsWritten string `json:"as_written"`
}

type ParishIn struct {
	Name         string   `json:"name"`
	Denomination string   `json:"denomination"`
	Records      string   `json:"records"`
	Place        *PlaceIn `json:"place"`
}

type ResidenceIn struct {
	Place *PlaceIn `json:"place"`
	From  string   `json:"from"`
	To    string   `json:"to"`
}

type CiteIn struct {
	Source    string `json:"source"` // ref of a source in sources[], a slug or a title
	Facts     string `json:"facts"`
	Page      string `json:"page"`
	Certainty string `json:"certainty"`
	Note      string `json:"note"`
}

type ParentIn struct {
	Child  string `json:"child"`
	Parent string `json:"parent"`
	Type   string `json:"type"`
}

type PartnerIn struct {
	A           string   `json:"a"`
	B           string   `json:"b"`
	Type        string   `json:"type"`
	WeddingDate string   `json:"wedding_date"`
	Place       *PlaceIn `json:"wedding_place"`
	Parish      string   `json:"wedding_parish"`
	DivorceDate string   `json:"divorce_date"`
}

type PairIn struct {
	A string `json:"a"`
	B string `json:"b"`
	// Type of siblings: half, step or foster (empty: full or unknown).
	Type string `json:"type"`
}

type SourceIn struct {
	Ref        string `json:"ref"`
	Title      string `json:"title"`
	SourceType string `json:"source_type"`
	Repository string `json:"repository"`
	Reference  string `json:"reference"`
	Date       string `json:"date"`
	URL        string `json:"url"`
	Notes      string `json:"notes"`
}

// Plan is what add_family will do: the ops and a report.
type Plan struct {
	Upserts []pdk.GraphOp
	Links   []pdk.GraphOp
	Created []string
	Updated []string
	// Kept lists values that differ from what the entry has (not changed
	// without overwrite).
	Kept     []string
	Problems []string
	refs     map[string]string // ref -> slug
}

// Slugify makes an entry slug: lowercase ASCII words joined by hyphens.
func Slugify(s string) string {
	s = strings.ToLower(s)
	s = strings.NewReplacer("ä", "ae", "ö", "oe", "ü", "ue", "ß", "ss", "é", "e", "è", "e", "ê", "e", "á", "a", "à", "a", "ó", "o", "ú", "u", "í", "i", "ñ", "n", "ç", "c", "ø", "o", "å", "a", "æ", "ae", "œ", "oe", "ł", "l", "ś", "s", "ź", "z", "ż", "z", "č", "c", "š", "s", "ž", "z", "ř", "r", "ě", "e", "ý", "y").Replace(s)
	var b strings.Builder
	dash := false
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			dash = false
		} else if !dash && b.Len() > 0 && (unicode.IsSpace(r) || unicode.IsPunct(r) || r == '-') {
			b.WriteByte('-')
			dash = true
		}
	}
	out := strings.Trim(b.String(), "-")
	if len(out) > 60 {
		out = strings.Trim(out[:60], "-")
	}
	return out
}

type planner struct {
	f     *Family
	plan  *Plan
	slugs map[string]bool // taken slugs (existing and new)
	// new entries of this call by key (kind + normalized name).
	places, parishes, sources map[string]string
	people                    map[string]*Person
	links                     map[string]bool
}

func (pl *planner) unique(base string) string {
	if base == "" {
		base = "entry"
	}
	s := base
	for i := 2; pl.slugs[s]; i++ {
		s = fmt.Sprintf("%s-%d", base, i)
	}
	pl.slugs[s] = true
	return s
}

// set adds a value to attrs when the entry has none (or overwrite).
func (pl *planner) set(attrs map[string]any, cur pdk.Entity, k, v string, overwrite bool, who string) {
	v = strings.TrimSpace(v)
	if v == "" {
		return
	}
	old := attr(cur, k)
	switch {
	case old == "" || overwrite:
		if old != v {
			attrs[k] = v
		}
	case old == v:
	case strings.HasSuffix(k, "_date"):
		switch moreExact(ParseDate(old), ParseDate(v)) {
		case 1: // the new date is more exact and fits the old one
			attrs[k] = v
		case 0: // less exact, fits: nothing new
		default:
			pl.plan.Kept = append(pl.plan.Kept, fmt.Sprintf("%s: %s stays “%s” (given “%s”; overwrite: true replaces it)", who, k, old, v))
		}
	case subset(v, old):
		// "Anna" for "Anna Maria": nothing new.
	case subset(old, v):
		attrs[k] = v // more complete
	default:
		pl.plan.Kept = append(pl.plan.Kept, fmt.Sprintf("%s: %s stays “%s” (given “%s”; overwrite: true replaces it)", who, k, old, v))
	}
}

// subset tells whether all words of a are in b (case-insensitive).
func subset(a, b string) bool {
	words := map[string]bool{}
	for _, w := range strings.Fields(strings.ToLower(b)) {
		words[w] = true
	}
	aw := strings.Fields(strings.ToLower(a))
	if len(aw) == 0 {
		return false
	}
	for _, w := range aw {
		if !words[w] {
			return false
		}
	}
	return true
}

// precision ranks dates: approximate < year < month < day.
func precision(d Date) int {
	switch {
	case !d.Known():
		return 0
	case d.Qual != "":
		return 1
	case d.Month == 0:
		return 2
	case d.Day == 0:
		return 3
	}
	return 4
}

// fits tells whether an exact date may be what an approximate one means.
func fits(approx, d Date) bool {
	switch approx.Qual {
	case "about", "calculated":
		return abs(d.Year-approx.Year) <= 2
	case "before":
		return d.Year <= approx.Year
	case "after":
		return d.Year >= approx.Year
	case "between":
		return approx.To != nil && d.Year >= approx.Year && d.Year <= approx.To.Year
	}
	if d.Year != approx.Year {
		return false
	}
	return approx.Month == 0 || (d.Month == approx.Month && (approx.Day == 0 || d.Day == approx.Day))
}

// moreExact: 1 when b is more exact than a and fits it, 0 when b is less
// exact and a fits b, -1 when they contradict.
func moreExact(a, b Date) int {
	pa, pb := precision(a), precision(b)
	switch {
	case pa == 0:
		return 1
	case pb > pa && fits(a, b):
		return 1
	case pb <= pa && fits(b, a):
		return 0
	}
	return -1
}

func (pl *planner) link(from, rel, to string, attrs map[string]any) {
	key := from + "|" + rel + "|" + to
	rkey := to + "|" + rel + "|" + from
	if pl.links[key] || ((rel == relPartner || rel == relSibling) && pl.links[rkey]) {
		return
	}
	pl.links[key] = true
	pl.plan.Links = append(pl.plan.Links, pdk.GraphOp{Op: "link", From: from, Rel: rel, To: to, Attrs: attrs})
}

// existingLinks marks the edges the family already has.
func (pl *planner) existingLinks() {
	for _, p := range pl.f.People {
		for _, q := range p.Parents {
			pl.links[p.Slug+"|"+relChild+"|"+q.Slug] = true
		}
		for _, q := range p.Partners {
			pl.links[p.Slug+"|"+relPartner+"|"+q.With.Slug] = true
		}
		for _, q := range p.Siblings {
			pl.links[p.Slug+"|"+relSibling+"|"+q.Slug] = true
		}
		for _, x := range p.Places {
			pl.links[p.Slug+"|"+x.Rel+"|"+x.Place.Slug] = true
		}
		for _, x := range p.Parishes {
			pl.links[p.Slug+"|"+relParishOf+"|"+x.Slug] = true
		}
		for _, x := range p.Sources {
			pl.links[p.Slug+"|"+relDocumented+"|"+x.Source.Slug] = true
		}
	}
	for _, e := range pl.f.Entries {
		if e.Place != nil {
			pl.links[e.Slug+"|"+relParishIn+"|"+e.Place.Slug] = true
		}
	}
}

// place finds or creates a place entry and returns its slug.
func (pl *planner) place(in *PlaceIn) string {
	if in == nil || strings.TrimSpace(in.Name) == "" {
		return ""
	}
	name := strings.TrimSpace(in.Name)
	if strings.HasPrefix(name, "@") {
		if e := pl.f.bySlugE[name[1:]]; e != nil && e.Kind == kindPlace {
			return e.Slug
		}
		pl.plan.Problems = append(pl.plan.Problems, "unknown place "+name)
		return ""
	}
	key := normName(name) + "|" + normName(in.District)
	if s, ok := pl.places[key]; ok {
		return s
	}
	var cur *Entry
	for _, e := range pl.f.Entries {
		if e.Kind == kindPlace && normName(e.Name) == normName(name) && (in.District == "" || attr(e.Entity, "district") == "" || normName(attr(e.Entity, "district")) == normName(in.District)) {
			cur = e
			break
		}
	}
	attrs := map[string]any{}
	var base pdk.Entity
	slug := ""
	if cur != nil {
		base, slug = cur.Entity, cur.Slug
	} else {
		slug = pl.unique(Slugify(name + " " + in.District))
	}
	for k, v := range map[string]string{"district": in.District, "historical_names": in.HistoricalNames, "historical_district": in.HistoricalDistrict,
		"state": in.State, "historical_state": in.HistoricalState, "country": in.Country, "gov_id": in.GovID} {
		pl.set(attrs, base, k, v, false, "place "+slug)
	}
	if in.Lat != nil && in.Lon != nil && attr(base, "lat") == "" {
		attrs["lat"], attrs["lon"] = *in.Lat, *in.Lon
	}
	if cur == nil || len(attrs) > 0 {
		pl.plan.Upserts = append(pl.plan.Upserts, pdk.GraphOp{Op: "upsert", Kind: kindPlace, ID: slug, Name: name, Attrs: attrs})
		if cur == nil {
			pl.plan.Created = append(pl.plan.Created, "place "+slug)
		}
	}
	pl.places[key] = slug
	return slug
}

func (pl *planner) parish(in *ParishIn) string {
	if in == nil || strings.TrimSpace(in.Name) == "" {
		return ""
	}
	name := strings.TrimSpace(in.Name)
	if strings.HasPrefix(name, "@") {
		if e := pl.f.bySlugE[name[1:]]; e != nil && e.Kind == kindParish {
			return e.Slug
		}
		pl.plan.Problems = append(pl.plan.Problems, "unknown parish "+name)
		return ""
	}
	key := normName(name)
	if s, ok := pl.parishes[key]; ok {
		return s
	}
	var cur *Entry
	for _, e := range pl.f.Entries {
		if e.Kind == kindParish && normName(e.Name) == key {
			cur = e
		}
	}
	attrs := map[string]any{}
	var base pdk.Entity
	slug := ""
	if cur != nil {
		base, slug = cur.Entity, cur.Slug
	} else {
		slug = pl.unique(Slugify(name))
	}
	pl.set(attrs, base, "denomination", in.Denomination, false, "parish "+slug)
	pl.set(attrs, base, "records", in.Records, false, "parish "+slug)
	if cur == nil || len(attrs) > 0 {
		pl.plan.Upserts = append(pl.plan.Upserts, pdk.GraphOp{Op: "upsert", Kind: kindParish, ID: slug, Name: name, Attrs: attrs})
		if cur == nil {
			pl.plan.Created = append(pl.plan.Created, "parish "+slug)
		}
	}
	pl.parishes[key] = slug
	if ps := pl.place(in.Place); ps != "" {
		pl.link(slug, relParishIn, ps, nil)
	}
	return slug
}

func (pl *planner) source(in SourceIn) string {
	title := strings.TrimSpace(in.Title)
	if title == "" {
		pl.plan.Problems = append(pl.plan.Problems, "a source needs a title")
		return ""
	}
	key := normName(title)
	if s, ok := pl.sources[key]; ok {
		return s
	}
	var cur *Entry
	for _, e := range pl.f.Entries {
		if e.Kind == kindSource && normName(e.Name) == key {
			cur = e
		}
	}
	attrs := map[string]any{}
	var base pdk.Entity
	slug := ""
	if cur != nil {
		base, slug = cur.Entity, cur.Slug
	} else {
		slug = pl.unique(Slugify(title))
	}
	for k, v := range map[string]string{"source_type": in.SourceType, "repository": in.Repository, "reference": in.Reference, "date": in.Date, "url": in.URL, "notes": in.Notes} {
		pl.set(attrs, base, k, v, false, "source "+slug)
	}
	if cur == nil || len(attrs) > 0 {
		pl.plan.Upserts = append(pl.plan.Upserts, pdk.GraphOp{Op: "upsert", Kind: kindSource, ID: slug, Name: title, Attrs: attrs})
		if cur == nil {
			pl.plan.Created = append(pl.plan.Created, "source "+slug)
		}
	}
	pl.sources[key] = slug
	return slug
}

// match finds an existing relative for a person of the input.
func (pl *planner) match(in PersonIn) *Person {
	if s := strings.TrimPrefix(strings.TrimSpace(in.Slug), "@"); s != "" {
		return pl.f.BySlug[s]
	}
	if r := strings.TrimSpace(in.Ref); strings.HasPrefix(r, "@") && !strings.HasSuffix(r, "@") {
		if p := pl.f.BySlug[r[1:]]; p != nil {
			return p // a ref may name an existing entry (GEDCOM ids like @I1@ do not)
		}
	}
	given := normName(firstWord(in.GivenNames + " " + in.CallName))
	if given == "" {
		return nil
	}
	year := 0
	if in.Birth != nil {
		year = ParseDate(in.Birth.Date).Year
	}
	if year == 0 && in.Baptism != nil {
		year = ParseDate(in.Baptism.Date).Year
	}
	var found *Person
	for _, p := range pl.f.People {
		if firstGiven(p) != given {
			continue
		}
		var names []string
		for _, s := range p.AllSurnames() {
			names = append(names, normName(s))
		}
		want := []string{normName(in.Surname), normName(in.BirthName)}
		same := false
		for _, a := range names {
			for _, b := range want {
				if a != "" && a == b {
					same = true
				}
			}
		}
		if !same {
			continue
		}
		if y := bornYear(p); year > 0 && y > 0 && abs(y-year) > 1 {
			continue
		}
		if year == 0 || bornYear(p) == 0 {
			// Without birth years only a single candidate counts.
			if found != nil {
				return nil
			}
		}
		found = p
	}
	return found
}

func firstWord(s string) string {
	f := strings.Fields(s)
	if len(f) == 0 {
		return ""
	}
	return f[0]
}

// resolve turns a ref of the input or a slug into the slug of a relative.
func (pl *planner) resolve(ref string) string {
	ref = strings.TrimSpace(ref)
	if s, ok := pl.plan.refs[ref]; ok {
		return s
	}
	if p := pl.f.BySlug[strings.TrimPrefix(ref, "@")]; p != nil {
		return p.Slug
	}
	if ref != "" {
		pl.plan.Problems = append(pl.plan.Problems, "unknown person "+ref+" (use the ref of a person in people or the slug of an entry)")
	}
	return ""
}

// PlanAdd turns an add_family input into graph changes. Existing people
// (by slug, or by name and birth year) are updated; empty fields are
// filled, differing values are reported.
func PlanAdd(f *Family, in AddInput) *Plan {
	plan := &Plan{refs: map[string]string{}}
	pl := &planner{f: f, plan: plan, slugs: map[string]bool{}, places: map[string]string{}, parishes: map[string]string{}, sources: map[string]string{}, people: map[string]*Person{}, links: map[string]bool{}}
	for _, p := range f.People {
		pl.slugs[p.Slug] = true
	}
	for _, e := range f.Entries {
		pl.slugs[e.Slug] = true
	}
	pl.existingLinks()
	srcRefs := map[string]string{}
	for _, s := range in.Sources {
		if slug := pl.source(s); slug != "" && s.Ref != "" {
			srcRefs[s.Ref] = slug
		}
	}
	type surnamesJob struct {
		slug, who string
		existing  bool
		base      pdk.Entity
		attrs     map[string]any
		names     []NameUse
	}
	var later []surnamesJob
	for i, p := range in.People {
		cur := pl.match(p)
		var base pdk.Entity
		slug := ""
		name := strings.TrimSpace(strings.TrimSpace(firstNonEmpty(p.GivenNames, p.CallName)) + " " + firstNonEmpty(p.Surname, p.BirthName))
		if cur != nil {
			base, slug = cur.Entity, cur.Slug
		} else {
			if name == "" {
				plan.Problems = append(plan.Problems, fmt.Sprintf("people[%d] has no name", i))
				continue
			}
			year := ""
			if p.Birth != nil {
				if y := ParseDate(p.Birth.Date).Year; y > 0 {
					year = fmt.Sprint(y)
				}
			}
			slug = pl.unique(Slugify(name + " " + year))
		}
		who := "person " + slug
		attrs := map[string]any{}
		for k, v := range map[string]string{"given_names": p.GivenNames, "call_name": p.CallName, "surname": p.Surname, "birth_name": p.BirthName, "other_names": p.OtherNames,
			"sex": normSex(p.Sex), "godparents": p.Godparents, "denomination": p.Denomination, "occupation": p.Occupation, "cause_of_death": p.Cause, "grave": p.Grave, "living": p.Living, "notes": p.Notes} {
			pl.set(attrs, base, k, v, p.Overwrite, who)
		}
		for k, ev := range map[string]*EventIn{"birth_date": p.Birth, "baptism_date": p.Baptism, "death_date": p.Death, "burial_date": p.Burial} {
			if ev != nil && strings.TrimSpace(ev.Date) != "" {
				d := ParseDate(ev.Date)
				pl.set(attrs, base, k, d.ISO(), p.Overwrite, who)
			}
		}
		for k, v := range p.Extra {
			if _, taken := attrs[k]; !taken && attr(base, k) == "" && validAttr(k) {
				attrs[k] = v
			}
		}
		if len(p.Surnames) > 0 {
			later = append(later, surnamesJob{slug: slug, existing: cur != nil, base: base, attrs: attrs, names: p.Surnames, who: who})
		}
		if cur == nil {
			plan.Upserts = append(plan.Upserts, pdk.GraphOp{Op: "upsert", Kind: kindRelative, ID: slug, Name: name, Attrs: attrs})
			plan.Created = append(plan.Created, who)
		} else if len(attrs) > 0 {
			plan.Upserts = append(plan.Upserts, pdk.GraphOp{Op: "upsert", Kind: kindRelative, ID: slug, Attrs: attrs})
			plan.Updated = append(plan.Updated, who)
		}
		if p.Ref != "" {
			plan.refs[p.Ref] = slug
		}
		plan.refs["@"+slug] = slug
		for rel, ev := range map[string]*EventIn{relBorn: p.Birth, relBaptized: p.Baptism, relDied: p.Death, relBuried: p.Burial} {
			if ev == nil {
				continue
			}
			if ps := pl.place(ev.Place); ps != "" && (cur == nil || cur.PlaceOf(rel) == nil) {
				var ea map[string]any
				if ev.Place.AsWritten != "" {
					ea = map[string]any{"as_written": ev.Place.AsWritten}
				}
				pl.link(slug, rel, ps, ea)
			}
			if pa := pl.parish(ev.Parish); pa != "" {
				pl.link(slug, relParishOf, pa, nil)
			}
		}
		if pa := pl.parish(p.Parish); pa != "" {
			pl.link(slug, relParishOf, pa, nil)
		}
		for _, r := range p.Residences {
			if ps := pl.place(r.Place); ps != "" {
				pl.link(slug, relLived, ps, compact(map[string]any{"from": r.From, "to": r.To}))
			}
		}
		for _, c := range p.Cites {
			src := srcRefs[c.Source]
			if src == "" {
				if e := pl.f.bySlugE[strings.TrimPrefix(c.Source, "@")]; e != nil && e.Kind == kindSource {
					src = e.Slug
				} else if strings.TrimSpace(c.Source) != "" {
					src = pl.source(SourceIn{Title: c.Source})
				}
			}
			if src != "" {
				pl.link(slug, relDocumented, src, compact(map[string]any{"facts": c.Facts, "page": c.Page, "certainty": c.Certainty, "note": c.Note}))
			}
		}
	}
	for _, r := range in.Parents {
		c, p := pl.resolve(r.Child), pl.resolve(r.Parent)
		if c != "" && p != "" && c != p {
			pl.link(c, relChild, p, compact(map[string]any{"type": r.Type}))
		}
	}
	// Further surnames once every ref is known: partners become "@slug".
	for _, j := range later {
		add := make([]NameUse, 0, len(j.names))
		for _, n := range j.names {
			if r := strings.TrimSpace(n.Partner); r != "" {
				if s, ok := plan.refs[r]; ok {
					n.Partner = "@" + s
				} else if q := pl.f.BySlug[strings.TrimPrefix(r, "@")]; q != nil {
					n.Partner = "@" + q.Slug
				}
			}
			if n.Kind != "" && n.Kind != "married" && n.Kind != "change" && n.Kind != "adoption" && n.Kind != "alias" {
				n.Note, n.Kind = strings.TrimSpace(n.Kind+" "+n.Note), ""
			}
			add = append(add, n)
		}
		old := attr(j.base, "surnames")
		v := FormatSurnames(MergeSurnames(ParseSurnames(old), add))
		if v == old || v == "" {
			continue
		}
		if len(j.attrs) == 0 && j.existing {
			plan.Upserts = append(plan.Upserts, pdk.GraphOp{Op: "upsert", Kind: kindRelative, ID: j.slug, Attrs: j.attrs})
			plan.Updated = append(plan.Updated, j.who)
		}
		j.attrs["surnames"] = v
	}
	for _, r := range in.Partners {
		a, b := pl.resolve(r.A), pl.resolve(r.B)
		if a == "" || b == "" || a == b {
			continue
		}
		at := map[string]any{"type": r.Type, "divorce_date": r.DivorceDate}
		if r.WeddingDate != "" {
			at["wedding_date"] = ParseDate(r.WeddingDate).ISO()
		}
		if ps := pl.place(r.Place); ps != "" {
			at["wedding_place"] = "@" + ps
		}
		if r.Parish != "" {
			if pa := pl.parish(&ParishIn{Name: r.Parish}); pa != "" {
				at["wedding_parish"] = "@" + pa
			}
		}
		pl.link(a, relPartner, b, compact(at))
	}
	for _, r := range in.Siblings {
		a, b := pl.resolve(r.A), pl.resolve(r.B)
		if a == "" || b == "" || a == b {
			continue
		}
		k := SiblingKind(r.Type)
		var at map[string]any
		if k != "" {
			at = map[string]any{"type": k}
		}
		// A type for siblings already linked updates their edge.
		if pa, pb := pl.f.BySlug[a], pl.f.BySlug[b]; k != "" && pa != nil && pb != nil && contains(pa.Siblings, pb) {
			if pa.SibRel(pb) != k {
				from, to := a, b
				if pb.sibFrom[pa] {
					from, to = b, a
				}
				pl.plan.Links = append(pl.plan.Links, pdk.GraphOp{Op: "link", From: from, Rel: relSibling, To: to, Attrs: at})
			}
			continue
		}
		pl.link(a, relSibling, b, at)
	}
	return plan
}

func firstNonEmpty(vs ...string) string {
	for _, v := range vs {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func normSex(s string) string {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "f", "w", "female", "woman", "weiblich", "frau":
		return "female"
	case "m", "male", "man", "männlich", "mann":
		return "male"
	case "d", "x", "diverse", "divers":
		return "diverse"
	case "u", "unknown", "unbekannt":
		return "unknown"
	}
	return ""
}

func validAttr(k string) bool {
	if k == "" || len(k) > 40 || k[0] < 'a' || k[0] > 'z' {
		return false
	}
	for _, r := range k {
		if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '_') {
			return false
		}
	}
	return true
}

func compact(m map[string]any) map[string]any {
	for k, v := range m {
		if s, ok := v.(string); ok && strings.TrimSpace(s) == "" {
			delete(m, k)
		}
	}
	if len(m) == 0 {
		return nil
	}
	return m
}

// Report is what add_family answers.
type Report struct {
	Created     []string          `json:"created,omitempty"`
	Updated     []string          `json:"updated,omitempty"`
	Links       int               `json:"links"`
	Kept        []string          `json:"kept,omitempty"`
	Problems    []string          `json:"problems,omitempty"`
	Suggestions int               `json:"suggestions,omitempty"`
	Note        string            `json:"note,omitempty"`
	Refs        map[string]string `json:"refs,omitempty"`
}

// apply sends a plan to the host: entries first, then the relations in
// batches of 500. When entries became suggestions (AI clients in projects
// that review AI changes), the relations wait for the next call.
func apply(plan *Plan, run func(*pdk.GraphOps) (pdk.ApplyResult, error)) (Report, error) {
	rep := Report{Created: plan.Created, Updated: plan.Updated, Kept: plan.Kept, Problems: plan.Problems, Refs: map[string]string{}}
	for k, v := range plan.refs {
		if !strings.HasPrefix(k, "@") {
			rep.Refs[k] = v
		}
	}
	send := func(ops []pdk.GraphOp) error {
		for len(ops) > 0 {
			n := min(len(ops), 500)
			r, err := run(&pdk.GraphOps{Ops: ops[:n]})
			if err != nil {
				return err
			}
			rep.Suggestions += r.Suggestions
			ops = ops[n:]
		}
		return nil
	}
	if err := send(plan.Upserts); err != nil {
		return rep, err
	}
	if rep.Suggestions > 0 {
		rep.Note = "The project reviews AI changes: the new entries wait as suggestions. Once they are accepted in Phoedox, call add_family again with the same input to add the relations."
		return rep, nil
	}
	if err := send(plan.Links); err != nil {
		return rep, err
	}
	rep.Links = len(plan.Links)
	return rep, nil
}

// decodeArgs reads tool arguments (empty = zero value).
func decodeArgs[T any](raw json.RawMessage) (T, error) {
	var v T
	if len(raw) == 0 || string(raw) == "null" {
		return v, nil
	}
	if err := json.Unmarshal(raw, &v); err != nil {
		return v, fmt.Errorf("invalid arguments: %w", err)
	}
	return v, nil
}
