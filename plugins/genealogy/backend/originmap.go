package main

import (
	"encoding/json"
	"fmt"
	"math"
	"net/url"
	"sort"
	"strconv"
	"strings"

	"github.com/phoedox/phoedox-sdk/go/pdk"
)

// The origin map (view map of the ```familytree block, ADR-0116): where a
// person's ancestors came from and how their families met. Each ancestor
// stands at their birth place (else baptism, residence, death), lines run
// from the parents' places to the child's, coloured by the family line of
// a grandparent (or parent, great-grandparent).

// MapData is the origin map of a person.
type MapData struct {
	Root        string      `json:"root"`
	Name        string      `json:"name"`
	Generations int         `json:"generations"`
	People      []MapPerson `json:"people"`
	// Links run from a parent to the child.
	Links []MapLink `json:"links"`
	// Lines are the family lines the colours stand for, oldest side first.
	Lines  []MapLine  `json:"lines"`
	Places []MapPlace `json:"places"`
	// Missing are places of these people without coordinates.
	Missing []MapPlace `json:"missing"`
	// NoPlace counts people without any place.
	NoPlace int `json:"noPlace"`
}

// MapPerson is an ancestor on the map.
type MapPerson struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Life string `json:"life,omitempty"`
	Sex  string `json:"sex,omitempty"`
	Gen  int    `json:"gen"`
	// Line is the index in Lines, -1 for the person and the generations
	// before the lines split.
	Line int `json:"line"`
	// Place is the slug of the place on the map ("" when unknown); Kind says
	// which event it is (birth, baptism, residence, death).
	Place string `json:"place,omitempty"`
	Kind  string `json:"kind,omitempty"`
}

// MapLink is a parent → child line.
type MapLink struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// MapLine is a family line: named after the ancestor it starts with.
type MapLine struct {
	Label  string `json:"label"`
	Person string `json:"person"`
}

// MapPlace is a place with its coordinates and how many people stand there.
type MapPlace struct {
	Slug  string  `json:"slug"`
	Name  string  `json:"name"`
	Label string  `json:"label,omitempty"`
	Lat   float64 `json:"lat,omitempty"`
	Lon   float64 `json:"lon,omitempty"`
	N     int     `json:"n"`
}

// placeCoords reads lat and lon (or lng) of a place.
func placeCoords(e *Entry) (lat, lon float64, ok bool) {
	if e == nil {
		return 0, 0, false
	}
	la, err1 := strconv.ParseFloat(strings.TrimSpace(attr(e.Entity, "lat")), 64)
	lo := attr(e.Entity, "lon")
	if lo == "" {
		lo = attr(e.Entity, "lng")
	}
	ln, err2 := strconv.ParseFloat(strings.TrimSpace(lo), 64)
	if err1 != nil || err2 != nil || math.Abs(la) > 90 || math.Abs(ln) > 180 || la == 0 && ln == 0 {
		return 0, 0, false
	}
	return la, ln, true
}

// originPlace is where a person stands on the map.
func originPlace(p *Person) (*Entry, string) {
	for _, r := range []struct{ rel, kind string }{{relBorn, "birth"}, {relBaptized, "baptism"}, {relLived, "residence"}, {relDied, "death"}} {
		if pl := p.PlaceOf(r.rel); pl != nil && pl.Place != nil {
			return pl.Place, r.kind
		}
	}
	return nil, ""
}

// birthParents are the (at most two) parents by birth, father first.
func birthParents(p *Person) []*Person {
	var out []*Person
	for _, q := range parentsOrdered(p) {
		if p.RelTo(q) == "" {
			out = append(out, q)
		}
	}
	if len(out) > 2 {
		out, _ = mainParents(p, out)
	}
	return orderBySex(out)
}

// familyName is the name a family line is known by: the birth name, else
// the surname, else the name.
func familyName(p *Person) string {
	if bn := attr(p.Entity, "birth_name"); bn != "" {
		return bn
	}
	if s := p.Surname(); s != "" {
		return s
	}
	return p.Name
}

