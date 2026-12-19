package main

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// GEDCOM 5.5.1 and 7.0 (the parts families use): people (INDI), families
// (FAM) and sources (SOUR).

type gedLine struct {
	level int
	xref  string
	tag   string
	value string
	kids  []*gedLine
}

func (l *gedLine) child(tag string) *gedLine {
	for _, k := range l.kids {
		if k.tag == tag {
			return k
		}
	}
	return nil
}

func (l *gedLine) all(tag string) []*gedLine {
	var out []*gedLine
	for _, k := range l.kids {
		if k.tag == tag {
			out = append(out, k)
		}
	}
	return out
}

// text is the value with CONT/CONC lines.
func (l *gedLine) text() string {
	if l == nil {
		return ""
	}
	s := l.value
	for _, k := range l.kids {
		switch k.tag {
		case "CONT":
			s += "\n" + k.value
		case "CONC":
			s += k.value
		}
	}
	return strings.TrimSpace(s)
}

func (l *gedLine) val(tag string) string { return l.child(tag).text() }

// parseGED reads the records (level 0 lines with their sub-lines).
func parseGED(src string) ([]*gedLine, error) {
	src = strings.TrimPrefix(src, "\ufeff")
	var roots []*gedLine
	var stack []*gedLine
	for n, raw := range strings.Split(strings.ReplaceAll(src, "\r\n", "\n"), "\n") {
		line := strings.TrimRight(raw, "\r")
		if strings.TrimSpace(line) == "" {
			continue
		}
		f := strings.SplitN(strings.TrimLeft(line, " \t"), " ", 3)
		lv, err := strconv.Atoi(f[0])
		if err != nil || lv < 0 || lv > 99 || len(f) < 2 {
			return nil, fmt.Errorf("line %d is not GEDCOM: %q", n+1, clip(line, 60))
		}
		l := &gedLine{level: lv}
		rest := f[1:]
		if strings.HasPrefix(rest[0], "@") && strings.HasSuffix(rest[0], "@") && len(rest) > 1 {
			l.xref = rest[0]
			rest = strings.SplitN(strings.Join(rest[1:], " "), " ", 2)
		}
		l.tag = strings.ToUpper(rest[0])
		if len(rest) > 1 {
			l.value = rest[1]
		}
		for len(stack) > 0 && stack[len(stack)-1].level >= lv {
			stack = stack[:len(stack)-1]
		}
		if lv == 0 {
			roots = append(roots, l)
		} else if len(stack) > 0 {
			p := stack[len(stack)-1]
			p.kids = append(p.kids, l)
		} else {
			return nil, fmt.Errorf("line %d has no record", n+1)
		}
		stack = append(stack, l)
	}
	if len(roots) == 0 || roots[0].tag != "HEAD" {
		return nil, fmt.Errorf("not a GEDCOM file: it must start with 0 HEAD")
	}
	return roots, nil
}

// gedPlace splits "Kirchheim unter Teck, Esslingen, Baden-Württemberg,
// Deutschland" into place, district, state and country.
func gedPlace(s string) *PlaceIn {
	parts := strings.Split(s, ",")
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}
	var kept []string
	for _, p := range parts {
		if p != "" {
			kept = append(kept, p)
		}
	}
	if len(kept) == 0 {
		return nil
	}
	in := &PlaceIn{Name: kept[0], AsWritten: strings.TrimSpace(s)}
	switch len(kept) {
	case 1:
	case 2:
		in.Country = kept[1]
	case 3:
		in.District, in.Country = kept[1], kept[2]
	default:
		in.District, in.State, in.Country = kept[1], kept[len(kept)-2], kept[len(kept)-1]
	}
	if in.AsWritten == in.Name {
		in.AsWritten = ""
	}
	return in
}

