package main

import (
	"encoding/csv"
	"fmt"
	"html"
	"sort"
	"strings"

	"github.com/phoedox/phoedox-sdk/go/pdk"
)

// Coverage: which requirements are satisfied by what (entries that link to
// them with satisfies), which are open, which changed since; for a
// regulation, a process (requirements its steps satisfy, and steps
// without any) or everything.

// Covered is one requirement and what satisfies it.
type Covered struct {
	Slug        string   `json:"slug"`
	Number      string   `json:"number,omitempty"`
	Title       string   `json:"title"`
	Level       string   `json:"level,omitempty"`
	Regulation  string   `json:"regulation,omitempty"`
	SatisfiedBy []string `json:"satisfied_by"` // slugs
	Names       []string `json:"-"`
	Changed     bool     `json:"changed,omitempty"`
}

// CoverageReport is the coverage of a scope.
type CoverageReport struct {
	Scope        string    `json:"scope"`
	Requirements []Covered `json:"requirements"`
	Satisfied    int       `json:"satisfied"`
	Open         int       `json:"open"`
	OpenMust     int       `json:"open_must"`
	Changed      int       `json:"changed"`
	// Steps of a process without a requirement (process scope only).
	StepsWithout []string `json:"steps_without,omitempty"`
}

// Coverage computes the coverage of a regulation, a process or all
// requirements (scope empty). level limits to must/should/may.
func Coverage(g pdk.Subgraph, scope, level string) (CoverageReport, error) {
	scope = strings.TrimPrefix(strings.TrimSpace(scope), "@")
	byID := map[string]pdk.Entity{}
	bySlug := map[string]pdk.Entity{}
	for _, e := range g.Entities {
		byID[e.ID] = e
		bySlug[e.Slug] = e
	}
	satisfied := map[string][]pdk.Entity{} // requirement id -> entries
	regOf := map[string]string{}           // requirement id -> regulation id
	stepOf := map[string]string{}          // step id -> process id
	for _, ed := range g.Edges {
		switch ed.Rel {
		case RelSatisfies:
			satisfied[ed.To] = append(satisfied[ed.To], byID[ed.From])
		case RelRequirementOf:
			regOf[ed.From] = ed.To
		case "step_of":
			stepOf[ed.From] = ed.To
		}
	}
	rep := CoverageReport{Scope: scope, Requirements: []Covered{}}
	var inScope func(r pdk.Entity) bool
	switch s, ok := bySlug[scope]; {
	case scope == "":
		inScope = func(pdk.Entity) bool { return true }
	case !ok:
		return rep, fmt.Errorf("no regulation or process %q", scope)
	case s.Kind == KindRegulation:
		inScope = func(r pdk.Entity) bool { return regOf[r.ID] == s.ID }
	case s.Kind == "process":
		mine := map[string]bool{}
		for step, proc := range stepOf {
			if proc == s.ID {
				mine[step] = true
			}
		}
		inScope = func(r pdk.Entity) bool {
			for _, x := range satisfied[r.ID] {
				if mine[x.ID] {
					return true
				}
			}
			return false
		}
		has := map[string]bool{}
		for _, list := range satisfied {
			for _, x := range list {
				has[x.ID] = true
			}
		}
		for step := range mine {
			st := byID[step]
			if !has[step] && !strings.HasSuffix(fmt.Sprint(st.Attrs["step_type"]), "_event") && !strings.HasSuffix(fmt.Sprint(st.Attrs["step_type"]), "_gateway") {
				rep.StepsWithout = append(rep.StepsWithout, st.Slug)
			}
		}
		sort.Strings(rep.StepsWithout)
	default:
		return rep, fmt.Errorf("%q is a %s; give a regulation or a process", scope, s.Kind)
	}
	for _, e := range g.Entities {
		if e.Kind != KindRequirement || !inScope(e) {
			continue
		}
		lv, _ := e.Attrs["level"].(string)
		if level != "" && lv != level {
			continue
		}
		num, _ := e.Attrs["number"].(string)
		st, _ := e.Attrs["status"].(string)
		c := Covered{Slug: e.Slug, Number: num, Title: strings.TrimSpace(strings.TrimPrefix(e.Name, num)), Level: lv, Regulation: byID[regOf[e.ID]].Name, SatisfiedBy: []string{}, Changed: st == "changed"}
		for _, x := range satisfied[e.ID] {
			c.SatisfiedBy = append(c.SatisfiedBy, x.Slug)
			c.Names = append(c.Names, x.Name)
		}
		if len(c.SatisfiedBy) > 0 {
			rep.Satisfied++
		} else {
			rep.Open++
			if lv == "must" {
				rep.OpenMust++
			}
		}
		if c.Changed {
			rep.Changed++
		}
		rep.Requirements = append(rep.Requirements, c)
	}
	sort.SliceStable(rep.Requirements, func(i, j int) bool {
		a, b := rep.Requirements[i], rep.Requirements[j]
		if a.Regulation != b.Regulation {
			return a.Regulation < b.Regulation
		}
		return natLess(a.Number, b.Number)
	})
	return rep, nil
}

// natLess compares numbers like 4.2 and 4.10 the way people count.
func natLess(a, b string) bool {
	ca, cb := chunks(a), chunks(b)
	for i := 0; i < len(ca) && i < len(cb); i++ {
		if ca[i] != cb[i] {
			na, ea := atoi(ca[i])
			nb, eb := atoi(cb[i])
			if ea && eb {
				return na < nb
			}
			return ca[i] < cb[i]
		}
	}
	return len(ca) < len(cb)
}

