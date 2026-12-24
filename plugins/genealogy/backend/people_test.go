package main

import (
	"testing"

	"github.com/phoedox/phoedox-sdk/go/pdk"
)

func TestPeopleAndSources(t *testing.T) {
	rel := func(slug, given, surname, born string) pdk.Entity {
		return pdk.Entity{ID: slug, Kind: kindRelative, Slug: slug, Name: given + " " + surname,
			Attrs: map[string]any{"given_names": given, "surname": surname, "birth_date": born}}
	}
	g := pdk.Subgraph{
		Entities: []pdk.Entity{
			rel("otto-weber", "Otto", "Weber", "1901"), rel("anna-mueller", "Anna", "Müller", "1930"), rel("emil-mueller", "Emil", "Müller", "1925"),
			{ID: "kb", Kind: kindSource, Slug: "kirchenbuch", Name: "Kirchenbuch Musterdorf", Attrs: map[string]any{"source_type": "church_book", "reference": "Taufen 1925–1935"}},
			{ID: "ap", Kind: kindSource, Slug: "ahnenpass", Name: "Ahnenpass"},
		},
		Edges: []pdk.Edge{
			{ID: "1", From: "anna-mueller", Rel: relDocumented, To: "kb"},
			{ID: "2", From: "emil-mueller", Rel: relDocumented, To: "kb"},
		},
	}
	f := BuildFamily(g)
	ps := AllPeople(f, "en")
	if len(ps) != 3 || ps[0].Slug != "anna-mueller" || ps[1].Slug != "emil-mueller" || ps[2].Slug != "otto-weber" || ps[0].Surname != "Müller" {
		t.Fatalf("people: %+v", ps)
	}
	ss := ListSources(f, "en")
	if len(ss) != 2 || ss[0].Slug != "ahnenpass" || len(ss[0].People) != 0 || ss[1].Type != "church_book" || len(ss[1].People) != 2 {
		t.Fatalf("sources: %+v", ss)
	}
}
