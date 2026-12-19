package main

import (
	"fmt"
	"sort"
	"strings"
	"unicode"
)

// Facts a person can have, in the order of a life. Sources name them in
// documented_by (facts: "birth, baptism").
var factNames = []string{"name", "birth", "baptism", "parents", "occupation", "residence", "marriage", "death", "burial"}

// covered lists the facts a person's sources document.
func covered(p *Person) map[string]bool {
	out := map[string]bool{}
	for _, s := range p.Sources {
		f := edgeAttr(s.Attrs, "facts")
		if f == "" {
			out["*"] = true
			continue
		}
		for _, x := range strings.FieldsFunc(strings.ToLower(f), func(r rune) bool { return r == ',' || r == ';' || r == ' ' }) {
			out[x] = true
		}
	}
	return out
}

// has tells which facts are recorded.
func has(p *Person) map[string]bool {
	m := map[string]bool{
		"name":       p.Given() != "" || p.Surname() != "",
		"birth":      p.Birth.Known() || p.PlaceOf(relBorn) != nil,
		"baptism":    p.Baptism.Known() || p.PlaceOf(relBaptized) != nil || len(p.Parishes) > 0,
		"parents":    len(p.Parents) > 0,
		"occupation": attr(p.Entity, "occupation") != "",
		"residence":  p.PlaceOf(relLived) != nil,
		"death":      p.Death.Known() || p.PlaceOf(relDied) != nil,
		"burial":     p.Burial.Known() || p.PlaceOf(relBuried) != nil || attr(p.Entity, "grave") != "",
	}
	for _, pa := range p.Partners {
		if edgeAttr(pa.Attrs, "wedding_date") != "" || edgeAttr(pa.Attrs, "wedding_place") != "" {
			m["marriage"] = true
		}
	}
	return m
}

// Gap is something missing, doubtful or contradictory about a person.
type Gap struct {
	Person string `json:"person"`
	Name   string `json:"name"`
	// Kind: missing, unsourced, conflict, duplicate.
	Kind string `json:"kind"`
	What string `json:"what"`
	// Hint says where to look or what to ask.
	Hint     string `json:"hint,omitempty"`
	Priority int    `json:"priority"`
}