// ImportGEDCOM turns a GEDCOM file into an add_family input. source names
// the file as a source of everything in it.
func ImportGEDCOM(src, source string) (AddInput, int, error) {
	roots, err := parseGED(src)
	if err != nil {
		return AddInput{}, 0, err
	}
	in := AddInput{}
	if source == "" {
		source = "GEDCOM import"
	}
	in.Sources = append(in.Sources, SourceIn{Ref: "gedcom", Title: source, SourceType: "gedcom"})
	srcTitle := map[string]string{}
	for _, r := range roots {
		if r.tag == "SOUR" && r.xref != "" {
			t := firstNonEmpty(r.val("TITL"), r.val("ABBR"), r.xref)
			srcTitle[r.xref] = t
			in.Sources = append(in.Sources, SourceIn{Ref: r.xref, Title: t, Repository: firstNonEmpty(r.val("PUBL"), r.val("AUTH")), Notes: r.val("TEXT")})
		}
	}
	people := 0
	for _, r := range roots {
		if r.tag != "INDI" || r.xref == "" {
			continue
		}
		p := PersonIn{Ref: r.xref}
		if n := r.child("NAME"); n != nil {
			given, sur := splitGEDName(n.value)
			p.GivenNames = firstNonEmpty(n.val("GIVN"), given)
			p.Surname = firstNonEmpty(n.val("SURN"), sur)
			p.CallName = n.val("NICK")
			if n.val("_RUFNAME") != "" {
				p.CallName = n.val("_RUFNAME")
			}
			var married *NameUse // the married name that is the current surname
			if m := n.val("_MARNM"); m != "" {
				p.BirthName, p.Surname = p.Surname, m
				married = &NameUse{Name: m, Kind: "married"}
			}
			// Several married names: the last is the current surname, the
			// earlier ones become further surnames (details from a NOTE).
			for _, other := range r.all("NAME")[1:] {
				g, s := splitGEDName(other.value)
				s = firstNonEmpty(other.val("SURN"), s)
				kind := gedNameKind(other.val("TYPE"))
				if kind == "" || s == "" {
					p.OtherNames = strings.Trim(p.OtherNames+"; "+strings.TrimSpace(g+" "+s), "; ")
					continue
				}
				n := NameUse{Name: s, Kind: kind}
				if note := other.val("NOTE"); note != "" {
					if ns := ParseSurnames(s + " (" + note + ")"); len(ns) == 1 {
						n = ns[0]
						n.Kind = firstNonEmpty(n.Kind, kind)
					}
				}
				if kind != "married" {
					p.Surnames = append(p.Surnames, n)
					continue
				}
				if strings.EqualFold(p.Surname, s) && p.BirthName != "" {
					continue
				}
				if p.BirthName == "" {
					p.BirthName = p.Surname
				} else if married != nil {
					p.Surnames = append(p.Surnames, *married)
				}
				married, p.Surname = &n, s
			}
		}
		p.Sex = normSex(r.val("SEX"))
		event := func(tags ...string) *EventIn {
			for _, t := range tags {
				if e := r.child(t); e != nil {
					ev := &EventIn{Date: gedDate(e.val("DATE"))}
					if pl := e.val("PLAC"); pl != "" {
						ev.Place = gedPlace(pl)
					}
					for _, c := range e.all("SOUR") {
						p.Cites = append(p.Cites, CiteIn{Source: c.value, Facts: factOf(t), Page: c.val("PAGE")})
					}
					return ev
				}
			}
			return nil
		}
		p.Birth = event("BIRT")
		p.Baptism = event("CHR", "BAPM")
		p.Death = event("DEAT")
		p.Burial = event("BURI", "CREM")
		if r.child("DEAT") != nil && p.Death == nil {
			p.Death = &EventIn{}
		}
		if d := r.child("DEAT"); d != nil && d.value == "Y" && p.Death.Date == "" {
			p.Living = "no"
		}
		var occ []string
		for _, o := range r.all("OCCU") {
			s := o.value
			if d := o.val("DATE"); d != "" {
				s += " (" + gedDate(d) + ")"
			}
			occ = append(occ, s)
		}
		p.Occupation = strings.Join(occ, "; ")
		p.Denomination = r.val("RELI")
		for _, re := range r.all("RESI") {
			if pl := re.val("PLAC"); pl != "" {
				from, to := gedRange(re.val("DATE"))
				p.Residences = append(p.Residences, ResidenceIn{Place: gedPlace(pl), From: from, To: to})
			}
		}
		var notes []string
		for _, n := range r.all("NOTE") {
			if !strings.HasPrefix(n.value, "@") {
				notes = append(notes, n.text())
			}
		}
		p.Notes = strings.Join(notes, "\n\n")
		for _, c := range r.all("SOUR") {
			p.Cites = append(p.Cites, CiteIn{Source: c.value, Page: c.val("PAGE")})
		}
		for i := range p.Cites {
			if t, ok := srcTitle[p.Cites[i].Source]; ok && t != "" {
				// refs of sources in this call
			} else if strings.HasPrefix(p.Cites[i].Source, "@") {
				p.Cites[i].Source = "" // unknown source record
			}
		}
		p.Cites = append(p.Cites, CiteIn{Source: "gedcom"})
		in.People = append(in.People, p)
		people++
	}
	// How a child belongs to a family: FAMC … PEDI adopted|foster (GEDCOM 5.5)
	// in the person, or _FREL/_MREL under CHIL (several programs).
	pedi := map[string]string{}
	for _, r := range roots {
		if r.tag != "INDI" || r.xref == "" {
			continue
		}
		for _, fc := range r.all("FAMC") {
			if k := ParentKind(fc.val("PEDI")); k != "" {
				pedi[r.xref+"|"+fc.value] = k
			}
		}
	}
	for _, r := range roots {
		if r.tag != "FAM" {
			continue
		}
		h, w := r.val("HUSB"), r.val("WIFE")
		if h != "" && w != "" {
			pa := PartnerIn{A: h, B: w, Type: "marriage"}
			if m := r.child("MARR"); m != nil {
				pa.WeddingDate = gedDate(m.val("DATE"))
				if pl := m.val("PLAC"); pl != "" {
					pa.Place = gedPlace(pl)
				}
			} else if r.child("_UNMARRIED") != nil || strings.Contains(strings.ToUpper(r.val("TYPE")), "PARTNER") {
				pa.Type = "partnership"
			}
			if d := r.child("DIV"); d != nil {
				pa.DivorceDate = firstNonEmpty(gedDate(d.val("DATE")), "yes")
			}
			in.Partners = append(in.Partners, pa)
		}
		for _, c := range r.all("CHIL") {
			for i, par := range []string{h, w} {
				if par == "" {
					continue
				}
				k := ParentKind(c.val([]string{"_FREL", "_MREL"}[i]))
				if k == "" {
					k = pedi[c.value+"|"+r.xref]
				}
				in.Parents = append(in.Parents, ParentIn{Child: c.value, Parent: par, Type: k})
			}
		}
	}
	return in, people, nil
}

