package main

import (
	"regexp"
	"strings"
)

// Further surnames of a relative (ADR-0119). Besides the birth name and the
// current surname a person may have had other surnames: one per marriage, a
// name change, an adoption, an alias. They are kept in the text attribute
// "surnames", oldest first, separated by ';' like occupations, each with the
// reason, the partner and the years in brackets:
//
//	Huber (married to @josef-huber, 1921–1934); Weber (name change, from 1950)
//
// Text keeps the field editable in Phoedox's own form, by AI clients and in
// GEDCOM; the plugin reads it with ParseSurnames.

// NameUse is one further surname.
type NameUse struct {
	Name string `json:"name"`
	// Kind is married, change, adoption or alias (empty: not given).
	Kind string `json:"kind,omitempty"`
	From string `json:"from,omitempty"`
	To   string `json:"to,omitempty"`
	// Partner is "@slug" of the partner it came from, or a name as written.
	Partner string `json:"partner,omitempty"`
	Note    string `json:"note,omitempty"`
}

var nameKinds = []struct{ kind, words string }{
	{"married", "married|marriage|wedding|verheiratet|verh.|verh|heirat|ehe|ehename|ehenamen|⚭|oo|∞"},
	{"change", "name change|change|changed|namensänderung|namensaenderung|geändert|geaendert|änderung"},
	{"adoption", "adoption|adopted|adoptiert|adoptivname"},
	{"alias", "alias|aka|also known as|genannt|auch|called"},
}

// kindOf finds the kind in a part of the brackets ("verheiratet mit X" → married).
func kindOf(part string) (kind, rest string) {
	low := strings.ToLower(part)
	for _, k := range nameKinds {
		for _, w := range strings.Split(k.words, "|") {
			if low == w || strings.HasPrefix(low, w+" ") {
				return k.kind, strings.TrimSpace(part[len(w):])
			}
		}
	}
	return "", part
}

var (
	reDateTok = `(?:\d{1,2}\.\d{1,2}\.\d{3,4}|\d{1,2}\.\d{3,4}|\d{4}-\d{2}(?:-\d{2})?|\d{3,4})`
	reRange   = regexp.MustCompile(`^(?:(?i:from|ab|seit|von)\s+)?(` + reDateTok + `)\s*(?:–|—|-|(?i:to|until|bis))\s*(` + reDateTok + `)$`)
	reFrom    = regexp.MustCompile(`^(?i:from|ab|seit|since|von)\s+(` + reDateTok + `)$`)
	reTo      = regexp.MustCompile(`^(?i:until|to|bis)\s+(` + reDateTok + `)$`)
	reOnly    = regexp.MustCompile(`^(` + reDateTok + `)$`)
	reWith    = regexp.MustCompile(`^(?i:to|with|mit|von)\s+(.+)$`)
)

// ParseSurnames reads the "surnames" attribute.
func ParseSurnames(s string) []NameUse {
	var out []NameUse
	for _, item := range splitTop(s, ';') {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		n := NameUse{Name: item}
		if i := strings.Index(item, "("); i > 0 && strings.HasSuffix(item, ")") {
			n.Name = strings.TrimSpace(item[:i])
			var notes []string
			for _, part := range splitTop(item[i+1:len(item)-1], ',') {
				part = strings.TrimSpace(part)
				if part == "" {
					continue
				}
				if k, rest := kindOf(part); k != "" {
					n.Kind, part = firstNonEmpty(n.Kind, k), rest
					if part == "" {
						continue
					}
				}
				switch m := []string(nil); {
				case strings.HasPrefix(part, "@") && !strings.ContainsAny(part, " "):
					n.Partner = part
				case func() bool { m = reRange.FindStringSubmatch(part); return m != nil }():
					n.From, n.To = m[1], m[2]
				case func() bool { m = reFrom.FindStringSubmatch(part); return m != nil }():
					n.From = m[1]
				case func() bool { m = reTo.FindStringSubmatch(part); return m != nil }():
					n.To = m[1]
				case func() bool { m = reOnly.FindStringSubmatch(part); return m != nil }():
					n.From = m[1]
				case func() bool { m = reWith.FindStringSubmatch(part); return m != nil && n.Partner == "" }():
					n.Partner = strings.TrimSpace(m[1])
				default:
					notes = append(notes, part)
				}
			}
			n.Note = strings.Join(notes, ", ")
		}
		if n.Name != "" {
			out = append(out, n)
		}
	}
	return out
}