func chunks(s string) []string {
	var out []string
	cur := ""
	digit := false
	for _, r := range s {
		d := r >= '0' && r <= '9'
		if cur != "" && d != digit {
			out = append(out, cur)
			cur = ""
		}
		cur += string(r)
		digit = d
	}
	if cur != "" {
		out = append(out, cur)
	}
	return out
}

func atoi(s string) (int, bool) {
	n := 0
	for _, r := range s {
		if r < '0' || r > '9' {
			return 0, false
		}
		n = n*10 + int(r-'0')
	}
	return n, s != ""
}

// Markdown is the report as a page: a summary and a table.
func (r CoverageReport) Markdown(title string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n\n", title)
	fmt.Fprintf(&b, "**%d of %d requirements satisfied**, %d open (%d of them must), %d changed since they were linked.\n\n", r.Satisfied, len(r.Requirements), r.Open, r.OpenMust, r.Changed)
	b.WriteString("| Nr. | Requirement | Level | Satisfied by | State |\n|---|---|---|---|---|\n")
	esc := func(s string) string { return strings.ReplaceAll(strings.ReplaceAll(s, "|", "\\|"), "\n", " ") }
	for _, c := range r.Requirements {
		by := "–"
		if len(c.SatisfiedBy) > 0 {
			parts := make([]string, len(c.SatisfiedBy))
			for i, s := range c.SatisfiedBy {
				parts[i] = "@" + s
			}
			by = strings.Join(parts, ", ")
		}
		state := "✅ satisfied"
		switch {
		case c.Changed:
			state = "⚠️ changed – check"
		case len(c.SatisfiedBy) == 0:
			state = "❌ open"
		}
		fmt.Fprintf(&b, "| %s | @%s | %s | %s | %s |\n", esc(c.Number), c.Slug, c.Level, by, state)
	}
	if len(r.StepsWithout) > 0 {
		b.WriteString("\n**Steps without a requirement:** ")
		for i, s := range r.StepsWithout {
			if i > 0 {
				b.WriteString(", ")
			}
			b.WriteString("@" + s)
		}
		b.WriteString("\n")
	}
	return b.String()
}

// CSV is the report for audits and spreadsheets.
func (r CoverageReport) CSV() string {
	var b strings.Builder
	w := csv.NewWriter(&b)
	_ = w.Write([]string{"regulation", "number", "requirement", "level", "satisfied_by", "state"})
	for _, c := range r.Requirements {
		state := "satisfied"
		switch {
		case c.Changed:
			state = "changed"
		case len(c.SatisfiedBy) == 0:
			state = "open"
		}
		_ = w.Write([]string{c.Regulation, c.Number, c.Title, c.Level, strings.Join(c.SatisfiedBy, " "), state})
	}
	w.Flush()
	return b.String()
}

// SVG draws the coverage as a table for the ```coverage block.
func (r CoverageReport) SVG(width int) string {
	if width < 360 {
		width = 360
	}
	const rowH, head = 28, 56
	h := head + rowH*len(r.Requirements) + 12
	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d %d" width="%d" height="%d" font-family="system-ui, sans-serif" font-size="13">`, width, h, width, h)
	pct := 0
	if n := len(r.Requirements); n > 0 {
		pct = r.Satisfied * 100 / n
	}
	fmt.Fprintf(&b, `<text x="0" y="18" font-size="14" font-weight="600" style="fill:var(--fg, #222)">%d of %d satisfied (%d %%)</text>`, r.Satisfied, len(r.Requirements), pct)
	fmt.Fprintf(&b, `<rect x="0" y="28" width="%d" height="8" rx="4" style="fill:var(--surface2, #eee)"/>`, width)
	fmt.Fprintf(&b, `<rect x="0" y="28" width="%d" height="8" rx="4" style="fill:var(--ok, #2e7d32)"/>`, width*pct/100)
	numW, levelW, byW := 90, 60, width/3
	textW := width - numW - levelW - byW - 30
	clip := func(s string, px int) string {
		max := px / 7
		r := []rune(s)
		if len(r) > max && max > 1 {
			return string(r[:max-1]) + "…"
		}
		return s
	}
	for i, c := range r.Requirements {
		y := head + i*rowH
		color, mark := "var(--ok, #2e7d32)", "✓"
		switch {
		case c.Changed:
			color, mark = "var(--warn, #b26a00)", "!"
		case len(c.SatisfiedBy) == 0:
			color, mark = "var(--bad, #c62828)", "✕"
		}
		if i%2 == 0 {
			fmt.Fprintf(&b, `<rect x="0" y="%d" width="%d" height="%d" style="fill:var(--surface2, #f4f4f4)"/>`, y, width, rowH)
		}
		ty := y + 18
		fmt.Fprintf(&b, `<circle cx="10" cy="%d" r="8" style="fill:%s"/><text x="10" y="%d" text-anchor="middle" font-size="11" font-weight="700" fill="#fff">%s</text>`, y+14, color, ty-1, mark)
		fmt.Fprintf(&b, `<text x="26" y="%d" style="fill:var(--muted, #666)">%s</text>`, ty, html.EscapeString(clip(c.Number, numW-6)))
		fmt.Fprintf(&b, `<text x="%d" y="%d" style="fill:var(--fg, #222)">%s</text>`, 26+numW, ty, html.EscapeString(clip(c.Title, textW)))
		fmt.Fprintf(&b, `<text x="%d" y="%d" style="fill:var(--muted, #666)">%s</text>`, 26+numW+textW, ty, html.EscapeString(c.Level))
		by := strings.Join(c.Names, ", ")
		if by == "" {
			by = "–"
		}
		fmt.Fprintf(&b, `<text x="%d" y="%d" style="fill:var(--fg, #222)">%s</text>`, 26+numW+textW+levelW, ty, html.EscapeString(clip(by, byW)))
	}
	b.WriteString(`</svg>`)
	return b.String()
}