func factOf(tag string) string {
	return map[string]string{"BIRT": "birth", "CHR": "baptism", "BAPM": "baptism", "DEAT": "death", "BURI": "burial", "CREM": "burial"}[tag]
}

// splitGEDName reads "Johann Georg /Müller/".
func splitGEDName(s string) (given, surname string) {
	if i := strings.Index(s, "/"); i >= 0 {
		given = strings.TrimSpace(s[:i])
		rest := s[i+1:]
		if j := strings.Index(rest, "/"); j >= 0 {
			surname = strings.TrimSpace(rest[:j])
			if after := strings.TrimSpace(rest[j+1:]); after != "" {
				given = strings.TrimSpace(given + " " + after)
			}
		} else {
			surname = strings.TrimSpace(rest)
		}
		return
	}
	return strings.TrimSpace(s), ""
}

// gedDate keeps the date in the plugin's form (GEDCOM words are understood).
func gedDate(s string) string {
	if s == "" {
		return ""
	}
	d := ParseDate(strings.NewReplacer("FROM ", "", " TO ", " - ").Replace(s))
	if d.Known() {
		return d.ISO()
	}
	return s
}

func gedRange(s string) (from, to string) {
	u := strings.ToUpper(strings.TrimSpace(s))
	if strings.HasPrefix(u, "FROM ") {
		rest := u[5:]
		if a, b, ok := strings.Cut(rest, " TO "); ok {
			return gedDate(a), gedDate(b)
		}
		return gedDate(rest), ""
	}
	return gedDate(s), ""
}

