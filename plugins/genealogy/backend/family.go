package main

import (
	"fmt"
	"sort"
	"strings"

	"github.com/phoedox/phoedox-sdk/go/pdk"
)

// Kinds and relations of the plugin (phoedox-plugin.json).
const (
	kindRelative = "relative"
	kindPlace    = "place"
	kindParish   = "parish"
	kindSource   = "source"

	relChild      = "child_of"
	relPartner    = "partner_of"
	relSibling    = "sibling_of"
	relBorn       = "born_in"
	relBaptized   = "baptized_in"
	relDied       = "died_in"
	relBuried     = "buried_in"
	relLived      = "lived_in"
	relParishOf   = "parishioner_of"
	relParishIn   = "parish_in"
	relDocumented = "documented_by"
)

var allKinds = []string{kindRelative, kindPlace, kindParish, kindSource}

// placeRels are the events with a place, in the order of a life.
var placeRels = []string{relBorn, relBaptized, relLived, relDied, relBuried}

// Person is a relative with everything the tools and pictures need.
type Person struct {
	pdk.Entity
	Birth, Baptism, Death, Burial Date

	Parents  []*Person
	Children []*Person
	// ParentRel is how this person is the child of a parent when it is not
	// by birth: "adopted", "foster" or "step" (relation attribute type).
	ParentRel map[*Person]string
	Partners  []Partnership
	// Siblings are recorded with sibling_of (parents unknown); Family.Siblings
	// adds those with a shared parent.
	Siblings []*Person
	// SiblingRel is how a recorded sibling is related when not a full
	// sibling: "half", "step" or "foster" (relation attribute type).
	SiblingRel map[*Person]string
	// sibFrom: the sibling_of edge to this sibling starts here.
	sibFrom  map[*Person]bool
	Places   []PlaceRef
	Parishes []*Entry
	Sources  []SourceRef
}

// Partnership is a marriage or partnership with its edge attributes.
type Partnership struct {
	With  *Person
	Attrs map[string]any
}

// Entry is a place, parish or source.
type Entry struct {
	pdk.Entity
	// Place of a parish (parish_in).
	Place *Entry
}

// PlaceRef is an event place of a person.
type PlaceRef struct {
	Rel   string
	Place *Entry
	Attrs map[string]any
}

// SourceRef is a source of facts of a person.
type SourceRef struct {
	Source *Entry
	Attrs  map[string]any
}

// Family is the family tree of a project.
type Family struct {
	People  []*Person
	BySlug  map[string]*Person
	Entries map[string]*Entry // places, parishes, sources by id
	bySlugE map[string]*Entry
	// Truncated: the project has more entries than one read returns.
	Truncated bool
}

func attr(e pdk.Entity, k string) string {
	if e.Attrs == nil {
		return ""
	}
	switch v := e.Attrs[k].(type) {
	case string:
		return strings.TrimSpace(v)
	case float64:
		return fmt.Sprint(v)
	case nil:
		return ""
	default:
		return fmt.Sprint(v)
	}
}

func edgeAttr(m map[string]any, k string) string {
	if v, ok := m[k].(string); ok {
		return strings.TrimSpace(v)
	}
	if v, ok := m[k]; ok && v != nil {
		return fmt.Sprint(v)
	}
	return ""
}

// ParentKind normalizes the type of a parent relation: "adopted", "foster",
// "step", or "" for a child by birth or an unknown type.
func ParentKind(s string) string {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "adopted", "adoptive", "adoption", "adoptiert", "adoptivkind":
		return "adopted"
	case "foster", "pflege", "pflegekind":
		return "foster"
	case "step", "stepchild", "stief", "stiefkind":
		return "step"
	}
	return ""
}

// SiblingKind normalises how siblings are related: "half", "step",
// "foster" or "" (full or unknown).
func SiblingKind(s string) string {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "half", "halb", "half-sibling", "half sibling", "halbgeschwister", "halbbruder", "halbschwester":
		return "half"
	case "step", "stief", "step-sibling", "step sibling", "stepbrother", "stepsister", "stiefgeschwister", "stiefbruder", "stiefschwester":
		return "step"
	case "foster", "pflege", "foster sibling", "pflegegeschwister", "pflegebruder", "pflegeschwester":
		return "foster"
	}
	return ""
}

// SibRel is how s is p's sibling as recorded on the sibling_of edge
// ("half", "step", "foster"), "" when not recorded.
func (p *Person) SibRel(s *Person) string { return p.SiblingRel[s] }

// RelTo is how p is the child of par ("adopted", "foster", "step" or "").
func (p *Person) RelTo(par *Person) string {
	return p.ParentRel[par]
}