// splitTop splits at sep outside brackets.
func splitTop(s string, sep rune) []string {
	var out []string
	depth, start := 0, 0
	for i, r := range s {
		switch {
		case r == '(':
			depth++
		case r == ')' && depth > 0:
			depth--
		case r == sep && depth == 0:
			out = append(out, s[start:i])
			start = i + len(string(r))
		}
	}
	return append(out, s[start:])
}

// String writes one name back in the attribute's form (English words, which
// ParseSurnames reads like the German ones).
func (n NameUse) String() string {
	var parts []string
	kind := map[string]string{"married": "married", "change": "name change", "adoption": "adoption", "alias": "alias"}[n.Kind]
	switch {
	case n.Partner != "" && kind != "":
		parts = append(parts, kind+" to "+n.Partner)
	case n.Partner != "":
		parts = append(parts, "with "+n.Partner)
	case kind != "":
		parts = append(parts, kind)
	}
	switch {
	case n.From != "" && n.To != "":
		parts = append(parts, n.From+"–"+n.To)
	case n.From != "":
		parts = append(parts, "from "+n.From)
	case n.To != "":
		parts = append(parts, "until "+n.To)
	}
	if n.Note != "" {
		parts = append(parts, n.Note)
	}
	if len(parts) == 0 {
		return n.Name
	}
	return n.Name + " (" + strings.Join(parts, ", ") + ")"
}

// FormatSurnames writes the list as the attribute value.
func FormatSurnames(ns []NameUse) string {
	out := make([]string, 0, len(ns))
	for _, n := range ns {
		if strings.TrimSpace(n.Name) != "" {
			out = append(out, n.String())
		}
	}
	return strings.Join(out, "; ")
}

// MergeSurnames adds the new names to the old ones: a name already there
// (same name and partner, or same name without partner) gets the missing
// details, others are appended; the list stays sorted by start where known.
func MergeSurnames(old, add []NameUse) []NameUse {
	out := append([]NameUse(nil), old...)
	for _, n := range add {
		n.Name = strings.TrimSpace(n.Name)
		if n.Name == "" {
			continue
		}
		i := -1
		for j, o := range out {
			if normName(o.Name) == normName(n.Name) && (o.Partner == n.Partner || o.Partner == "" || n.Partner == "") && (o.Kind == n.Kind || o.Kind == "" || n.Kind == "") {
				i = j
				break
			}
		}
		if i < 0 {
			out = append(out, n)
			continue
		}
		o := &out[i]
		o.Kind, o.Partner, o.From, o.To, o.Note = firstNonEmpty(o.Kind, n.Kind), firstNonEmpty(o.Partner, n.Partner), firstNonEmpty(o.From, n.From), firstNonEmpty(o.To, n.To), firstNonEmpty(o.Note, n.Note)
	}
	// Stable sort by start year; names without one keep their place.
	for i := 1; i < len(out); i++ {
		for j := i; j > 0; j-- {
			a, b := ParseDate(out[j-1].From).Year, ParseDate(out[j].From).Year
			if a == 0 || b == 0 || a <= b {
				break
			}
			out[j-1], out[j] = out[j], out[j-1]
		}
	}
	return out
}

// Surnames are the further surnames of a person.
func (p *Person) Surnames() []NameUse { return ParseSurnames(attr(p.Entity, "surnames")) }