// Gaps lists what is missing in the family, the closest relatives of the
// focus person first (all people when focus is nil).
func Gaps(f *Family, focus *Person, now, years int, lang ...string) []Gap {
	de := len(lang) > 0 && lang[0] == "de"
	L := func(en, ger string) string {
		if de {
			return ger
		}
		return en
	}
	people := f.People
	dist := map[*Person]int{}
	if focus != nil {
		people = nil
		// Ancestors and descendants of the focus, by distance.
		type item struct {
			p *Person
			d int
		}
		queue := []item{{focus, 0}}
		for len(queue) > 0 {
			it := queue[0]
			queue = queue[1:]
			if _, ok := dist[it.p]; ok || it.d > 8 {
				continue
			}
			dist[it.p] = it.d
			people = append(people, it.p)
			for _, q := range it.p.Parents {
				queue = append(queue, item{q, it.d + 1})
			}
			for _, q := range it.p.Children {
				queue = append(queue, item{q, it.d + 1})
			}
			for _, q := range it.p.Partners {
				queue = append(queue, item{q.With, it.d + 1})
			}
		}
	}
	var out []Gap
	add := func(p *Person, kind, what, hint string, prio int) {
		out = append(out, Gap{Person: p.Slug, Name: p.DisplayName("en"), Kind: kind, What: what, Hint: hint, Priority: prio + dist[p]*3})
	}
	for _, p := range people {
		living := f.Living(p, now, years)
		h := has(p)
		where := researchPlace(p, de)
		if len(p.Parents) < 2 {
			hint := L("Ask the family; the baptism or marriage entry names the parents.", "Die Familie fragen; Tauf- oder Heiratseintrag nennen die Eltern.")
			if where != "" {
				hint = L("Baptism or marriage entry in "+where+" names the parents; else ask the family.", "Tauf- oder Heiratseintrag in "+where+" nennt die Eltern; sonst die Familie fragen.")
			}
			add(p, "missing", fmt.Sprintf(L("%d of 2 parents known", "%d von 2 Eltern bekannt"), len(p.Parents)), hint, 1)
		}
		if !p.Birth.Known() && !p.Baptism.Known() {
			add(p, "missing", L("birth date (or baptism date)", "Geburtsdatum (oder Taufdatum)"), hintFor(p, "birth", where, de), 2)
		}
		if p.PlaceOf(relBorn) == nil && p.PlaceOf(relBaptized) == nil {
			add(p, "missing", L("birthplace", "Geburtsort"), L("Certificates, Ahnenpass, family book; a place gets today's name with district, the name at the time in historical_names (GOV: gov.genealogy.net).", "Urkunden, Ahnenpass, Familienbuch; Orte mit heutigem Namen und Landkreis, der damalige Name unter „Namen damals“ (GOV: gov.genealogy.net)."), 3)
		}
		if len(p.Parishes) == 0 && bornYear(p) > 0 && bornYear(p) < 1950 {
			add(p, "missing", L("parish (Kirchengemeinde)", "Kirchengemeinde"), L("The parish of the birthplace at the time; its registers (Archion for Protestant, Matricula for Catholic registers) record baptism, marriage and burial.", "Die damalige Gemeinde des Geburtsorts; ihre Kirchenbücher (Archion evangelisch, Matricula katholisch) verzeichnen Taufe, Trauung und Beerdigung."), 4)
		}
		if p.Baptism.Known() || len(p.Parishes) > 0 {
			if attr(p.Entity, "denomination") == "" {
				add(p, "missing", L("denomination", "Konfession"), L("From the parish or the baptism entry.", "Aus der Kirchengemeinde oder dem Taufeintrag."), 9)
			}
		}
		if !living {
			if !p.Death.Known() {
				add(p, "missing", L("death date", "Sterbedatum"), hintFor(p, "death", where, de), 4)
			}
			if p.PlaceOf(relDied) == nil {
				add(p, "missing", L("death place", "Sterbeort"), L("Death certificate or burial entry.", "Sterbeurkunde oder Beerdigungseintrag."), 6)
			}
			if !h["burial"] {
				add(p, "missing", L("burial or grave", "Beerdigung oder Grab"), L("Burial register of the parish, cemetery administration, gravestone photos.", "Beerdigungsbuch der Gemeinde, Friedhofsverwaltung, Fotos von Grabsteinen."), 8)
			}
		}
		if attr(p.Entity, "sex") == "" {
			add(p, "missing", L("sex", "Geschlecht"), L("Usually clear from the given name or the records.", "Meist klar aus dem Vornamen oder den Einträgen."), 7)
		}
		if attr(p.Entity, "occupation") == "" && bornYear(p) > 0 && bornYear(p) < now-18 {
			add(p, "missing", L("occupation", "Beruf"), L("Church and civil records name occupations at baptisms of children, marriages and deaths.", "Kirchen- und Standesamtseinträge nennen Berufe bei Taufen der Kinder, Trauungen und Todesfällen."), 9)
		}
		if attr(p.Entity, "sex") == "female" && len(p.Partners) > 0 && attr(p.Entity, "birth_name") == "" {
			add(p, "missing", L("birth name", "Geburtsname"), L("Marriage entry or the children's baptism entries.", "Heiratseintrag oder Taufeinträge der Kinder."), 5)
		}
		for _, pa := range p.Partners {
			if p.Slug > pa.With.Slug {
				continue // once per couple
			}
			if edgeAttr(pa.Attrs, "type") != "partnership" && edgeAttr(pa.Attrs, "wedding_date") == "" {
				add(p, "missing", L("wedding date with ", "Hochzeitsdatum mit ")+pa.With.DisplayName(map[bool]string{true: "de", false: "en"}[de]), L("Marriage register of the bride's parish, family book (Familienstammbuch).", "Traubuch der Gemeinde der Braut, Familienstammbuch."), 5)
			}
		}
		// Facts without a source.
		cov := covered(p)
		if !cov["*"] {
			var none []string
			for _, fact := range factNames {
				if h[fact] && !cov[fact] && fact != "name" {
					none = append(none, fact)
				}
			}
			if len(none) > 0 {
				add(p, "unsourced", L("no source for ", "keine Quelle für ")+strings.Join(factWords(none, de), ", "), L("Link the record with documented_by (facts, page, certainty), or note where it is known from (source_type oral).", "Den Beleg als Quelle verknüpfen (Angaben, Seite, Sicherheit) oder notieren, woher es bekannt ist (Erzählung)."), 10)
			}
		}
		// Contradictions.
		for _, c := range conflicts(f, p) {
			add(p, "conflict", c, L("Check the records; one of the dates is probably wrong or belongs to another person.", "Einträge prüfen; eines der Daten ist vermutlich falsch oder gehört zu einer anderen Person."), 0)
		}
	}
	for _, d := range duplicates(people) {
		out = append(out, Gap{Person: d[0].Slug, Name: d[0].DisplayName("en"), Kind: "duplicate", What: L("maybe the same person as ", "vielleicht dieselbe Person wie ") + d[1].Slug + " (" + d[1].DisplayName("en") + ")",
			Hint: L("Compare the facts; if they are the same, merge the entries (merge_entities).", "Angaben vergleichen; wenn es dieselbe Person ist, die Einträge zusammenführen."), Priority: 1})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Priority < out[j].Priority })
	return out
}

