package main

import (
	"strings"
	"testing"
)

func mapFamily(t *testing.T) *fakeHost {
	h := setup(t)
	pl := func(name string, lat, lon float64) map[string]any {
		m := map[string]any{"name": name, "country": "Deutschland"}
		if lat != 0 {
			m["lat"], m["lon"] = lat, lon
		}
		return m
	}
	pp := func(ref, g, s, sex, b string, place map[string]any) map[string]any {
		p := map[string]any{"ref": ref, "given_names": g, "surname": s, "sex": sex, "birth": map[string]any{"date": b}}
		if place != nil {
			p["birth"].(map[string]any)["place"] = place
		}
		return p
	}
	call(t, h, "genealogy.add_family", map[string]any{
		"people": []map[string]any{
			pp("tom", "Tom", "Aal", "male", "2000", pl("Mittelstadt", 50.0, 10.0)),
			pp("vat", "Udo", "Aal", "male", "1970", pl("Mittelstadt", 50.0, 10.0)),
			pp("mut", "Iris", "Aal", "female", "1972", pl("Nordheim", 53.0, 9.0)),
			pp("gv1", "Karl", "Aal", "male", "1940", pl("Ostdorf", 51.0, 16.0)),
			pp("gm1", "Lina", "Aal", "female", "1942", pl("Ostdorf", 51.0, 16.0)),
			pp("gv2", "Otto", "Brem", "male", "1938", pl("Weststadt", 0, 0)),
			pp("gm2", "Ruth", "Brem", "female", "1941", nil),
		},
		"parents": []map[string]any{{"child": "tom", "parent": "vat"}, {"child": "tom", "parent": "mut"}, {"child": "vat", "parent": "gv1"}, {"child": "vat", "parent": "gm1"},
			{"child": "mut", "parent": "gv2"}, {"child": "mut", "parent": "gm2"}},
	})
	for i := range h.ents {
		if h.ents[i].Slug == "lina-aal-1942" {
			h.ents[i].Attrs["birth_name"] = "Specht"
		}
	}
	return h
}

func TestOriginMap(t *testing.T) {
	h := mapFamily(t)
	m := call(t, h, "genealogy.map", map[string]any{"person": "tom-aal-2000", "lang": "en"}).(MapData)
	if len(m.People) != 7 || len(m.Links) != 6 {
		t.Fatalf("people %d links %d: %+v", len(m.People), len(m.Links), m)
	}
	labels := []string{}
	for _, l := range m.Lines {
		labels = append(labels, l.Label)
	}
	if strings.Join(labels, ",") != "Aal,Specht,Brem,Brem" {
		t.Fatalf("lines: %v", labels)
	}
	line := map[string]int{}
	for _, p := range m.People {
		line[p.ID] = p.Line
	}
	if line["tom-aal-2000"] != -1 || line["udo-aal-1970"] != -1 || line["karl-aal-1940"] != 0 || line["ruth-brem-1941"] != 3 {
		t.Fatalf("line per person: %v", line)
	}
	if m.NoPlace != 1 || len(m.Missing) != 1 || m.Missing[0].Name != "Weststadt" || len(m.Places) != 3 {
		t.Fatalf("places %+v missing %+v noPlace %d", m.Places, m.Missing, m.NoPlace)
	}
	for _, l := range m.Links {
		if strings.HasPrefix(l.From, "@") || l.From == "" {
			t.Fatalf("unresolved link %+v", l)
		}
	}
	// Lines by parents: two colours.
	m2 := call(t, h, "genealogy.map", map[string]any{"person": "tom-aal-2000", "lines": 1}).(MapData)
	if len(m2.Lines) != 2 {
		t.Fatalf("parent lines: %+v", m2.Lines)
	}
	// One generation: the person and the parents.
	m3 := call(t, h, "genealogy.map", map[string]any{"person": "tom-aal-2000", "generations": 1}).(MapData)
	if len(m3.People) != 3 {
		t.Fatalf("one generation: %+v", m3.People)
	}
}

func TestGeocode(t *testing.T) {
	h := mapFamily(t)
	h.fetched = map[string]string{"Weststadt": `[{"lat":"51.23456789","lon":"6.5","display_name":"Weststadt, Kreis West, Deutschland"}]`}
	r := call(t, h, "genealogy.geocode", map[string]any{"place": "weststadt", "lang": "de"}).(GeoResult)
	if !r.Found || r.Lat != 51.23457 || r.Lon != 6.5 || !strings.Contains(r.Match, "Kreis West") {
		t.Fatalf("geocode: %+v", r)
	}
	if len(h.fetches) != 1 || !strings.Contains(h.fetches[0], "nominatim.openstreetmap.org/search") || !strings.Contains(h.fetches[0], "Weststadt") {
		t.Fatalf("fetches: %v", h.fetches)
	}
	m := call(t, h, "genealogy.map", map[string]any{"person": "tom-aal-2000"}).(MapData)
	if len(m.Missing) != 0 || len(m.Places) != 4 {
		t.Fatalf("after geocode: places %+v missing %+v", m.Places, m.Missing)
	}
	// Known coordinates: no second request.
	call(t, h, "genealogy.geocode", map[string]any{"place": "weststadt"})
	if len(h.fetches) != 1 {
		t.Fatalf("asked again: %v", h.fetches)
	}
	// Not found: both queries tried, nothing written.
	r = call(t, h, "genealogy.geocode", map[string]any{"place": "nordheim"}).(GeoResult)
	if !r.Found {
		t.Fatalf("nordheim has coordinates: %+v", r)
	}
}