// ExportGEDCOM writes the family as GEDCOM 5.5.1. Living people follow the
// mode: anonymous (only "Living" and the links), omit, or show.
func ExportGEDCOM(f *Family, mode string, now, years int, root *Person) string {
	people := f.People
	if root != nil {
		people = relatedTo(root)
	}
	pv := Privacy{f: f, now: now, years: years, Mode: mode}
	id := map[*Person]string{}
	n := 0
	for _, p := range people {
		if pv.Hidden(p) {
			continue
		}
		n++
		id[p] = fmt.Sprintf("@I%d@", n)
	}
	var b strings.Builder
	w := func(level int, tag, value string) {
		lines := strings.Split(value, "\n")
		fmt.Fprintf(&b, "%d %s", level, tag)
		if lines[0] != "" {
			b.WriteString(" " + lines[0])
		}
		b.WriteString("\n")
		for _, l := range lines[1:] {
			fmt.Fprintf(&b, "%d CONT %s\n", level+1, l)
		}
	}
	w(0, "HEAD", "")
	w(1, "SOUR", "PHOEDOX")
	w(2, "NAME", "Phoedox family tree (com.phoedox.genealogy)")
	w(1, "GEDC", "")
	w(2, "VERS", "5.5.1")
	w(2, "FORM", "LINEAGE-LINKED")
	w(1, "CHAR", "UTF-8")
	srcID := map[*Entry]string{}
	for _, p := range people {
		if _, ok := id[p]; !ok || pv.Anonymous(p) {
			continue
		}
		for _, s := range p.Sources {
			if _, ok := srcID[s.Source]; !ok {
				srcID[s.Source] = fmt.Sprintf("@S%d@", len(srcID)+1)
			}
		}
	}
	place := func(e *Entry) string {
		parts := []string{e.Name}
		for _, k := range []string{"district", "state", "country"} {
			if v := attr(e.Entity, k); v != "" {
				parts = append(parts, v)
			}
		}
		return strings.Join(parts, ", ")
	}
	type fam struct {
		a, b  *Person
		attrs map[string]any
		kids  []*Person
	}
	var fams []*fam
	famOf := map[[2]*Person]*fam{}
	key := func(a, b *Person) [2]*Person {
		if b != nil && (a == nil || a.Slug > b.Slug) {
			a, b = b, a
		}
		return [2]*Person{a, b}
	}
	get := func(a, b *Person) *fam {
		k := key(a, b)
		if fm := famOf[k]; fm != nil {
			return fm
		}
		fm := &fam{a: k[0], b: k[1]}
		famOf[k] = fm
		fams = append(fams, fm)
		return fm
	}
	for _, p := range people {
		if _, ok := id[p]; !ok {
			continue
		}
		for _, pa := range p.Partners {
			if _, ok := id[pa.With]; ok {
				get(p, pa.With).attrs = pa.Attrs
			}
		}
		var ps []*Person
		for _, par := range p.Parents {
			if _, ok := id[par]; ok {
				ps = append(ps, par)
			}
		}
		switch len(ps) {
		case 0:
		case 1:
			get(ps[0], nil).kids = append(get(ps[0], nil).kids, p)
		default:
			fm := get(ps[0], ps[1])
			fm.kids = append(fm.kids, p)
		}
	}
	famID := map[*fam]string{}
	for i, fm := range fams {
		famID[fm] = fmt.Sprintf("@F%d@", i+1)
	}
	for _, p := range people {
		pid, ok := id[p]
		if !ok {
			continue
		}
		w(0, pid+" INDI", "")
		if pv.Anonymous(p) {
			w(1, "NAME", "Living /"+p.Surname()+"/")
			w(1, "RESN", "privacy")
		} else {
			w(1, "NAME", strings.TrimSpace(p.Given()+" /"+firstNonEmpty(attr(p.Entity, "birth_name"), p.Surname())+"/"))
			if g := p.Given(); g != "" {
				w(2, "GIVN", g)
			}
			w(2, "SURN", firstNonEmpty(attr(p.Entity, "birth_name"), p.Surname()))
			if c := attr(p.Entity, "call_name"); c != "" {
				w(2, "NICK", c)
			}
			// Further surnames in order, then the current one as the last married
			// name (that is how the import reads them back).
			for _, n := range p.Surnames() {
				w(1, "NAME", strings.TrimSpace(p.Given()+" /"+n.Name+"/"))
				w(2, "TYPE", map[string]string{"married": "married", "adoption": "adopted", "change": "name change"}[n.Kind]+map[bool]string{true: "aka"}[n.Kind == "alias" || n.Kind == "" && n.Partner == ""]+map[bool]string{true: "married"}[n.Kind == "" && n.Partner != ""])
				m := n
				if q := p.partnerOf(n); q != nil && !pv.Anonymous(q) {
					m.Partner = strings.TrimSpace(q.Given() + " " + q.Surname())
				} else if strings.HasPrefix(n.Partner, "@") || q != nil {
					m.Partner = ""
				}
				if s := m.String(); s != m.Name {
					w(2, "NOTE", strings.TrimSuffix(strings.TrimPrefix(s, m.Name+" ("), ")"))
				}
			}
			if bn := attr(p.Entity, "birth_name"); bn != "" && p.Surname() != "" && bn != p.Surname() {
				w(1, "NAME", strings.TrimSpace(p.Given()+" /"+p.Surname()+"/"))
				w(2, "TYPE", "married")
			}
			switch attr(p.Entity, "sex") {
			case "male":
				w(1, "SEX", "M")
			case "female":
				w(1, "SEX", "F")
			default:
				w(1, "SEX", "U")
			}
			ev := func(tag string, d Date, rel string, fact string) {
				pl := p.PlaceOf(rel)
				if !d.Known() && d.Text == "" && pl == nil {
					return
				}
				w(1, tag, "")
				if g := d.GEDCOM(); g != "" {
					w(2, "DATE", g)
				}
				if pl != nil {
					w(2, "PLAC", place(pl.Place))
				}
				for _, s := range p.Sources {
					if strings.Contains(edgeAttr(s.Attrs, "facts"), fact) {
						w(2, "SOUR", srcID[s.Source])
						if pg := edgeAttr(s.Attrs, "page"); pg != "" {
							w(3, "PAGE", pg)
						}
					}
				}
			}
			ev("BIRT", p.Birth, relBorn, "birth")
			ev("CHR", p.Baptism, relBaptized, "baptism")
			if (p.Deceased() || attr(p.Entity, "living") == "no") && !p.Death.Known() && p.PlaceOf(relDied) == nil {
				w(1, "DEAT", "Y")
			} else {
				ev("DEAT", p.Death, relDied, "death")
			}
			ev("BURI", p.Burial, relBuried, "burial")
			for _, o := range strings.Split(attr(p.Entity, "occupation"), ";") {
				if o = strings.TrimSpace(o); o != "" {
					w(1, "OCCU", o)
				}
			}
			if r := attr(p.Entity, "denomination"); r != "" {
				w(1, "RELI", r)
			}
			for _, pl := range p.Places {
				if pl.Rel == relLived {
					w(1, "RESI", "")
					if fr, to := edgeAttr(pl.Attrs, "from"), edgeAttr(pl.Attrs, "to"); fr != "" || to != "" {
						w(2, "DATE", strings.TrimSpace("FROM "+ParseDate(fr).GEDCOM()+map[bool]string{true: " TO " + ParseDate(to).GEDCOM(), false: ""}[to != ""]))
					}
					w(2, "PLAC", place(pl.Place))
				}
			}
			if nt := attr(p.Entity, "notes"); nt != "" {
				w(1, "NOTE", nt)
			}
			for _, s := range p.Sources {
				if edgeAttr(s.Attrs, "facts") == "" {
					w(1, "SOUR", srcID[s.Source])
				}
			}
		}
		for _, fm := range fams {
			if fm.a == p || fm.b == p {
				w(1, "FAMS", famID[fm])
			}
			for _, k := range fm.kids {
				if k == p {
					w(1, "FAMC", famID[fm])
					if rel := p.RelToAny(famParents(fm.a, fm.b)); !pv.Anonymous(p) && (rel == "adopted" || rel == "foster") {
						w(2, "PEDI", rel)
					}
				}
			}
		}
	}
	for _, fm := range fams {
		w(0, famID[fm]+" FAM", "")
		for _, p := range []*Person{fm.a, fm.b} {
			if p == nil {
				continue
			}
			tag := "HUSB"
			if attr(p.Entity, "sex") == "female" || (attr(p.Entity, "sex") != "male" && p == fm.b) {
				tag = "WIFE"
			}
			w(1, tag, id[p])
		}
		if fm.attrs != nil && !(pv.Anonymous(fm.a) || (fm.b != nil && pv.Anonymous(fm.b))) {
			if d, pl := edgeAttr(fm.attrs, "wedding_date"), edgeAttr(fm.attrs, "wedding_place"); d != "" || pl != "" {
				w(1, "MARR", "")
				if d != "" {
					w(2, "DATE", ParseDate(d).GEDCOM())
				}
				if pl != "" {
					if e := f.bySlugE[strings.TrimPrefix(pl, "@")]; e != nil {
						pl = place(e)
					}
					w(2, "PLAC", pl)
				}
			}
			if d := edgeAttr(fm.attrs, "divorce_date"); d != "" {
				w(1, "DIV", "")
				if pd := ParseDate(d); pd.Known() {
					w(2, "DATE", pd.GEDCOM())
				}
			}
		}
		for _, k := range fm.kids {
			w(1, "CHIL", id[k])
		}
	}
	srcs := make([]*Entry, 0, len(srcID))
	for s := range srcID {
		srcs = append(srcs, s)
	}
	sort.Slice(srcs, func(i, j int) bool { return srcID[srcs[i]] < srcID[srcs[j]] })
	for _, s := range srcs {
		w(0, srcID[s]+" SOUR", "")
		w(1, "TITL", s.Name)
		if r := firstNonEmpty(attr(s.Entity, "repository"), attr(s.Entity, "reference")); r != "" {
			w(1, "PUBL", strings.Trim(attr(s.Entity, "repository")+", "+attr(s.Entity, "reference"), ", "))
		}
		if u := attr(s.Entity, "url"); u != "" {
			w(1, "NOTE", u)
		}
	}
	w(0, "TRLR", "")
	return b.String()
}

// relatedTo is a person with all their blood relatives and partners.
func relatedTo(root *Person) []*Person {
	seen := map[*Person]bool{}
	var out []*Person
	queue := []*Person{root}
	for len(queue) > 0 {
		p := queue[0]
		queue = queue[1:]
		if seen[p] {
			continue
		}
		seen[p] = true
		out = append(out, p)
		queue = append(queue, p.Parents...)
		queue = append(queue, p.Children...)
		for _, pa := range p.Partners {
			queue = append(queue, pa.With)
		}
	}
	sortPeople(out)
	return out
}

// famParents are the known parents of a family.
func famParents(a, b *Person) []*Person {
	var out []*Person
	for _, p := range []*Person{a, b} {
		if p != nil {
			out = append(out, p)
		}
	}
	return out
}

// gedNameKind maps the TYPE of a further NAME: married, adopted and name
// changes become further surnames; aka, birth and others stay other names.
func gedNameKind(t string) string {
	switch strings.ToLower(strings.TrimSpace(t)) {
	case "married":
		return "married"
	case "adopted", "adoption":
		return "adoption"
	case "name change", "change", "changed":
		return "change"
	}
	return ""
}