// researchPlace is the parish or birthplace to search the registers of.
func researchPlace(p *Person, de bool) string {
	of, regs := "the registers of ", "the parish registers of "
	if de {
		of, regs = "den Kirchenbüchern von ", "den Kirchenbüchern in "
	}
	if len(p.Parishes) > 0 {
		s := of + p.Parishes[0].Name
		if r := attr(p.Parishes[0].Entity, "records"); r != "" {
			s += " (" + r + ")"
		}
		return s
	}
	if pl := p.PlaceOf(relBorn); pl != nil {
		return regs + PlaceName(pl.Place, map[bool]string{true: "de", false: "en"}[de])
	}
	if pl := p.PlaceOf(relBaptized); pl != nil {
		return regs + PlaceName(pl.Place, map[bool]string{true: "de", false: "en"}[de])
	}
	return ""
}

func hintFor(p *Person, event, where string, de bool) string {
	y := bornYear(p)
	if event == "death" {
		y = p.Death.Year
	}
	var parts []string
	if where != "" {
		parts = append(parts, "In "+where)
	}
	if y >= 1876 || (event == "death" && y == 0 && bornYear(p) > 1800) {
		parts = append(parts, map[bool]string{false: "from 1876 (Prussia 1874) the civil registry office (Standesamt) of the place", true: "ab 1876 (Preußen 1874) das Standesamt des Ortes"}[de])
	}
	switch event {
	case "birth":
		parts = append(parts, map[bool]string{false: "the children's and the marriage entries give the age", true: "Einträge der Kinder und der Heirat nennen das Alter"}[de])
	case "death":
		parts = append(parts, map[bool]string{false: "burial register, gravestone, death notices", true: "Beerdigungsbuch, Grabstein, Todesanzeigen"}[de])
	}
	return strings.Join(parts, "; ") + "."
}

