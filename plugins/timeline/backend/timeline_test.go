package main

import (
	"strings"
	"testing"
	"time"
)

const sample = `title: Our house
2019-05 Moved in
  Two rooms, garden, **small** basement.
2021-03-01 – 2021-06-30 Garage converted [green]
  Own circuit for the [[homelab]].
2024 Solar panels on the roof [yellow]
1.9.2022 - today Night shift for @nas backups [purple]`

func TestParse(t *testing.T) {
	tl, ps := Parse(sample)
	if len(ps) > 0 {
		t.Fatal(ps)
	}
	if tl.Title != "Our house" || tl.Layout != "vertical" || len(tl.Events) != 4 {
		t.Fatalf("%+v", tl)
	}
	titles := []string{}
	for _, e := range tl.Events {
		titles = append(titles, e.Title)
	}
	if strings.Join(titles, "|") != "Moved in|Garage converted|Night shift for @nas backups|Solar panels on the roof" {
		t.Fatalf("order: %v", titles)
	}
	g := tl.Events[1]
	if g.Color != "green" || g.To == nil || g.To.D != 30 || g.Text != "Own circuit for the [[homelab]]." {
		t.Fatalf("range: %+v", g)
	}
	if n := tl.Events[2]; !n.Open || n.From.D != 1 || n.From.M != 9 {
		t.Fatalf("open: %+v", n)
	}
	if tl.Events[0].Text != "Two rooms, garden, **small** basement." {
		t.Fatalf("text: %q", tl.Events[0].Text)
	}
}

func TestOptionsAndOrder(t *testing.T) {
	tl, ps := Parse("layout: horizontal\ngroup: none\norder: newest\n2020 A\n2022 B\n2021 C")
	if len(ps) > 0 || tl.Layout != "horizontal" || tl.Group != "none" || tl.Events[0].Title != "B" || tl.Events[2].Title != "A" {
		t.Fatalf("%v %+v", ps, tl)
	}
}

func TestProblems(t *testing.T) {
	for src, want := range map[string]string{
		"":                         "no events",
		"Moved in":                 "starts with a date",
		"2024-13 Bad month":        "unknown date",
		"31.2.2024 Bad day":        "unknown date",
		"2024 – 2020 Backwards":    "before the start",
		"layout: diagonal\n2020 A": "vertical or horizontal",
	} {
		_, ps := Parse(src)
		if len(ps) == 0 || !strings.Contains(ps[0].Message, want) {
			t.Errorf("%q: %v", src, ps)
		}
	}
	var b strings.Builder
	for i := 0; i <= MaxEvents; i++ {
		b.WriteString("2020 x\n")
	}
	if _, ps := Parse(b.String()); len(ps) == 0 {
		t.Error("too many events")
	}
}

func TestDates(t *testing.T) {
	for in, want := range map[string]string{"2024": "2024", "2024-05": "May 2024", "2024-05-17": "17 May 2024", "17.5.2024": "17 May 2024", "5.2024": "May 2024"} {
		d, ok := ParseDate(in)
		if !ok || FormatDate(d, "en") != want {
			t.Errorf("%s: %v %q", in, ok, FormatDate(d, "en"))
		}
	}
	d, _ := ParseDate("2024-03-02")
	if FormatDate(d, "de-DE") != "2. März 2024" {
		t.Error(FormatDate(d, "de"))
	}
}

func TestSVG(t *testing.T) {
	tl, _ := Parse(sample)
	v := SVG(tl, 720, "de")
	for _, want := range []string{"<svg", "Our house", "Garage converted", "2021", "Own circuit for the homelab.", "var(--tc-green)", "small basement"} {
		if !strings.Contains(v, want) {
			t.Errorf("vertical lacks %q", want)
		}
	}
	if strings.Contains(v, "[[") || strings.Contains(v, "**") {
		t.Error("markdown marks in the SVG")
	}
	tl.Layout = "horizontal"
	h := SVG(tl, 720, "en")
	if !strings.Contains(h, "<rect") || !strings.Contains(h, "Solar panels on the roof") || !strings.Contains(h, "May 2019") {
		t.Errorf("horizontal: %s", h[:200])
	}
	one, _ := Parse("2024-01-01 Only one")
	one.Layout = "horizontal"
	if s := SVG(one, 400, "en"); strings.Contains(s, "NaN") || strings.Contains(s, "Inf") {
		t.Error("single event breaks the axis")
	}
	if s := SVG(tl, 720, "en"); strings.Contains(s, "<script") {
		t.Error("unexpected markup")
	}
	x, _ := Parse("2024 <script>alert(1)</script>")
	if s := SVG(x, 720, "en"); strings.Contains(s, "<script") {
		t.Error("title not escaped")
	}
}