// AllSurnames are birth name, further surnames and current surname, without repeats.
func (p *Person) AllSurnames() []string {
	var out []string
	seen := map[string]bool{}
	add := func(s string) {
		if k := normName(s); k != "" && !seen[k] {
			seen[k] = true
			out = append(out, strings.TrimSpace(s))
		}
	}
	add(attr(p.Entity, "birth_name"))
	for _, n := range p.Surnames() {
		add(n.Name)
	}
	add(attr(p.Entity, "surname"))
	return out
}

// partnerOf finds the partner a name came from: "@slug" or a name that matches
// one of the person's partners (f, if given, also finds "@slug" of others).
func (p *Person) partnerOf(n NameUse, f ...*Family) *Person {
	if n.Partner == "" {
		return nil
	}
	ref := strings.TrimPrefix(n.Partner, "@")
	for _, pa := range p.Partners {
		if pa.With.Slug == ref {
			return pa.With
		}
	}
	if len(f) > 0 && f[0] != nil && strings.HasPrefix(n.Partner, "@") {
		if q := f[0].BySlug[ref]; q != nil {
			return q
		}
	}
	want := foldSearch(n.Partner)
	for _, pa := range p.Partners {
		q := pa.With
		if foldSearch(q.Name) == want || foldSearch(q.Given()+" "+q.Surname()) == want {
			return q
		}
	}
	return nil
}

// NameLine describes one surname for people: "Huber · married to Josef Huber · 1921–1934".
func (p *Person) NameLine(f *Family, n NameUse, lang string) string {
	return strings.Join(append([]string{n.Name}, p.nameDetails(f, n, lang, true)...), " · ")
}

// nameDetails are kind and partner, years and note of a name; without the
// kind word ("mit Josef Huber") when a label already shows the kind.
func (p *Person) nameDetails(f *Family, n NameUse, lang string, withKind bool) []string {
	de := lang == "de"
	var parts []string
	kind := n.Kind
	if kind == "" && n.Partner != "" {
		kind = "married"
	}
	word := map[string][2]string{"married": {"married", "verheiratet"}, "change": {"name change", "Namensänderung"}, "adoption": {"adoption", "Adoption"}, "alias": {"also known as", "auch genannt"}}[kind]
	who := n.Partner
	q := p.partnerOf(n, f)
	if q != nil {
		who = q.DisplayName(lang)
	}
	from, to := n.From, n.To
	if q != nil && from == "" {
		// The marriage dates fill the years when the name does not give them.
		for _, pa := range p.Partners {
			if pa.With == q {
				from = edgeAttr(pa.Attrs, "wedding_date")
				to = firstNonEmpty(to, edgeAttr(pa.Attrs, "divorce_date"))
			}
		}
	}
	w := word[0]
	if de {
		w = word[1]
	}
	if !withKind && who != "" {
		with := "with "
		if de {
			with = "mit "
		}
		parts = append(parts, with+who)
		who, w = "", ""
	} else if !withKind {
		w = ""
	}
	switch {
	case w != "" && who != "":
		if de {
			parts = append(parts, w+" mit "+who)
		} else {
			parts = append(parts, w+" to "+who)
		}
	case who != "":
		parts = append(parts, who)
	case w != "":
		parts = append(parts, w)
	}
	fs, ts := "", ""
	if from != "" {
		fs = ParseDate(from).Format(lang)
	}
	if to != "" {
		ts = ParseDate(to).Format(lang)
	}
	switch {
	case fs != "" && ts != "":
		parts = append(parts, fs+"–"+ts)
	case fs != "":
		parts = append(parts, map[bool]string{true: "ab ", false: "from "}[de]+fs)
	case ts != "":
		parts = append(parts, map[bool]string{true: "bis ", false: "until "}[de]+ts)
	}
	if n.Note != "" {
		parts = append(parts, n.Note)
	}
	return parts
}