// conflicts finds dates that cannot all be right.
func conflicts(f *Family, p *Person) []string {
	var out []string
	b := bornYear(p)
	if p.Birth.Known() && p.Death.Known() && p.Death.Sort() < p.Birth.Sort() {
		out = append(out, "died before being born")
	}
	if p.Birth.Known() && p.Baptism.Known() && p.Baptism.Sort() < p.Birth.Sort() {
		out = append(out, "baptised before being born")
	}
	if b > 0 && p.Death.Known() && p.Death.Year-b > 110 {
		out = append(out, fmt.Sprintf("lived %d years", p.Death.Year-b))
	}
	for _, par := range p.Parents {
		pb := bornYear(par)
		if b > 0 && pb > 0 {
			switch age := b - pb; {
			case age < 13:
				out = append(out, fmt.Sprintf("born when the parent %s was %d", par.Slug, age))
			case age > 55 && attr(par.Entity, "sex") == "female":
				out = append(out, fmt.Sprintf("born when the mother %s was %d", par.Slug, age))
			case age > 80:
				out = append(out, fmt.Sprintf("born when the parent %s was %d", par.Slug, age))
			}
		}
		if b > 0 && par.Death.Known() && b > par.Death.Year+1 {
			out = append(out, fmt.Sprintf("born %d, after the parent %s died (%d)", b, par.Slug, par.Death.Year))
		}
	}
	for _, pa := range p.Partners {
		if w := ParseDate(edgeAttr(pa.Attrs, "wedding_date")); w.Known() && b > 0 && w.Year-b < 14 {
			out = append(out, fmt.Sprintf("married at %d", w.Year-b))
		}
	}
	if isOwnAncestor(p) {
		out = append(out, "is their own ancestor (a child_of loop)")
	}
	return out
}

func isOwnAncestor(p *Person) bool {
	seen := map[*Person]bool{}
	var up func(q *Person) bool
	up = func(q *Person) bool {
		for _, par := range q.Parents {
			if par == p {
				return true
			}
			if !seen[par] {
				seen[par] = true
				if up(par) {
					return true
				}
			}
		}
		return false
	}
	return up(p)
}