// OriginMap collects the ancestors of root up to gens generations; the
// colours follow the lines that start depth generations up (1 parents, 2
// grandparents, 3 great-grandparents).
func OriginMap(f *Family, root *Person, gens, depth int, pv Privacy, lang string) MapData {
	gens = min(max(gens, 1), 12)
	depth = min(max(depth, 1), 3)
	m := MapData{Root: root.Slug, Name: root.DisplayName(lang), Generations: gens, People: []MapPerson{}, Links: []MapLink{}, Lines: []MapLine{}, Places: []MapPlace{}, Missing: []MapPlace{}}
	type item struct {
		p         *Person
		gen, line int
	}
	seen := map[*Person]bool{root: true}
	queue := []item{{root, 0, -1}}
	places := map[string]*MapPlace{}
	var order []string
	ids := map[*Person]string{}
	anon := 0
	for len(queue) > 0 {
		it := queue[0]
		queue = queue[1:]
		p := it.p
		mp := MapPerson{Gen: it.gen, Line: it.line}
		if pv.Anonymous(p) {
			anon++
			mp.ID = fmt.Sprintf("~%d", anon)
			mp.Name = map[bool]string{true: "Lebende Person", false: "Living person"}[lang == "de"]
		} else {
			mp.ID, mp.Name, mp.Life, mp.Sex = p.Slug, p.DisplayName(lang), p.Life(), attr(p.Entity, "sex")
			if e, kind := originPlace(p); e != nil {
				mp.Place, mp.Kind = e.Slug, kind
				pl := places[e.Slug]
				if pl == nil {
					pl = &MapPlace{Slug: e.Slug, Name: e.Name, Label: PlaceName(e, lang)}
					pl.Lat, pl.Lon, _ = placeCoords(e)
					places[e.Slug] = pl
					order = append(order, e.Slug)
				}
				pl.N++
			} else {
				m.NoPlace++
			}
		}
		ids[p] = mp.ID
		m.People = append(m.People, mp)
		if it.gen >= gens {
			continue
		}
		for _, par := range birthParents(p) {
			// Ids are known once the parent is visited; resolved below.
			m.Links = append(m.Links, MapLink{From: "@" + par.Slug, To: mp.ID})
			if seen[par] {
				continue // pedigree collapse: the ancestor is on the map already
			}
			seen[par] = true
			line := it.line
			if it.gen+1 == depth {
				line = len(m.Lines)
				label := familyName(par)
				if pv.Anonymous(par) {
					label = ""
				}
				m.Lines = append(m.Lines, MapLine{Label: label, Person: par.Slug})
			}
			queue = append(queue, item{par, it.gen + 1, line})
		}
	}
	// Links were written before the parents had ids.
	for i := range m.Links {
		if s, ok := strings.CutPrefix(m.Links[i].From, "@"); ok {
			if p := f.BySlug[s]; p != nil {
				m.Links[i].From = ids[p]
			}
		}
	}
	for _, s := range order {
		pl := places[s]
		if pl.Lat == 0 && pl.Lon == 0 {
			m.Missing = append(m.Missing, *pl)
		} else {
			m.Places = append(m.Places, *pl)
		}
	}
	sort.SliceStable(m.Missing, func(i, j int) bool { return m.Missing[i].N > m.Missing[j].N })
	return m
}

// GeoResult is the answer of genealogy.geocode for one place.
type GeoResult struct {
	Slug  string  `json:"slug"`
	Name  string  `json:"name"`
	Found bool    `json:"found"`
	Lat   float64 `json:"lat,omitempty"`
	Lon   float64 `json:"lon,omitempty"`
	// Match is how OpenStreetMap names the place it found.
	Match string `json:"match,omitempty"`
}

// nominatim is the OpenStreetMap search the plugin may ask (net:fetch).
const nominatim = "https://nominatim.openstreetmap.org/search"

// Geocode looks a place up in OpenStreetMap (Nominatim) by today's name,
// district, state and country and stores lat and lon on it. One place per
// call: the web app asks one after another, at most one a second, as
// Nominatim's usage policy asks.
func Geocode(h Host, f *Family, slug, lg string) (GeoResult, error) {
	e := f.bySlugE[strings.TrimPrefix(slug, "@")]
	if e == nil || e.Kind != kindPlace {
		return GeoResult{}, fmt.Errorf("no place %q", slug)
	}
	r := GeoResult{Slug: e.Slug, Name: e.Name}
	if la, lo, ok := placeCoords(e); ok {
		r.Found, r.Lat, r.Lon = true, la, lo
		return r, nil
	}
	join := func(parts ...string) string {
		var out []string
		for _, p := range parts {
			if p = strings.TrimSpace(p); p != "" {
				out = append(out, p)
			}
		}
		return strings.Join(out, ", ")
	}
	name := strings.TrimSpace(strings.TrimSuffix(e.Name, "(aufgelassen)"))
	queries := []string{join(name, attr(e.Entity, "district"), attr(e.Entity, "state"), attr(e.Entity, "country")), join(name, attr(e.Entity, "country"))}
	for i, q := range queries {
		if q == "" || i > 0 && q == queries[0] {
			continue
		}
		res, err := h.Fetch(pdk.FetchRequest{URL: nominatim + "?format=jsonv2&limit=1&accept-language=" + url.QueryEscape(lg) + "&q=" + url.QueryEscape(q),
			Headers: map[string]string{"User-Agent": "Phoedox-Genealogy-Plugin (https://phoedox.com)", "Accept": "application/json"}})
		if err != nil {
			return r, err
		}
		if res.Status != 200 {
			return r, fmt.Errorf("OpenStreetMap answered %d", res.Status)
		}
		var hits []struct {
			Lat, Lon    string
			DisplayName string `json:"display_name"`
		}
		if json.Unmarshal([]byte(res.Body), &hits) != nil || len(hits) == 0 {
			continue
		}
		la, err1 := strconv.ParseFloat(hits[0].Lat, 64)
		lo, err2 := strconv.ParseFloat(hits[0].Lon, 64)
		if err1 != nil || err2 != nil {
			continue
		}
		la, lo = math.Round(la*1e5)/1e5, math.Round(lo*1e5)/1e5
		ops := &pdk.GraphOps{Ops: []pdk.GraphOp{{Op: "upsert", Kind: kindPlace, ID: e.Slug, Attrs: map[string]any{"lat": la, "lon": lo, "geo_source": "OpenStreetMap: " + hits[0].DisplayName}}}}
		if _, err := h.Apply(ops); err != nil {
			return r, err
		}
		r.Found, r.Lat, r.Lon, r.Match = true, la, lo, hits[0].DisplayName
		return r, nil
	}
	return r, nil
}