// RelToAny is the strongest of p's relations to the given parents: adopted
// before foster before step; "" when p is their child by birth.
func (p *Person) RelToAny(pars []*Person) string {
	best := ""
	for _, par := range pars {
		switch k := p.RelTo(par); {
		case k == "adopted":
			return k
		case k == "foster" || (k == "step" && best == ""):
			best = k
		}
	}
	return best
}

// BuildFamily links the entries of a subgraph.
func BuildFamily(g pdk.Subgraph) *Family {
	f := &Family{BySlug: map[string]*Person{}, Entries: map[string]*Entry{}, bySlugE: map[string]*Entry{}, Truncated: g.Truncated}
	byID := map[string]*Person{}
	for _, e := range g.Entities {
		switch e.Kind {
		case kindRelative:
			p := &Person{Entity: e, Birth: ParseDate(attr(e, "birth_date")), Baptism: ParseDate(attr(e, "baptism_date")),
				Death: ParseDate(attr(e, "death_date")), Burial: ParseDate(attr(e, "burial_date"))}
			f.People = append(f.People, p)
			f.BySlug[e.Slug] = p
			byID[e.ID] = p
		case kindPlace, kindParish, kindSource:
			en := &Entry{Entity: e}
			f.Entries[e.ID] = en
			f.bySlugE[e.Slug] = en
		}
	}
	for _, ed := range g.Edges {
		from, to := byID[ed.From], byID[ed.To]
		switch ed.Rel {
		case relChild:
			if from != nil && to != nil && from != to && !contains(from.Parents, to) {
				from.Parents = append(from.Parents, to)
				to.Children = append(to.Children, from)
			}
			if k := ParentKind(edgeAttr(ed.Attrs, "type")); from != nil && to != nil && k != "" {
				if from.ParentRel == nil {
					from.ParentRel = map[*Person]string{}
				}
				from.ParentRel[to] = k
			}
		case relPartner:
			if from != nil && to != nil && from != to && !hasPartner(from, to) {
				from.Partners = append(from.Partners, Partnership{With: to, Attrs: ed.Attrs})
				to.Partners = append(to.Partners, Partnership{With: from, Attrs: ed.Attrs})
			}
		case relSibling:
			if from != nil && to != nil && from != to && !contains(from.Siblings, to) {
				from.Siblings = append(from.Siblings, to)
				to.Siblings = append(to.Siblings, from)
				if from.sibFrom == nil {
					from.sibFrom = map[*Person]bool{}
				}
				from.sibFrom[to] = true
				if k := SiblingKind(edgeAttr(ed.Attrs, "type")); k != "" {
					for _, pr := range [][2]*Person{{from, to}, {to, from}} {
						if pr[0].SiblingRel == nil {
							pr[0].SiblingRel = map[*Person]string{}
						}
						pr[0].SiblingRel[pr[1]] = k
					}
				}
			}
		case relBorn, relBaptized, relDied, relBuried, relLived:
			if pl := f.Entries[ed.To]; from != nil && pl != nil {
				if pl.Kind == kindParish && ed.Rel == relBaptized {
					from.Parishes = appendEntry(from.Parishes, pl)
					if pl.Place != nil {
						from.Places = append(from.Places, PlaceRef{Rel: ed.Rel, Place: pl.Place, Attrs: ed.Attrs})
					}
					continue
				}
				from.Places = append(from.Places, PlaceRef{Rel: ed.Rel, Place: pl, Attrs: ed.Attrs})
			}
		case relParishOf:
			if pl := f.Entries[ed.To]; from != nil && pl != nil {
				from.Parishes = appendEntry(from.Parishes, pl)
			}
		case relDocumented:
			if src := f.Entries[ed.To]; from != nil && src != nil {
				from.Sources = append(from.Sources, SourceRef{Source: src, Attrs: ed.Attrs})
			}
		}
	}
	// Places of parishes (edges may come in any order).
	for _, ed := range g.Edges {
		if ed.Rel == relParishIn {
			if pa, pl := f.Entries[ed.From], f.Entries[ed.To]; pa != nil && pl != nil {
				pa.Place = pl
			}
		}
	}
	for _, p := range f.People {
		sortPeople(p.Parents)
		sortPeople(p.Children)
		sort.SliceStable(p.Partners, func(i, j int) bool {
			return ParseDate(edgeAttr(p.Partners[i].Attrs, "wedding_date")).Sort() < ParseDate(edgeAttr(p.Partners[j].Attrs, "wedding_date")).Sort()
		})
		sort.SliceStable(p.Places, func(i, j int) bool { return indexOf(placeRels, p.Places[i].Rel) < indexOf(placeRels, p.Places[j].Rel) })
	}
	sortPeople(f.People)
	return f
}