// normName folds names for comparisons (Müller = Mueller = muller).
func normName(s string) string {
	s = strings.ToLower(s)
	s = strings.NewReplacer("ä", "ae", "ö", "oe", "ü", "ue", "ß", "ss", "é", "e", "è", "e", "th", "t", "ph", "f", "y", "i").Replace(s)
	var b strings.Builder
	for _, r := range s {
		if unicode.IsLetter(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func firstGiven(p *Person) string {
	g := strings.Fields(p.Given())
	if len(g) == 0 {
		return ""
	}
	return normName(g[0])
}

// duplicates are pairs with the same first given name, a shared surname
// and no different birth year.
func duplicates(people []*Person) [][2]*Person {
	var out [][2]*Person
	for i, a := range people {
		for _, b := range people[i+1:] {
			if firstGiven(a) == "" || firstGiven(a) != firstGiven(b) {
				continue
			}
			if !shareSurname(a, b) {
				continue
			}
			ya, yb := bornYear(a), bornYear(b)
			if ya > 0 && yb > 0 && abs(ya-yb) > 1 {
				continue
			}
			if ya == 0 && yb == 0 && !(len(a.Parents) > 0 && sameParents(a, b)) {
				continue
			}
			out = append(out, [2]*Person{a, b})
		}
	}
	return out
}

// shareSurname tells whether two people had one surname in common at some time.
func shareSurname(a, b *Person) bool {
	sa := map[string]bool{}
	for _, n := range a.AllSurnames() {
		sa[normName(n)] = true
	}
	for _, n := range b.AllSurnames() {
		if sa[normName(n)] {
			return true
		}
	}
	return false
}

func sameParents(a, b *Person) bool {
	for _, p := range a.Parents {
		if contains(b.Parents, p) {
			return true
		}
	}
	return false
}

func abs(i int) int {
	if i < 0 {
		return -i
	}
	return i
}

// Profile writes everything known about a person as Markdown.
func Profile(f *Family, p *Person, now, years int, lang string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# %s (@%s)\n\n", p.DisplayName(lang), p.Slug)
	if f.Living(p, now, years) {
		b.WriteString("Probably living (shown as “living person” outside the project, depending on the settings).\n\n")
	}
	row := func(k, v string) {
		if strings.TrimSpace(v) != "" {
			fmt.Fprintf(&b, "- **%s:** %s\n", k, v)
		}
	}
	row("Given names", attr(p.Entity, "given_names"))
	row("Call name", attr(p.Entity, "call_name"))
	row("Surname", attr(p.Entity, "surname"))
	row("Birth name", attr(p.Entity, "birth_name"))
	if ns := p.Surnames(); len(ns) > 0 {
		lines := make([]string, len(ns))
		for i, n := range ns {
			lines[i] = p.NameLine(f, n, lang)
		}
		row("Further surnames", strings.Join(lines, "; "))
	}
	row("Other names", attr(p.Entity, "other_names"))
	row("Sex", attr(p.Entity, "sex"))
	event := func(label string, d Date, rel string, extra string) {
		v := d.Format(lang)
		if pl := p.PlaceOf(rel); pl != nil {
			v = strings.TrimSpace(v + " in " + PlaceName(pl.Place, lang) + " (@" + pl.Place.Slug + ")")
			if aw := edgeAttr(pl.Attrs, "as_written"); aw != "" {
				v += ", written “" + aw + "”"
			}
		}
		if extra != "" {
			v = strings.TrimSpace(v + "; " + extra)
		}
		row(label, v)
	}
	event("Birth", p.Birth, relBorn, "")
	event("Baptism", p.Baptism, relBaptized, joinNonEmpty("godparents: ", attr(p.Entity, "godparents")))
	for _, pa := range p.Parishes {
		row("Parish", pa.Name+" (@"+pa.Slug+")"+joinNonEmpty(", ", attr(pa.Entity, "denomination"))+joinNonEmpty(", registers: ", attr(pa.Entity, "records")))
	}
	row("Denomination", attr(p.Entity, "denomination"))
	row("Occupations", attr(p.Entity, "occupation"))
	for _, pl := range p.Places {
		if pl.Rel == relLived {
			row("Lived in", PlaceName(pl.Place, lang)+" (@"+pl.Place.Slug+")"+joinNonEmpty(" ", strings.TrimSpace(edgeAttr(pl.Attrs, "from")+"–"+edgeAttr(pl.Attrs, "to"))))
		}
	}
	event("Death", p.Death, relDied, joinNonEmpty("cause: ", attr(p.Entity, "cause_of_death")))
	event("Burial", p.Burial, relBuried, joinNonEmpty("grave: ", attr(p.Entity, "grave")))
	row("Notes", attr(p.Entity, "notes"))
	// rel says how a listed person relates when not by birth (adopted …).
	list := func(label string, ps []*Person, rel func(q *Person) string) {
		var names []string
		for _, q := range ps {
			k := ""
			if rel != nil {
				k = rel(q)
			}
			names = append(names, fmt.Sprintf("%s (@%s%s)", q.DisplayName(lang), q.Slug, joinNonEmpty(", ", q.Life())+joinNonEmpty(", ", k)))
		}
		row(label, strings.Join(names, "; "))
	}
	b.WriteString("\n## Family\n\n")
	list("Parents", p.Parents, func(q *Person) string { return relWord(p.RelTo(q), "parent") })
	for _, pa := range p.Partners {
		v := fmt.Sprintf("%s (@%s%s)", pa.With.DisplayName(lang), pa.With.Slug, joinNonEmpty(", ", pa.With.Life()))
		if w := edgeAttr(pa.Attrs, "wedding_date"); w != "" {
			v += ", married " + ParseDate(w).Format(lang)
		}
		if wp := edgeAttr(pa.Attrs, "wedding_place"); wp != "" {
			if e := f.bySlugE[strings.TrimPrefix(wp, "@")]; e != nil {
				wp = PlaceName(e, lang)
			}
			v += " in " + wp
		}
		if d := edgeAttr(pa.Attrs, "divorce_date"); d != "" {
			v += ", divorced " + ParseDate(d).Format(lang)
		}
		row("Partner", v)
	}
	list("Children", p.Children, func(q *Person) string { return relWord(q.RelTo(p), "child") })
	list("Siblings", f.Siblings(p), nil)
	if len(p.Sources) > 0 {
		b.WriteString("\n## Sources\n\n")
		for _, s := range p.Sources {
			fmt.Fprintf(&b, "- %s (@%s)%s%s%s\n", s.Source.Name, s.Source.Slug, joinNonEmpty(" – ", edgeAttr(s.Attrs, "facts")), joinNonEmpty(", page ", edgeAttr(s.Attrs, "page")), joinNonEmpty(", ", edgeAttr(s.Attrs, "certainty")))
		}
	}
	gaps := Gaps(&Family{People: []*Person{p}, BySlug: f.BySlug}, nil, now, years)
	if len(gaps) > 0 {
		b.WriteString("\n## Open\n\n")
		for _, g := range gaps {
			fmt.Fprintf(&b, "- %s: %s%s\n", g.Kind, g.What, joinNonEmpty(" – ", g.Hint))
		}
	}
	return b.String()
}

func joinNonEmpty(prefix, v string) string {
	if strings.TrimSpace(v) == "" || v == "–" {
		return ""
	}
	return prefix + v
}

// Outline writes ancestors or descendants as an indented list.
func Outline(f *Family, root *Person, view string, gens int, lang string) string {
	var b strings.Builder
	seen := map[*Person]bool{}
	var walk func(p *Person, depth int, label string)
	walk = func(p *Person, depth int, label string) {
		line := strings.Repeat("  ", depth) + "- " + label + p.DisplayName(lang) + " (@" + p.Slug + joinNonEmpty(", ", p.Life()) + ")"
		if pl := p.PlaceOf(relBorn); pl != nil {
			line += " " + map[bool]string{true: "aus", false: "from"}[lang == "de"] + " " + pl.Place.Name
		}
		if seen[p] {
			b.WriteString(line + " – see above\n")
			return
		}
		seen[p] = true
		if view == "descendants" {
			for _, pa := range p.Partners {
				line += "; ⚭ " + pa.With.DisplayName(lang) + " (@" + pa.With.Slug + ")"
			}
		}
		b.WriteString(line + "\n")
		if depth+1 >= gens {
			return
		}
		if view == "descendants" {
			for _, c := range p.Children {
				walk(c, depth+1, "")
			}
			return
		}
		for _, par := range parentsOrdered(p) {
			role := "parent: "
			switch attr(par.Entity, "sex") {
			case "male":
				role = "father: "
			case "female":
				role = "mother: "
			}
			walk(par, depth+1, role)
		}
		if len(p.Parents) == 0 {
			b.WriteString(strings.Repeat("  ", depth+1) + "- parents unknown\n")
		}
	}
	walk(root, 0, "")
	return b.String()
}

// factWords translates fact names for readers.
func factWords(facts []string, de bool) []string {
	if !de {
		return facts
	}
	words := map[string]string{"name": "Name", "birth": "Geburt", "baptism": "Taufe", "parents": "Eltern", "occupation": "Beruf", "residence": "Wohnort", "marriage": "Heirat", "death": "Tod", "burial": "Beerdigung"}
	out := make([]string, len(facts))
	for i, f := range facts {
		out[i] = firstNonEmpty(words[f], f)
	}
	return out
}

// relWord names a parent or child relation that is not by birth.
func relWord(k, who string) string {
	if k == "" {
		return ""
	}
	if k == "step" {
		return map[string]string{"parent": "step parent", "child": "stepchild"}[who]
	}
	return k + " " + who
}