func TestFromGraph(t *testing.T) {
	entries := []GraphEntry{
		{Kind: "contract", Slug: "fibre", Name: "Fibre contract", Attrs: map[string]any{"start": "2022-09-01", "end": "2026-08-31", "cancel_by": "2026-05-31", "provider": "Netco", "price": 39.9}},
		{Kind: "contract", Slug: "power", Name: "Power", Attrs: map[string]any{"start": "2023-01-01T00:00:00Z"}},
		{Kind: "device", Slug: "nas", Name: "NAS", Attrs: map[string]any{"warranty_until": "2027-03", "bought": "2024-03-02"}},
		{Kind: "room", Slug: "kitchen", Name: "Kitchen", Attrs: map[string]any{"painted": "2020-04-01"}},
	}
	today := time.Date(2026, 6, 15, 10, 0, 0, 0, time.UTC)

	// a kind: every date attribute; an attribute: just that one, with a colour
	tl, ps := Parse("from: contract\nfrom: device.warranty_until [red]\n2019-05 Moved in")
	if c, _ := Parse("from: contract.cancel_by [red], device [orange], room"); c.Sources[0].Color != "red" || c.Sources[0].Attr != "cancel_by" || c.Sources[1].Color != "orange" || c.Sources[2].Color != "" {
		t.Fatalf("colours per source: %+v", c.Sources)
	}
	if len(ps) > 0 {
		t.Fatal(ps)
	}
	Expand(tl, entries, today)
	got := []string{}
	for _, e := range tl.Events {
		got = append(got, e.Title+"@"+e.Entry)
	}
	want := "Moved in@|Fibre contract – start@fibre|Power – start@power|Fibre contract – cancel by@fibre|Fibre contract – end@fibre|NAS – warranty until@nas"
	if strings.Join(got, "|") != want {
		t.Fatalf("events:\n%s\nwant\n%s", strings.Join(got, "|"), want)
	}
	if tl.Events[len(tl.Events)-1].Color != "red" || tl.Events[len(tl.Events)-1].From.Prec != 2 {
		t.Fatalf("attribute event: %+v", tl.Events[len(tl.Events)-1])
	}

	// a range from two attributes; only future
	tl, _ = Parse("only: future\nfrom: contract.start .. contract.end, device")
	Expand(tl, entries, today)
	got = got[:0]
	for _, e := range tl.Events {
		got = append(got, e.Title)
	}
	if strings.Join(got, "|") != "Fibre contract|NAS – warranty until" {
		t.Fatalf("range/future: %v", got)
	}
	if tl.Events[0].To == nil || tl.Events[0].To.Y != 2026 {
		t.Fatalf("range: %+v", tl.Events[0])
	}

	// nothing found: a picture that says so, no error
	tl, ps = Parse("from: car\nlayout: horizontal")
	if len(ps) > 0 {
		t.Fatal(ps)
	}
	Expand(tl, entries, today)
	if s := SVG(tl, 600, "de"); !strings.Contains(s, "Keine Daten") {
		t.Fatal(s)
	}
	if k := tl.Kinds(); len(k) != 1 || k[0] != "car" {
		t.Fatal(k)
	}
}

func TestFromProblems(t *testing.T) {
	for src, want := range map[string]string{
		"from: contract.start .. device.end": "same kind",
		"from: contract..":                   "same kind",
		"from: a.b.c":                        "from takes",
		"only: soon\nfrom: contract":         "future or past",
	} {
		if _, ps := Parse(src); len(ps) == 0 || !strings.Contains(ps[0].Message, want) {
			t.Errorf("%q: %v", src, ps)
		}
	}
}
