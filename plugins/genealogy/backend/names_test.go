package main

import (
	"reflect"
	"strings"
	"testing"
)

func TestParseSurnames(t *testing.T) {
	cases := map[string][]NameUse{
		"Huber (married to @josef-huber, 1921–1934); Weber (name change, from 1950)": {
			{Name: "Huber", Kind: "married", Partner: "@josef-huber", From: "1921", To: "1934"},
			{Name: "Weber", Kind: "change", From: "1950"},
		},
		"Huber (verheiratet mit Josef Huber, 1921-1934)":        {{Name: "Huber", Kind: "married", Partner: "Josef Huber", From: "1921", To: "1934"}},
		"Huber (⚭ @josef-huber, ab 12.05.1921, nach dem Krieg)": {{Name: "Huber", Kind: "married", Partner: "@josef-huber", From: "12.05.1921", Note: "nach dem Krieg"}},
		"Huber; Weber":             {{Name: "Huber"}, {Name: "Weber"}},
		"Graf (adopted, bis 1960)": {{Name: "Graf", Kind: "adoption", To: "1960"}},
		"Huber (mit @josef-huber)": {{Name: "Huber", Partner: "@josef-huber"}},
		"  ; ":                     nil,
	}
	for in, want := range cases {
		if got := ParseSurnames(in); !reflect.DeepEqual(got, want) {
			t.Errorf("%q:\n got %+v\nwant %+v", in, got, want)
		}
	}
}

func TestSurnamesRoundTrip(t *testing.T) {
	ns := []NameUse{
		{Name: "Huber", Kind: "married", Partner: "@josef-huber", From: "1921", To: "1934"},
		{Name: "Weber", Kind: "change", From: "1950", Note: "by deed"},
		{Name: "Graf", Partner: "@karl-graf"},
		{Name: "Kurz", Kind: "alias"},
		{Name: "Lang", To: "1960"},
	}
	s := FormatSurnames(ns)
	if s != "Huber (married to @josef-huber, 1921–1934); Weber (name change, from 1950, by deed); Graf (with @karl-graf); Kurz (alias); Lang (until 1960)" {
		t.Fatalf("format: %s", s)
	}
	if got := ParseSurnames(s); !reflect.DeepEqual(got, ns) {
		t.Fatalf("round trip:\n got %+v\nwant %+v", got, ns)
	}
}

func TestMergeSurnames(t *testing.T) {
	old := ParseSurnames("Weber (from 1950); Huber (married)")
	got := MergeSurnames(old, []NameUse{{Name: "huber", Partner: "@josef-huber", From: "1921"}, {Name: "Kern", From: "1936"}})
	want := "Huber (married to @josef-huber, from 1921); Kern (from 1936); Weber (from 1950)"
	if s := FormatSurnames(got); s != want {
		t.Fatalf("got  %s\nwant %s", s, want)
	}
}

func TestNameLineUsesTheMarriage(t *testing.T) {
	anna := &Person{Name: "Anna Weber"}
	anna.Entity.Attrs = map[string]any{"given_names": "Anna", "surname": "Weber", "birth_name": "Kern", "surnames": "Huber (verheiratet mit Josef Huber)"}
	josef := &Person{Name: "Josef Huber", Slug: "josef-huber"}
	josef.Entity.Attrs = map[string]any{"given_names": "Josef", "surname": "Huber"}
	anna.Partners = []Partnership{{With: josef, Attrs: map[string]any{"wedding_date": "1921-05-12", "divorce_date": "1934"}}}
	n := anna.Surnames()[0]
	if anna.partnerOf(n) != josef {
		t.Fatal("partner by name not found")
	}
	if got := anna.NameLine(nil, n, "en"); got != "Huber · married to Josef Huber · 12 May 1921–1934" {
		t.Fatalf("got %q", got)
	}
	if got := anna.AllSurnames(); !reflect.DeepEqual(got, []string{"Kern", "Huber", "Weber"}) {
		t.Fatalf("all: %v", got)
	}
}