func contains(list []*Person, p *Person) bool {
	for _, x := range list {
		if x == p {
			return true
		}
	}
	return false
}

func hasPartner(p, q *Person) bool {
	for _, x := range p.Partners {
		if x.With == q {
			return true
		}
	}
	return false
}

func appendEntry(list []*Entry, e *Entry) []*Entry {
	for _, x := range list {
		if x == e {
			return list
		}
	}
	return append(list, e)
}

func indexOf(list []string, s string) int {
	for i, x := range list {
		if x == s {
			return i
		}
	}
	return len(list)
}

func sortPeople(list []*Person) {
	sort.SliceStable(list, func(i, j int) bool {
		if a, b := list[i].Birth.Sort(), list[j].Birth.Sort(); a != b {
			return a < b
		}
		return list[i].Name < list[j].Name
	})
}

// Find returns a person by slug, id or name.
func (f *Family) Find(ref string) *Person {
	ref = strings.TrimPrefix(strings.TrimSpace(ref), "@")
	if p := f.BySlug[ref]; p != nil {
		return p
	}
	for _, p := range f.People {
		if p.ID == ref || strings.EqualFold(p.Name, ref) {
			return p
		}
	}
	return nil
}

// Siblings are people with a shared parent and those linked with sibling_of.
func (f *Family) Siblings(p *Person) []*Person {
	var out []*Person
	for _, par := range p.Parents {
		for _, c := range par.Children {
			if c != p && !contains(out, c) {
				out = append(out, c)
			}
		}
	}
	for _, s := range p.Siblings {
		if !contains(out, s) {
			out = append(out, s)
		}
	}
	sortPeople(out)
	return out
}

// HalfSibling tells whether s shares only some of p's known parents.
func HalfSibling(p, s *Person) bool {
	if len(p.Parents) < 2 || len(s.Parents) < 2 {
		return false
	}
	shared := 0
	for _, a := range p.Parents {
		if contains(s.Parents, a) {
			shared++
		}
	}
	return shared == 1
}

// PlaceOf returns the place of an event (born_in …), nil if unknown.
func (p *Person) PlaceOf(rel string) *PlaceRef {
	for i := range p.Places {
		if p.Places[i].Rel == rel {
			return &p.Places[i]
		}
	}
	return nil
}

// Given are the given names, else the call name.
func (p *Person) Given() string {
	if g := attr(p.Entity, "given_names"); g != "" {
		return g
	}
	return attr(p.Entity, "call_name")
}

// Surname is the current surname, else the birth name.
func (p *Person) Surname() string {
	if s := attr(p.Entity, "surname"); s != "" {
		return s
	}
	return attr(p.Entity, "birth_name")
}

// DisplayName is the name with the birth name when it differs
// ("Anna Müller geb. Schmidt", "Anna Müller (born Schmidt)").
func (p *Person) DisplayName(lang string) string {
	name := strings.TrimSpace(p.Given() + " " + p.Surname())
	if name == "" {
		name = p.Name
	}
	if bn := attr(p.Entity, "birth_name"); bn != "" && !strings.EqualFold(bn, p.Surname()) {
		if lang == "de" {
			name += " geb. " + bn
		} else {
			name += " (born " + bn + ")"
		}
	}
	return name
}

// Life is "1850–1912", "* 1850", "† 1912" for short labels.
func (p *Person) Life() string {
	b, d := p.Birth.Short(), p.Death.Short()
	if b == "" && p.Baptism.Known() {
		b = "~" + fmt.Sprint(p.Baptism.Year)
	}
	if d == "" && p.Burial.Known() {
		d = "~" + fmt.Sprint(p.Burial.Year)
	}
	switch {
	case b != "" && d != "":
		return b + "–" + d
	case b != "":
		return "* " + b
	case d != "":
		return "† " + d
	}
	return ""
}

// PlaceName is the place with its district ("Kirchheim unter Teck, Landkreis
// Esslingen"), and the name at the time when it differs.
func PlaceName(e *Entry, lang string) string {
	if e == nil {
		return ""
	}
	s := e.Name
	if d := attr(e.Entity, "district"); d != "" {
		s += ", " + d
	}
	if h := attr(e.Entity, "historical_names"); h != "" {
		if lang == "de" {
			s += " (damals " + h + ")"
		} else {
			s += " (then " + h + ")"
		}
	}
	return s
}
