package main

import (
	"fmt"
	"strings"

	"github.com/phoedox/phoedox-sdk/go/pdk"
)

// Kinds and relations of the plugin (see the manifest).
const (
	KindRequirement = "requirement"
	KindRegulation  = "regulation"

	RelRequirementOf = "requirement_of" // requirement -> regulation
	RelSatisfies     = "satisfies"      // anything (a process step, a service …) -> requirement
)

// Requirement is one requirement from a table or a document.
type Requirement struct {
	Number   string `json:"number,omitempty"`
	Title    string `json:"title,omitempty"`
	Text     string `json:"text,omitempty"`
	Source   string `json:"source,omitempty"`
	Location string `json:"location,omitempty"`
	Level    string `json:"level,omitempty"`
	Category string `json:"category,omitempty"`
	Status   string `json:"status,omitempty"`
}

// Level spellings, normalised to must, should and may.
var levels = map[string]string{
	"must": "must", "muss": "must", "müssen": "must", "shall": "must", "mandatory": "must", "required": "must", "pflicht": "must",
	"verpflichtend": "must", "high": "must", "hoch": "must", "m": "must", "a": "must", "1": "must",
	"should": "should", "soll": "should", "sollte": "should", "sollen": "should", "recommended": "should", "empfohlen": "should",
	"medium": "should", "mittel": "should", "s": "should", "b": "should", "2": "should",
	"may": "may", "kann": "may", "können": "may", "optional": "may", "could": "may", "low": "may", "niedrig": "may", "c": "may", "3": "may",
}

// NormLevel maps a level as written to must, should or may ("" if unknown).
func NormLevel(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	if l, ok := levels[s]; ok {
		return l
	}
	for _, w := range strings.FieldsFunc(s, func(r rune) bool { return r == ' ' || r == '/' || r == '-' || r == '(' || r == ')' }) {
		if l, ok := levels[w]; ok {
			return l
		}
	}
	return ""
}

// clean drops empty and doubled requirements and fills the title.
func clean(in []Requirement, source string) []Requirement {
	var out []Requirement
	seen := map[string]bool{}
	for _, r := range in {
		r.Number, r.Title, r.Text = strings.TrimSpace(r.Number), strings.Join(strings.Fields(r.Title), " "), strings.TrimSpace(r.Text)
		if r.Text == "" && r.Title == "" {
			continue
		}
		if r.Source == "" {
			r.Source = source
		}
		if r.Title == "" {
			r.Title = shortTitle(r.Text)
		}
		if l := NormLevel(r.Level); l != "" || r.Level == "" {
			r.Level = l
		}
		key := strings.ToLower(r.Source + "|" + r.Number + "|" + r.Title)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, r)
	}
	return out
}

// shortTitle is the first sentence of a text, at most 80 characters.
func shortTitle(text string) string {
	t := strings.Join(strings.Fields(text), " ")
	if i := strings.IndexAny(t, ".;:"); i > 20 {
		t = t[:i]
	}
	if r := []rune(t); len(r) > 80 {
		t = strings.TrimSpace(string(r[:79])) + "…"
	}
	return t
}

// Plan turns requirements into entries: one regulation per source and one
// requirement per row or clause. Slugs come from the source and the number
// (or the title), so a second import updates the same entries.
func Plan(reqs []Requirement) *pdk.GraphOps {
	ops := &pdk.GraphOps{}
	regs := map[string]string{}
	used := map[string]bool{}
	unique := func(base string) string {
		s := Slugify(base)
		if s == "" {
			s = "requirement"
		}
		cand := s
		for i := 2; used[cand]; i++ {
			cand = fmt.Sprintf("%s-%d", s, i)
		}
		used[cand] = true
		return cand
	}
	for _, r := range reqs {
		if r.Source != "" && regs[r.Source] == "" {
			regs[r.Source] = unique(r.Source)
			ops.UpsertNamed(KindRegulation, regs[r.Source], r.Source, map[string]any{})
		}
	}
	for _, r := range reqs {
		key := r.Number
		if key == "" {
			key = r.Title
		}
		prefix := r.Source
		if p := Slugify(r.Source); len(p) > 24 {
			prefix = abbreviate(r.Source)
		}
		slug := unique(prefix + " " + key)
		attrs := map[string]any{}
		set := func(k, v string) {
			if v != "" {
				attrs[k] = v
			}
		}
		set("number", r.Number)
		set("text", r.Text)
		set("source", r.Source)
		set("location", r.Location)
		set("level", r.Level)
		set("category", r.Category)
		set("status", r.Status)
		name := r.Title
		if r.Number != "" && !strings.Contains(name, r.Number) {
			name = r.Number + " " + name
		}
		ops.UpsertNamed(KindRequirement, slug, name, attrs)
		if reg := regs[r.Source]; reg != "" {
			ops.Link(slug, RelRequirementOf, reg, nil)
		}
	}
	return ops
}

// abbreviate shortens a long source name for slugs: initials of its words
// plus numbers ("Verordnung über Medizinprodukte 2017/745" → vum-2017-745).
func abbreviate(s string) string {
	var b strings.Builder
	for _, w := range strings.Fields(s) {
		r := []rune(w)
		if len(r) == 0 {
			continue
		}
		if r[0] >= '0' && r[0] <= '9' {
			b.WriteString(" " + w + " ")
			continue
		}
		b.WriteRune(r[0])
	}
	return b.String()
}

// translit spells common letters with accents in plain letters (German
// umlauts as ae, oe, ue like Phoedox does).
var translit = strings.NewReplacer("ä", "ae", "ö", "oe", "ü", "ue", "ß", "ss", "§", " ", "æ", "ae", "ø", "o", "œ", "oe",
	"á", "a", "à", "a", "â", "a", "é", "e", "è", "e", "ê", "e", "ë", "e", "í", "i", "î", "i", "ó", "o", "ô", "o", "ú", "u", "û", "u", "ñ", "n", "ç", "c")

// Slugify makes an entry slug.
func Slugify(s string) string {
	s = translit.Replace(strings.ToLower(s))
	var b strings.Builder
	dash := false
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			dash = false
		} else if !dash && b.Len() > 0 {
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

// FromTable reads requirements from a table.
func FromTable(t Table, cols Columns, source string) []Requirement {
	var out []Requirement
	for _, row := range t.Rows {
		out = append(out, Requirement{
			Number: cols.get(row, "number"), Title: cols.get(row, "title"), Text: cols.get(row, "text"),
			Source: cols.get(row, "source"), Location: cols.get(row, "location"), Level: cols.get(row, "level"),
			Category: cols.get(row, "category"), Status: cols.get(row, "status"),
		})
	}
	return clean(out, source)
}