// Further surnames through add_family, find, the profile, the card and GEDCOM.
func TestFurtherSurnamesEndToEnd(t *testing.T) {
	h := &fakeHost{}
	in := map[string]any{
		"people": []any{
			map[string]any{"ref": "anna", "given_names": "Anna", "birth_name": "Kern", "surname": "Weber", "sex": "female", "birth": map[string]any{"date": "1899"}, "death": map[string]any{"date": "1975"},
				"surnames": []any{map[string]any{"name": "Huber", "kind": "married", "partner": "josef", "to": "1934"}}},
			map[string]any{"ref": "josef", "given_names": "Josef", "surname": "Huber", "sex": "male", "birth": map[string]any{"date": "1895"}, "death": map[string]any{"date": "1944"}},
		},
		"partners": []any{map[string]any{"a": "anna", "b": "josef", "wedding_date": "1921-05-12"}},
	}
	rep := call(t, h, "genealogy.add_family", in).(Report)
	if len(rep.Problems) != 0 {
		t.Fatalf("add: %+v", rep)
	}
	f, _ := load(h)
	anna := f.Find("anna-weber-1899")
	if anna == nil {
		t.Fatalf("anna missing: %+v", rep)
	}
	if got := attr(anna.Entity, "surnames"); got != "Huber (married to @josef-huber-1895, until 1934)" {
		t.Fatalf("surnames: %q", got)
	}
	// Found by the name she had during the marriage.
	if res := FindPeople(f, "Anna Huber", 10, "en"); len(res) != 1 {
		t.Fatalf("find: %+v", res)
	}
	if prof := Profile(f, anna, 2026, 110, "de"); !strings.Contains(prof, "**Further surnames:** Huber · verheiratet mit Josef Huber · 12. Mai 1921–1934") {
		t.Fatalf("profile:\n%s", prof)
	}
	if c := Card(f, anna, 2026, 110, "en"); len(c.Names) != 3 || c.Names[1].Text != "Huber" || c.Names[1].Label != "married" {
		t.Fatalf("card: %+v", c.Names)
	}
	// A second call only adds what is new, also for a person with nothing else to change.
	rep = call(t, h, "genealogy.add_family", map[string]any{"people": []any{map[string]any{"slug": "anna-weber-1899", "surnames": []any{map[string]any{"name": "Kurz", "kind": "alias"}, map[string]any{"name": "huber", "note": "first marriage"}}}}}).(Report)
	f, _ = load(h)
	if got := attr(f.Find("anna-weber-1899").Entity, "surnames"); got != "Huber (married to @josef-huber-1895, until 1934, first marriage); Kurz (alias)" || len(rep.Updated) != 1 {
		t.Fatalf("merge: %q %+v", got, rep)
	}
	// GEDCOM keeps the order and the details; the partner goes by name.
	out := call(t, h, "genealogy.export_gedcom", map[string]any{}).(string)
	for _, want := range []string{"1 NAME Anna /Kern/", "1 NAME Anna /Huber/\n2 TYPE married\n2 NOTE married to Josef Huber, until 1934, first marriage", "1 NAME Anna /Kurz/\n2 TYPE aka", "1 NAME Anna /Weber/\n2 TYPE married"} {
		if !strings.Contains(out, want) {
			t.Errorf("export lacks %q:\n%s", want, out)
		}
	}
	back, _, err := ImportGEDCOM(out, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range back.People {
		if p.GivenNames != "Anna" {
			continue
		}
		if p.BirthName != "Kern" || p.Surname != "Weber" || len(p.Surnames) != 1 || p.Surnames[0].Partner != "Josef Huber" || p.Surnames[0].To != "1934" || p.OtherNames != "Anna Kurz" {
			t.Fatalf("import: %+v", p)
		}
	}
}

// Several married names in a GEDCOM from another program.
func TestGEDCOMSeveralMarriedNames(t *testing.T) {
	src := "0 HEAD\n0 @I1@ INDI\n1 NAME Maria /Kern/\n1 NAME Maria /Huber/\n2 TYPE married\n1 NAME Maria /Weber/\n2 TYPE MARRIED\n1 NAME Maria /Graf/\n2 TYPE adopted\n0 TRLR\n"
	in, n, err := ImportGEDCOM(src, "")
	if err != nil || n != 1 {
		t.Fatal(err, n)
	}
	p := in.People[0]
	if p.BirthName != "Kern" || p.Surname != "Weber" || FormatSurnames(p.Surnames) != "Huber (married); Graf (adoption)" {
		t.Fatalf("%+v", p)
	}
}
