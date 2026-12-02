package main

import (
	"strings"
	"testing"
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
		"":                        "no events",
		"Moved in":                "starts with a date",
		"2024-13 Bad month":       "unknown date",
		"31.2.2024 Bad day":       "unknown date",
		"2024 – 2020 Backwards":   "before the start",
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
