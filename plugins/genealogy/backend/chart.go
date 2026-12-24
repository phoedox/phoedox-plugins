package main

import (
	"fmt"
	"math"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
)

// Spec is a ```familytree block: a person, which way the tree grows and
// which single branches are opened or closed (ADR-0114).
type Spec struct {
	Root        string
	View        string // family | ancestors | descendants
	Generations int
	Title       string
	// Toggles open or close single branches: slug → what → open.
	Toggles map[string]map[string]bool
	// Details adds full dates, places, occupations and weddings for print.
	Details bool
	// Side keeps only one parent's side of the person: "mother" or
	// "father" ("" = both). The other parent, their ancestors and the
	// half-siblings through them are left out.
	Side string
}

// ParseSide reads mother, maternal, mütterlicherseits … and father, paternal, väterlicherseits ….
func ParseSide(v string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "", "both", "beide", "all", "alle":
		return "", true
	case "mother", "maternal", "mother's side", "mutter", "mütterlich", "mütterlicherseits", "mutterseite":
		return "mother", true
	case "father", "paternal", "father's side", "vater", "väterlich", "väterlicherseits", "vaterseite":
		return "father", true
	}
	return "", false
}

// Problem is a finding in a block's source.
type Problem struct {
	Line    int
	Message string
}

var slugLine = regexp.MustCompile(`^@?([a-z0-9]+(?:-[a-z0-9]+)*)$`)

// branchWords maps the words of open:/closed: lines to parents, siblings, children.
var branchWords = map[string]string{
	"parents": "parents", "parent": "parents", "eltern": "parents", "up": "parents", "ancestors": "parents", "vorfahren": "parents",
	"siblings": "siblings", "sibling": "siblings", "geschwister": "siblings", "sibs": "siblings",
	"children": "children", "child": "children", "kinder": "children", "down": "children", "descendants": "children", "nachkommen": "children",
}

// ParseToggles reads "@slug parents, @other children" into toggles.
func ParseToggles(v string, open bool, into map[string]map[string]bool) error {
	for _, item := range strings.Split(v, ",") {
		f := strings.Fields(strings.TrimSpace(item))
		if len(f) == 0 {
			continue
		}
		m := slugLine.FindStringSubmatch(f[0])
		if m == nil || len(f) > 2 {
			return fmt.Errorf("%q: write @person parents, @person siblings or @person children", strings.TrimSpace(item))
		}
		whats := []string{"parents", "siblings", "children"}
		if len(f) == 2 {
			w, ok := branchWords[strings.ToLower(f[1])]
			if !ok {
				return fmt.Errorf("%q: parents, siblings or children", f[1])
			}
			whats = []string{w}
		}
		if into[m[1]] == nil {
			into[m[1]] = map[string]bool{}
		}
		for _, w := range whats {
			into[m[1]][w] = open
		}
	}
	return nil
}

// ParseView reads a view name (English or German).
func ParseView(v string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "family", "familie", "hourglass", "sanduhr", "all", "alle":
		return "family", true
	case "ancestors", "vorfahren", "ahnen", "up", "pedigree", "ahnentafel":
		return "ancestors", true
	case "descendants", "nachkommen", "down", "nachfahren":
		return "descendants", true
	case "map", "karte", "herkunft", "herkunftskarte", "origins", "origin map":
		return "map", true
	}
	return "", false
}

// ParseSpec reads the block: "@slug" or "person: @slug", "view: family"
// (ancestors, descendants; German: Familie, Vorfahren, Nachkommen),
// "generations: 4", "open: @x siblings, @y children", "closed: @z parents"
// and "title: …".
func ParseSpec(src string) (Spec, []Problem) {
	s := Spec{View: "ancestors", Generations: 4, Toggles: map[string]map[string]bool{}}
	var ps []Problem
	for i, raw := range strings.Split(src, "\n") {
		l := strings.TrimSpace(raw)
		if l == "" || strings.HasPrefix(l, "#") || strings.HasPrefix(l, "//") {
			continue
		}
		k, v, ok := strings.Cut(l, ":")
		if !ok {
			if m := slugLine.FindStringSubmatch(l); m != nil && s.Root == "" {
				s.Root = m[1]
				continue
			}
			ps = append(ps, Problem{i + 1, fmt.Sprintf("unknown line %q: write @person, view: family|ancestors|descendants, generations: 1–8, side: mother|father, open: @person siblings, closed: @person parents or title: …", l)})
			continue
		}
		v = strings.TrimSpace(v)
		switch strings.ToLower(strings.TrimSpace(k)) {
		case "person", "root", "start", "startperson", "wurzel":
			m := slugLine.FindStringSubmatch(v)
			if m == nil {
				ps = append(ps, Problem{i + 1, fmt.Sprintf("%q is not an entry like @anna-mueller", v)})
				continue
			}
			s.Root = m[1]
		case "view", "ansicht", "richtung", "direction":
			if view, ok := ParseView(v); ok {
				s.View = view
			} else {
				ps = append(ps, Problem{i + 1, fmt.Sprintf("view %q: write family, ancestors or descendants", v)})
			}
		case "generations", "generationen", "depth", "tiefe":
			n, err := strconv.Atoi(v)
			if err != nil || n < 1 || n > 8 {
				ps = append(ps, Problem{i + 1, "generations must be a number from 1 to 8"})
				continue
			}
			s.Generations = n
		case "open", "offen", "auf":
			if err := ParseToggles(v, true, s.Toggles); err != nil {
				ps = append(ps, Problem{i + 1, err.Error()})
			}
		case "closed", "close", "zu", "geschlossen":
			if err := ParseToggles(v, false, s.Toggles); err != nil {
				ps = append(ps, Problem{i + 1, err.Error()})
			}
		case "title", "titel":
			s.Title = v
		case "side", "seite", "line", "linie":
			if side, ok := ParseSide(v); ok {
				s.Side = side
			} else {
				ps = append(ps, Problem{i + 1, fmt.Sprintf("side %q: write mother or father", v)})
			}
		default:
			ps = append(ps, Problem{i + 1, fmt.Sprintf("unknown key %q", k)})
		}
	}
	if s.Root == "" {
		ps = append(ps, Problem{1, "the block needs a person: @slug of a relative"})
	}
	return s, ps
}

// Handle is a small button on a box: open or close parents (up), siblings
// (sibs) or children (down), or show the tree of someone off the line (tree).
type Handle struct {
	Act  string `json:"act"`
	Open bool   `json:"open,omitempty"`
	N    int    `json:"n,omitempty"`
	// Dx moves the handle sideways: the children's handle of a couple sits
	// in the middle between the two partners.
	Dx float64 `json:"dx,omitempty"`
}

// Box is one person in the chart.
type Box struct {
	// ID is the slug, or "~n" for people shown anonymously.
	ID   string  `json:"id"`
	Slug string  `json:"slug,omitempty"`
	X    float64 `json:"x"`
	Y    float64 `json:"y"`
	W    float64 `json:"w"`
	H    float64 `json:"h"`
	Name string  `json:"name"`
	// Born is the birth name ("geb. Schmidt") when it differs.
	Born      string `json:"born,omitempty"`
	Life      string `json:"life,omitempty"`
	Place     string `json:"place,omitempty"`
	Sex       string `json:"sex,omitempty"`
	Root      bool   `json:"root,omitempty"`
	Anonymous bool   `json:"anonymous,omitempty"`
	// Role: focus, line (an ancestor), sib, desc or partner.
	Role string `json:"role"`
	// Side: left (father's side) or right; siblings' handles sit there.
	Side string `json:"side,omitempty"`
	Half bool   `json:"half,omitempty"`
	// Sib: a recorded step or foster sibling ("step", "foster"; "half" also sets Half).
	Sib string `json:"sib,omitempty"`
	// Rel: the person is the adopted, foster or step child of the parents
	// shown above them.
	Rel     string   `json:"rel,omitempty"`
	Handles []Handle `json:"handles,omitempty"`
	// Facts: with details, the events and the occupation for print.
	Facts []Fact `json:"facts,omitempty"`
}

// Fact is a printed detail: birth, baptism, death or burial with its full
// date and place, or the occupation (text); on a partner line the wedding.
type Fact struct {
	K     string `json:"k"`
	Date  string `json:"date,omitempty"`
	Place string `json:"place,omitempty"`
	Text  string `json:"text,omitempty"`
}

// Link connects boxes by id: a partner line (t "p", a and b), a child line
// (t "c", from the parents ps to c) or the siblings of a person whose
// parents are not shown (t "s", ids).
type Link struct {
	T   string   `json:"t"`
	A   string   `json:"a,omitempty"`
	B   string   `json:"b,omitempty"`
	Ps  []string `json:"ps,omitempty"`
	C   string   `json:"c,omitempty"`
	IDs []string `json:"ids,omitempty"`
	// K on a child link: "adopted", "foster" or "step"; empty by birth.
	K string `json:"k,omitempty"`
	// Extra: the line comes from a further parent beside the two main
	// parents; it runs a little lower and lands beside the other line.
	Extra bool `json:"extra,omitempty"`
	// End on a partner link: the couple divorced (drawn dashed; otherwise solid).
	End bool `json:"end,omitempty"`
	// Wed: with details, the wedding of a couple.
	Wed *Fact `json:"wed,omitempty"`
}

// Chart is a laid-out family tree.
type Chart struct {
	Title       string  `json:"title,omitempty"`
	Root        string  `json:"root,omitempty"`
	View        string  `json:"view"`
	Generations int     `json:"generations"`
	Width       float64 `json:"width"`
	Height      float64 `json:"height"`
	Boxes       []Box   `json:"boxes"`
	Links       []Link  `json:"links"`
	// Missing names people the chart could not find.
	Missing string `json:"missing,omitempty"`
}

// Sizes, shared with the frontend (frontend/index.ts).
const (
	boxW, boxH = 176.0, 60.0
	partnerGap = 12.0  // between partners
	extraDrop  = 10.0  // a further parent's line runs this much lower
	extraShift = 28.0  // and lands this far beside the middle of the child
	sibGap     = 22.0  // between siblings and their families
	branchGap  = 46.0  // between the father's and the mother's side
	rowH       = 120.0 // from one generation to the next
	margin     = 16.0
)

// lnode is a person placed in a block; row 0 is the block's own generation.
type lnode struct {
	p    *Person
	x    float64
	row  int
	role string
	side string
	of   *Person // siblings: the person they stand beside
}

// blk is a part of the chart with the outline of each row (contour packing).
type blk struct {
	nodes    []lnode
	links    []plink
	min, max map[int]float64
	// out are siblings of an inner ancestor (a father's mother, a mother's
	// father) that go on the outer side of the whole branch. A branch that
	// is itself the inner one of its child hands them on, so they never
	// stand between two partners' families (ADR-0117).
	out []outSib
}

// outSib is a sibling waiting for its place: row is relative to the block,
// of is the ancestor they are a sibling of.
type outSib struct {
	p, of *Person
	row   int
}

// plink is a link between people before ids are known.
type plink struct {
	t    string
	a, b *Person
	ps   []*Person
	c    *Person
	ids  []*Person
	// extra: a child line from a further parent (a step or adoptive parent
	// beside the two main parents).
	extra bool
	// k on a sibling line: "step" or "foster".
	k string
}

func newBlk() *blk { return &blk{min: map[int]float64{}, max: map[int]float64{}} }

func (b *blk) add(n lnode) {
	b.nodes = append(b.nodes, n)
	if v, ok := b.min[n.row]; !ok || n.x < v {
		b.min[n.row] = n.x
	}
	if v, ok := b.max[n.row]; !ok || n.x+boxW > v {
		b.max[n.row] = n.x + boxW
	}
}

func (b *blk) shift(dx float64, dr int) *blk {
	o := newBlk()
	for _, n := range b.nodes {
		n.x += dx
		n.row += dr
		o.add(n)
	}
	o.links = b.links
	for _, s := range b.out {
		s.row += dr
		o.out = append(o.out, s)
	}
	return o
}

func (b *blk) merge(o *blk) *blk {
	for _, n := range o.nodes {
		b.add(n)
	}
	b.links = append(b.links, o.links...)
	return b
}

func (b *blk) xOf(p *Person) float64 {
	for _, n := range b.nodes {
		if n.p == p {
			return n.x
		}
	}
	return 0
}

// rightOf is the smallest dx that puts o right of b on every shared row.
func rightOf(b, o *blk, gap func(row int) float64) float64 {
	dx := math.Inf(-1)
	for r, bmax := range b.max {
		if omin, ok := o.min[r]; ok {
			dx = max(dx, bmax-omin+gap(r))
		}
	}
	if math.IsInf(dx, -1) {
		return 0
	}
	return dx
}

func gapOf(g float64) func(int) float64 { return func(int) float64 { return g } }

// layouter places one chart.
type layouter struct {
	f      *Family
	s      Spec
	pv     Privacy
	placed map[*Person]bool
}

func (l *layouter) skip(p *Person) bool { return l.placed[p] || l.pv.Hidden(p) }

// opt is a toggle of the block for the person, if any.
func (l *layouter) opt(p *Person, what string) (bool, bool) {
	if p.Slug == "" || l.pv.Anonymous(p) {
		return false, false
	}
	v, ok := l.s.Toggles[p.Slug][what]
	return v, ok
}

func (l *layouter) up(p *Person, d int) bool {
	if v, ok := l.opt(p, "parents"); ok {
		return v
	}
	return l.s.View != "descendants" && d < l.s.Generations-1
}

func (l *layouter) sibs(p *Person, d int) bool {
	if v, ok := l.opt(p, "siblings"); ok {
		return v
	}
	return l.s.View == "family" && d == 0
}

func (l *layouter) downDefault() int {
	switch l.s.View {
	case "ancestors":
		return 0
	case "family":
		return min(2, l.s.Generations-1)
	}
	return l.s.Generations - 1
}

// desc is a person with partners and, while open, their children below.
func (l *layouter) desc(p *Person, depth, def int, role, side string, of *Person) *blk {
	b := newBlk()
	l.placed[p] = true
	b.add(lnode{p: p, role: role, side: side, of: of})
	var parts []*Person
	for _, pa := range p.Partners {
		if l.skip(pa.With) {
			continue
		}
		l.placed[pa.With] = true
		parts = append(parts, pa.With)
		b.add(lnode{p: pa.With, x: float64(len(parts)) * (boxW + partnerGap), role: "partner"})
		b.links = append(b.links, plink{t: "p", a: p, b: pa.With})
	}
	open := depth < def
	if v, ok := l.opt(p, "children"); ok {
		open = v
	}
	if !open {
		return b
	}
	var kids []*Person
	for _, k := range p.Children {
		if !l.skip(k) {
			kids = append(kids, k)
		}
	}
	if len(kids) == 0 {
		return b
	}
	var g *blk
	for _, k := range kids {
		kb := l.desc(k, depth+1, def, "desc", "", nil).shift(0, 1)
		if g == nil {
			g = kb
		} else {
			g = g.merge(kb.shift(rightOf(g, kb, gapOf(sibGap)), 0))
		}
	}
	lo, hi := math.Inf(1), math.Inf(-1)
	for _, k := range kids {
		x := g.xOf(k)
		lo, hi = min(lo, x), max(hi, x)
	}
	cc := (lo + hi + boxW) / 2
	uc := boxW / 2
	if len(parts) > 0 {
		uc = boxW + partnerGap/2
	}
	b.merge(g.shift(uc-cc, 0))
	for _, k := range kids {
		var ps []*Person
		for _, par := range k.Parents {
			if par == p || contains(parts, par) {
				ps = append(ps, par)
			}
		}
		b.links = append(b.links, plink{t: "c", ps: ps, c: k})
	}
	return b
}

// anc adds the siblings of p beside the core block and, while open, p's
// parents above with their own siblings and parents (father left, mother right).
// outer is the side of the branch (the father's ancestors left, the mother's
// right; empty for the focus): siblings of an ancestor on the inner side are
// handed to the caller in out, which puts them outside the whole branch, so
// no other family comes between a couple.
func (l *layouter) anc(p *Person, core *blk, side, outer string, d int) *blk {
	g := core
	var sibs []*Person
	only := l.sideParent(p, d)
	if l.sibs(p, d) {
		for _, s := range l.f.Siblings(p) {
			if only != nil && !hasAny(s.Parents, only) {
				continue // a half-sibling through the other side
			}
			if !l.skip(s) {
				sibs = append(sibs, s)
				l.placed[s] = true // before their families are laid out
			}
		}
	}
	var left, right, deferred []*Person
	switch {
	case outer != "" && side != outer:
		deferred = append(deferred, sibs...)
		sort.SliceStable(deferred, func(i, j int) bool { return deferred[i].Birth.Sort() < deferred[j].Birth.Sort() })
	case side == "left":
		left = append(left, sibs...)
	case side == "right":
		right = append(right, sibs...)
	default:
		me := p.Birth.Sort()
		for _, s := range sibs {
			if s.Birth.Sort() < me {
				left = append(left, s)
			} else {
				right = append(right, s)
			}
		}
	}
	sort.SliceStable(left, func(i, j int) bool { return left[i].Birth.Sort() > left[j].Birth.Sort() })
	sort.SliceStable(right, func(i, j int) bool { return right[i].Birth.Sort() < right[j].Birth.Sort() })
	sibSide := side
	if sibSide == "both" {
		sibSide = ""
	}
	for _, s := range right {
		sb := l.desc(s, 0, 0, "sib", sibSide, p)
		g = g.merge(sb.shift(rightOf(g, sb, gapOf(sibGap)), 0))
	}
	for _, s := range left {
		sb := l.desc(s, 0, 0, "sib", sibSide, p)
		g = g.merge(sb.shift(-rightOf(sb, g, gapOf(sibGap)), 0))
	}
	for _, s := range deferred {
		g.out = append(g.out, outSib{p: s, of: p})
	}
	row0 := append([]*Person{p}, sibs...)
	shown := append(append([]*Person{p}, left...), right...)
	var parents []*Person
	for _, par := range parentsOrdered(p) {
		if !l.skip(par) {
			parents = append(parents, par)
		}
	}
	if len(parents) == 0 || !l.up(p, d) {
		if len(sibs) > 0 {
			g.links = append(g.links, plink{t: "s", ids: row0})
		}
		return g
	}
	parents, extras := mainParents(p, parents)
	if only != nil {
		// One side only: that parent, with the further parents who are its partners.
		keep := []*Person{}
		for _, x := range extras {
			if partnerOf(only, x) {
				keep = append(keep, x)
			}
		}
		parents, extras = []*Person{only}, keep
	}
	for _, par := range append(append([]*Person(nil), parents...), extras...) {
		l.placed[par] = true
	}
	f := parents[0]
	var m *Person
	if len(parents) == 2 {
		m = parents[1]
	}
	// Further parents (a step father, an adoptive mother …) stand right
	// beside the main parent they are a partner of, inside that parent's
	// block, so the parent's own siblings move outwards, not between them.
	fcore := l.unit(f, "left")
	var mcore *blk
	if m != nil {
		mcore = l.unit(m, "right")
	}
	for _, x := range extras {
		eb := l.unit(x, "")
		eb.nodes[0].role = "partner"
		if mcore == nil || partnerOf(f, x) && !partnerOf(m, x) {
			if mcore == nil {
				fcore = fcore.merge(eb.shift(rightOf(fcore, eb, gapOf(partnerGap)), 0))
			} else {
				fcore = fcore.merge(eb.shift(-rightOf(eb, fcore, gapOf(partnerGap)), 0))
			}
			if partnerOf(f, x) {
				fcore.links = append(fcore.links, plink{t: "p", a: x, b: f})
			}
		} else {
			mcore = mcore.merge(eb.shift(rightOf(mcore, eb, gapOf(partnerGap)), 0))
			if partnerOf(m, x) {
				mcore.links = append(mcore.links, plink{t: "p", a: m, b: x})
			}
		}
	}
	fo, mo := outer, outer
	if outer == "" {
		fo, mo = "left", "right"
	}
	FB := l.anc(f, fcore, "left", fo, d+1)
	var MB *blk
	if m != nil {
		MB = l.anc(m, mcore, "right", mo, d+1)
	}
	mx := 0.0
	if MB != nil {
		tight := FB.max[0] == boxW && MB.min[0] == 0
		mx = rightOf(FB, MB, func(r int) float64 {
			if r == 0 && tight {
				return partnerGap
			}
			return branchGap
		})
	}
	lo, hi := math.Inf(1), math.Inf(-1)
	for _, k := range shown {
		x := g.xOf(k)
		lo, hi = min(lo, x), max(hi, x)
	}
	c := (lo + hi + boxW) / 2
	pm := boxW / 2
	if MB != nil {
		pm = (mx + boxW) / 2
	}
	dx := c - pm
	Fs := FB.shift(dx, -1)
	var Ms *blk
	if MB != nil {
		Ms = MB.shift(dx+mx, -1)
	}
	dl, dr := 0.0, 0.0
	for r, v := range Fs.max {
		if gm, ok := g.min[r]; ok {
			dl = max(dl, v-gm+branchGap)
		}
	}
	if Ms != nil {
		for r, v := range Ms.min {
			if gm, ok := g.max[r]; ok {
				dr = max(dr, gm-v+branchGap)
			}
		}
	}
	g = g.merge(Fs.shift(-dl, 0))
	if Ms != nil {
		g = g.merge(Ms.shift(dr, 0))
		g.links = append(g.links, plink{t: "p", a: f, b: m})
	}
	// Siblings of inner ancestors go outside the whole branch, the oldest
	// outermost. An inner branch (the father's side of a mother) hands them
	// on: its outer side faces the other parent's family.
	var outs []outSib
	for _, pb := range []*blk{Fs, Ms} {
		if pb != nil {
			outs = append(outs, pb.out...)
		}
	}
	if outer != "" && side != outer {
		g.out = append(g.out, outs...)
		outs = nil
	}
	if outer == "left" {
		for i := len(outs) - 1; i >= 0; i-- {
			o := outs[i]
			sb := l.desc(o.p, 0, 0, "sib", "left", o.of).shift(0, o.row)
			g = g.merge(sb.shift(-rightOf(sb, g, gapOf(sibGap)), 0))
		}
	} else {
		for _, o := range outs {
			sb := l.desc(o.p, 0, 0, "sib", "right", o.of).shift(0, o.row)
			g = g.merge(sb.shift(rightOf(g, sb, gapOf(sibGap)), 0))
		}
	}
	for _, x := range extras {
		for _, k := range row0 {
			if contains(k.Parents, x) {
				g.links = append(g.links, plink{t: "c", ps: []*Person{x}, c: k, extra: true})
			}
		}
	}
	for _, k := range row0 {
		var ps []*Person
		for _, par := range k.Parents {
			if par == f || par == m {
				ps = append(ps, par)
			}
		}
		if len(ps) > 0 {
			g.links = append(g.links, plink{t: "c", ps: ps, c: k})
		}
	}
	// Siblings without a parent shown (step siblings, siblings recorded
	// without parents) hang on a line from the person.
	for _, s := range sibs {
		if !hasAny(s.Parents, f, m) && !hasAny(s.Parents, extras...) {
			g.links = append(g.links, plink{t: "s", ids: []*Person{p, s}, k: p.SibRel(s)})
		}
	}
	return g
}

// hasAny tells whether list holds one of ps (nil ignored).
// sideParent is the one parent of the start person whose side the block
// keeps (Spec.Side), or nil.
func (l *layouter) sideParent(p *Person, d int) *Person {
	if d != 0 || l.s.Side == "" {
		return nil
	}
	var cand []*Person
	for _, par := range parentsOrdered(p) {
		if !l.pv.Hidden(par) {
			cand = append(cand, par)
		}
	}
	main, _ := mainParents(p, cand)
	want := map[string]string{"mother": "female", "father": "male"}[l.s.Side]
	for _, par := range main {
		if attr(par.Entity, "sex") == want {
			return par
		}
	}
	// Unknown sex: fathers stand left, mothers right.
	if len(main) == 2 {
		if l.s.Side == "mother" {
			return main[1]
		}
		return main[0]
	}
	return nil
}

func hasAny(list []*Person, ps ...*Person) bool {
	for _, p := range ps {
		if p != nil && contains(list, p) {
			return true
		}
	}
	return false
}

func (l *layouter) unit(p *Person, side string) *blk {
	b := newBlk()
	b.add(lnode{p: p, role: "line", side: side})
	return b
}

// Layout builds and places the chart of a spec.
func Layout(f *Family, s Spec, pv Privacy, lang string) Chart {
	if s.View == "" || s.View == "map" {
		// The origin map is drawn in the browser; the picture shows the ancestors.
		s.View = "ancestors"
	}
	if s.Generations < 1 || s.Generations > 8 {
		s.Generations = 4
	}
	ch := Chart{Title: s.Title, View: s.View, Generations: s.Generations, Boxes: []Box{}, Links: []Link{}}
	root := f.Find(s.Root)
	if root == nil {
		ch.Missing = s.Root
		return ch
	}
	ch.Root = root.Slug
	l := &layouter{f: f, s: s, pv: pv, placed: map[*Person]bool{}}
	core := l.desc(root, 0, l.downDefault(), "focus", "", nil)
	b := l.anc(root, core, "both", "", 0)

	// Positions: top left at the margin.
	minX, minRow := math.Inf(1), math.MaxInt
	for _, n := range b.nodes {
		minX = min(minX, n.x)
		minRow = min(minRow, n.row)
	}
	ids := map[*Person]string{}
	shown := map[*Person]bool{}
	anon := 0
	for _, n := range b.nodes {
		if shown[n.p] {
			continue
		}
		shown[n.p] = true
		x := n.x - minX + margin
		y := float64(n.row-minRow)*rowH + margin
		bx := box(n.p, pv, lang)
		if s.Details && !bx.Anonymous {
			bx.Facts = facts(n.p, lang)
		}
		bx.X, bx.Y, bx.W, bx.H = x, y, boxW, boxH
		bx.Role, bx.Side, bx.Root = n.role, n.side, n.p == root
		if bx.Anonymous {
			anon++
			bx.ID = fmt.Sprintf("~%d", anon)
		} else {
			bx.ID = n.p.Slug
		}
		ids[n.p] = bx.ID
		if n.role == "sib" && n.of != nil {
			bx.Sib = n.p.SibRel(n.of)
			bx.Half = bx.Sib == "half" || bx.Sib == "" && halfSiblings(n.p, n.of)
		}
		ch.Boxes = append(ch.Boxes, bx)
		ch.Width = max(ch.Width, x+boxW+margin)
		ch.Height = max(ch.Height, y+boxH+margin)
	}
	// Handles need to know who is shown.
	for i := range ch.Boxes {
		bx := &ch.Boxes[i]
		if bx.Anonymous {
			continue
		}
		bx.Handles = l.handles(f.BySlug[bx.Slug], bx.Role, shown)
	}
	for _, pl := range b.links {
		switch pl.t {
		case "p":
			if ids[pl.a] != "" && ids[pl.b] != "" {
				end := !pv.Anonymous(pl.a) && !pv.Anonymous(pl.b) && divorced(pl.a, pl.b)
				lk := Link{T: "p", A: ids[pl.a], B: ids[pl.b], End: end}
				if s.Details && !pv.Anonymous(pl.a) && !pv.Anonymous(pl.b) {
					lk.Wed = wedding(pl.a, pl.b, lang)
				}
				ch.Links = append(ch.Links, lk)
			}
		case "c":
			var ps []string
			var pars []*Person
			for _, p := range pl.ps {
				if ids[p] != "" {
					ps = append(ps, ids[p])
					pars = append(pars, p)
				}
			}
			if ids[pl.c] != "" && len(ps) > 0 {
				k := ""
				if !pv.Anonymous(pl.c) { // adoption is private for living people
					k = pl.c.RelToAny(pars)
				}
				ch.Links = append(ch.Links, Link{T: "c", Ps: ps, C: ids[pl.c], K: k, Extra: pl.extra})
				if k != "" && !pl.extra {
					for i := range ch.Boxes {
						if ch.Boxes[i].ID == ids[pl.c] {
							ch.Boxes[i].Rel = k
						}
					}
				}
			}
		case "s":
			var xs []string
			for _, p := range pl.ids {
				if ids[p] != "" {
					xs = append(xs, ids[p])
				}
			}
			if len(xs) > 1 {
				k := ""
				if pl.k == "step" || pl.k == "foster" {
					k = pl.k
				}
				ch.Links = append(ch.Links, Link{T: "s", IDs: xs, K: k})
			}
		}
	}
	centerCoupleHandles(&ch)
	return ch
}

// centerCoupleHandles puts the children's handle of a person with exactly
// one partner shown right beside them in the middle of the couple, where
// the line to the children starts.
func centerCoupleHandles(ch *Chart) {
	at := map[string]int{}
	for i, b := range ch.Boxes {
		at[b.ID] = i
	}
	partners := map[string][]string{}
	for _, l := range ch.Links {
		if l.T == "p" {
			partners[l.A] = append(partners[l.A], l.B)
			partners[l.B] = append(partners[l.B], l.A)
		}
	}
	for i := range ch.Boxes {
		b := &ch.Boxes[i]
		ps := partners[b.ID]
		if len(ps) != 1 {
			continue
		}
		j, ok := at[ps[0]]
		if !ok {
			continue
		}
		o := ch.Boxes[j]
		if o.Y != b.Y || math.Abs(o.X-b.X)-boxW > partnerGap+2 {
			continue
		}
		for k := range b.Handles {
			if b.Handles[k].Act == "down" {
				b.Handles[k].Dx = (o.X - b.X) / 2
			}
		}
	}
}

// DrawOrder puts boxes whose children button sits between two partners
// last, so the partner's box does not cover the button.
func DrawOrder(boxes []Box) []Box {
	out := make([]Box, 0, len(boxes))
	var late []Box
	for _, b := range boxes {
		if slices.ContainsFunc(b.Handles, func(h Handle) bool { return h.Dx != 0 }) {
			late = append(late, b)
		} else {
			out = append(out, b)
		}
	}
	return append(out, late...)
}

// handles are the buttons of a box (the same rules as the prototype).
func (l *layouter) handles(p *Person, role string, shown map[*Person]bool) []Handle {
	if p == nil {
		return nil
	}
	visible := func(list []*Person) (n int, any bool) {
		for _, q := range list {
			if l.pv.Hidden(q) {
				continue
			}
			n++
			if shown[q] {
				any = true
			}
		}
		return
	}
	var out []Handle
	line := role == "line" || role == "focus"
	if n, open := visible(p.Parents); n > 0 {
		if line {
			out = append(out, Handle{Act: "up", Open: open})
		} else if !open {
			out = append(out, Handle{Act: "tree"})
		}
	}
	if line {
		if n, open := visible(l.f.Siblings(p)); n > 0 {
			out = append(out, Handle{Act: "sibs", Open: open, N: n})
		}
	}
	if role != "line" && role != "partner" {
		if n, open := visible(p.Children); n > 0 {
			out = append(out, Handle{Act: "down", Open: open, N: n})
		}
	}
	return out
}

func box(p *Person, pv Privacy, lang string) Box {
	b := Box{Slug: p.Slug}
	if pv.Anonymous(p) {
		b.Anonymous, b.Slug = true, ""
		b.Name = map[bool]string{true: "Lebende Person", false: "Living person"}[lang == "de"]
		return b
	}
	b.Name, b.Life, b.Sex = strings.TrimSpace(p.Given()+" "+p.Surname()), p.Life(), attr(p.Entity, "sex")
	if b.Name == "" {
		b.Name = p.Name
	}
	if bn := attr(p.Entity, "birth_name"); bn != "" && !strings.EqualFold(bn, p.Surname()) {
		b.Born = map[bool]string{true: "geb. ", false: "born "}[lang == "de"] + bn
	}
	if pl := p.PlaceOf(relBorn); pl != nil {
		b.Place = pl.Place.Name
	} else if pl := p.PlaceOf(relBaptized); pl != nil {
		b.Place = pl.Place.Name
	}
	return b
}

// facts are a person's printed details: birth (else baptism), death (else
// burial) with full date and place, and the occupation.
func facts(p *Person, lang string) []Fact {
	var out []Fact
	ev := func(k string, d Date, rel string) bool {
		f := Fact{K: k, Date: d.Format(lang)}
		if pl := p.PlaceOf(rel); pl != nil {
			f.Place = pl.Place.Name
		}
		if f.Date == "" && f.Place == "" {
			return false
		}
		out = append(out, f)
		return true
	}
	if !ev("birth", p.Birth, relBorn) {
		ev("baptism", p.Baptism, relBaptized)
	}
	if !ev("death", p.Death, relDied) {
		ev("burial", p.Burial, relBuried)
	}
	if o := attr(p.Entity, "occupation"); o != "" {
		out = append(out, Fact{K: "occupation", Text: o})
	}
	return out
}

// wedding of a couple with date and place, nil if nothing is recorded.
func wedding(a, b *Person, lang string) *Fact {
	for _, pa := range a.Partners {
		if pa.With != b {
			continue
		}
		f := Fact{K: "wedding", Date: ParseDate(edgeAttr(pa.Attrs, "wedding_date")).Format(lang), Place: edgeAttr(pa.Attrs, "wedding_place")}
		if f.Date != "" || f.Place != "" {
			return &f
		}
	}
	return nil
}

// halfSiblings: both have known parents and they differ.
func halfSiblings(a, b *Person) bool {
	if len(a.Parents) == 0 || len(b.Parents) == 0 {
		return false
	}
	if len(a.Parents) != len(b.Parents) {
		return true
	}
	for _, p := range a.Parents {
		if !contains(b.Parents, p) {
			return true
		}
	}
	return false
}

// mainParents picks the two parents drawn above a person: parents by
// birth first, then a pair of father and mother, then partners. The others
// come back as extras (at most two), drawn beside them.
func mainParents(p *Person, parents []*Person) (main, extras []*Person) {
	if len(parents) <= 2 {
		return orderBySex(parents), nil
	}
	bio := func(q *Person) bool { return p.RelTo(q) == "" }
	cand := append([]*Person(nil), parents...)
	sort.SliceStable(cand, func(i, j int) bool { return bio(cand[i]) && !bio(cand[j]) })
	first := cand[0]
	best, score := -1, -1
	for i, q := range cand[1:] {
		s := 0
		if bio(q) == bio(first) {
			s += 4
		}
		if partnerOf(first, q) {
			s += 2
		}
		if sexRank(q) != sexRank(first) && sexRank(q) < 2 && sexRank(first) < 2 {
			s++
		}
		if s > score {
			best, score = i+1, s
		}
	}
	main = orderBySex([]*Person{first, cand[best]})
	for _, q := range parents {
		if q != main[0] && q != main[1] && len(extras) < 2 {
			extras = append(extras, q)
		}
	}
	return main, extras
}

// divorced: the partnership of a and b has a divorce date.
func divorced(a, b *Person) bool {
	for _, pa := range a.Partners {
		if pa.With == b {
			if v, ok := pa.Attrs["divorce_date"]; ok && v != nil && v != "" {
				return true
			}
		}
	}
	return false
}

func partnerOf(a, b *Person) bool {
	for _, pa := range a.Partners {
		if pa.With == b {
			return true
		}
	}
	return false
}

func sexRank(q *Person) int {
	switch attr(q.Entity, "sex") {
	case "male":
		return 0
	case "female":
		return 1
	}
	return 2
}

func orderBySex(ps []*Person) []*Person {
	out := append([]*Person(nil), ps...)
	sort.SliceStable(out, func(i, j int) bool { return sexRank(out[i]) < sexRank(out[j]) })
	return out
}

// parentsOrdered puts fathers left of mothers.
func parentsOrdered(p *Person) []*Person {
	out := append([]*Person(nil), p.Parents...)
	rank := func(q *Person) int {
		switch attr(q.Entity, "sex") {
		case "male":
			return 0
		case "female":
			return 1
		}
		return 2
	}
	sort.SliceStable(out, func(i, j int) bool { return rank(out[i]) < rank(out[j]) })
	return out
}

func esc(s string) string {
	r := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;")
	return r.Replace(s)
}

func clip(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}

func num(f float64) string { return strconv.FormatFloat(f, 'f', 1, 64) }

type pt struct{ x, y float64 }

// LinkPath is the SVG path of a link (the frontend has the same function).
func LinkPath(l Link, pos map[string]pt) string {
	switch l.T {
	case "p":
		a, okA := pos[l.A]
		b, okB := pos[l.B]
		if !okA || !okB {
			return ""
		}
		if a.x > b.x {
			a, b = b, a
		}
		if b.x-a.x-boxW > partnerGap+2 { // others stand between: a bracket above
			return fmt.Sprintf("M%s %sV%sH%sV%s", num(a.x+boxW-18), num(a.y), num(a.y-11), num(b.x+18), num(b.y))
		}
		return fmt.Sprintf("M%s %sH%s", num(a.x+boxW), num(a.y+boxH/2), num(b.x))
	case "s":
		var ps []pt
		for _, id := range l.IDs {
			if p, ok := pos[id]; ok {
				ps = append(ps, p)
			}
		}
		if len(ps) < 2 {
			return ""
		}
		sort.Slice(ps, func(i, j int) bool { return ps[i].x < ps[j].x })
		y := ps[0].y - 14
		var b strings.Builder
		fmt.Fprintf(&b, "M%s %sV%sH%sV%s", num(ps[0].x+boxW/2), num(ps[0].y), num(y), num(ps[len(ps)-1].x+boxW/2), num(ps[0].y))
		for _, p := range ps[1 : len(ps)-1] {
			fmt.Fprintf(&b, "M%s %sV%s", num(p.x+boxW/2), num(y), num(p.y))
		}
		return b.String()
	}
	c, ok := pos[l.C]
	if !ok {
		return ""
	}
	var ps []pt
	for _, id := range l.Ps {
		if p, ok := pos[id]; ok {
			ps = append(ps, p)
		}
	}
	if len(ps) == 0 {
		return ""
	}
	L, R := ps[0], ps[0]
	if len(ps) == 2 {
		L, R = ps[0], ps[1]
		if L.x > R.x {
			L, R = R, L
		}
	}
	bus, cx := c.y-(rowH-boxH)/2+4, c.x+boxW/2
	var stem string
	switch {
	case len(ps) == 2 && R.x-L.x-boxW <= partnerGap+2:
		stem = fmt.Sprintf("M%s %sV%sH%s", num((L.x+boxW+R.x)/2), num(L.y+boxH/2), num(bus), num(cx))
	case len(ps) == 2:
		// Parents far apart: a fork from both of them, the children hang from it.
		lx, rx := L.x+boxW/2, R.x+boxW/2
		stem = fmt.Sprintf("M%s %sV%sH%sV%s", num(lx), num(L.y+boxH), num(bus), num(rx), num(R.y+boxH))
		if cx < lx || cx > rx {
			end := rx
			if cx < lx {
				end = lx
			}
			stem += fmt.Sprintf("M%s %sH%s", num(end), num(bus), num(cx))
		}
	default:
		sx := L.x + boxW/2
		if l.Extra { // a further parent: its own line, a little lower, landing beside the main one
			bus += extraDrop
			if sx < cx {
				cx -= extraShift
			} else {
				cx += extraShift
			}
		}
		stem = fmt.Sprintf("M%s %sV%sH%s", num(sx), num(L.y+boxH), num(bus), num(cx))
	}
	return stem + fmt.Sprintf("M%s %sV%s", num(cx), num(bus), num(c.y))
}

// ChildPathParts splits a child link into the stem from the parents (shared
// with siblings, drawn solid) and the drop to the child.
func ChildPathParts(d string) (stem, drop string) {
	if i := strings.LastIndex(d, "M"); i > 0 {
		return d[:i], d[i:]
	}
	return d, ""
}

// HandleLabel is the text of a handle ("+", "−", "+3", "↑").
func HandleLabel(h Handle) string {
	switch {
	case h.Act == "tree":
		return "↑"
	case h.Open:
		return "−"
	case h.Act == "up":
		return "+"
	}
	return "+" + strconv.Itoa(h.N)
}

// HandleRect is where a handle sits relative to its box: x, y, width.
func HandleRect(h Handle, side string) (float64, float64, float64) {
	w := max(22.0, 8+float64(len([]rune(HandleLabel(h))))*7)
	x, y := boxW/2-w/2, -9.0
	switch h.Act {
	case "down":
		x += h.Dx
		y = boxH - 7
	case "sibs":
		y = boxH/2 - 8
		if side == "right" {
			x = boxW - 8
		} else {
			x = -w + 8
		}
	}
	return x, y, w
}

// SVG draws the chart with the host's colour variables (light and dark).
// Closed branches show their handles so readers see that there is more.
func SVG(ch Chart, lang string) string {
	var b strings.Builder
	top := 0.0
	if ch.Title != "" {
		top = 30
	}
	w, h := max(ch.Width, 240), ch.Height+top
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %s %s" width="%s" style="max-width:100%%;height:auto;font-family:var(--font-body,system-ui,sans-serif)">`, num(w), num(h), num(w))
	if ch.Title != "" {
		fmt.Fprintf(&b, `<text x="%s" y="20" style="font-size:15px;font-weight:600;fill:var(--fg)">%s</text>`, num(margin), esc(ch.Title))
	}
	fmt.Fprintf(&b, `<g transform="translate(0,%s)">`, num(top))
	pos := map[string]pt{}
	for _, x := range ch.Boxes {
		pos[x.ID] = pt{x.X, x.Y}
	}
	for _, l := range ch.Links {
		d := LinkPath(l, pos)
		if d == "" {
			continue
		}
		dash, op := "", ".55"
		switch l.T {
		case "p":
			if l.End {
				dash = ";stroke-dasharray:3 3"
			}
		case "s":
			dash = ";stroke-dasharray:1 3"
			if l.K != "" { // step or foster siblings
				dash, op = ";stroke-dasharray:"+RelDash(l.K)+";stroke-linecap:round", ".9"
			}
		}
		if l.T == "s" {
			// styled above
		} else if l.K != "" && l.Extra { // a further parent's own line: styled all the way
			dash, op = ";stroke-dasharray:"+RelDash(l.K)+";stroke-linecap:round", ".9"
		} else if l.K != "" {
			stem, drop := ChildPathParts(d)
			fmt.Fprintf(&b, `<path d="%s" style="fill:none;stroke:var(--muted);stroke-opacity:.55;stroke-width:1.4"/>`, stem)
			d, dash, op = drop, ";stroke-dasharray:"+RelDash(l.K)+";stroke-linecap:round", ".9"
		}
		fmt.Fprintf(&b, `<path d="%s" style="fill:none;stroke:var(--muted);stroke-opacity:%s;stroke-width:1.4%s"/>`, d, op, dash)
	}
	for _, x := range DrawOrder(ch.Boxes) {
		stripe := "var(--line)"
		switch x.Sex {
		case "male":
			stripe = "var(--tc-blue)"
		case "female":
			stripe = "var(--tc-pink)"
		}
		if x.Anonymous {
			stripe = "var(--line)"
		}
		stroke, sw := "var(--line)", "1"
		if x.Root {
			stroke, sw = "var(--accent)", "2.5"
		}
		fmt.Fprintf(&b, `<g transform="translate(%s,%s)">`, num(x.X), num(x.Y))
		fmt.Fprintf(&b, `<rect width="%s" height="%s" rx="9" style="fill:var(--surface);stroke:%s;stroke-width:%s"/>`, num(boxW), num(boxH), stroke, sw)
		fmt.Fprintf(&b, `<rect x="0" y="9" width="3.5" height="%s" rx="1.5" style="fill:%s"/>`, num(boxH-18), stripe)
		for i, t := range BoxLines(x) {
			st := "font-size:11.5px;fill:var(--muted)"
			if i == 0 {
				st = "font-size:12.5px;font-weight:600;fill:var(--fg)"
			}
			fmt.Fprintf(&b, `<text x="13" y="%s" style="%s">%s</text>`, num(21+float64(i)*16), st, esc(t))
		}
		if x.Half {
			fmt.Fprintf(&b, `<text x="%s" y="17" text-anchor="end" style="font-size:10px;font-weight:700;fill:var(--muted)">½</text>`, num(boxW-10))
		}
		if t, k := RelLabel(x.Rel, lang), x.Rel; t != "" || x.Sib == "step" || x.Sib == "foster" {
			if t == "" {
				t, k = SibLabel(x.Sib, x.Sex, lang), x.Sib
			}
			pw := RelPillWidth(t)
			fmt.Fprintf(&b, `<rect x="%s" y="-7" width="%s" height="14" rx="7" style="fill:var(--surface);stroke:var(--muted);stroke-dasharray:%s"/>`, num(boxW-10-pw), num(pw), RelDash(k))
			fmt.Fprintf(&b, `<text x="%s" y="3.5" text-anchor="middle" style="font-size:9.5px;font-weight:600;fill:var(--muted)">%s</text>`, num(boxW-10-pw/2), esc(t))
		}
		for _, hd := range x.Handles {
			if hd.Open {
				continue
			}
			hx, hy, hw := HandleRect(hd, x.Side)
			fmt.Fprintf(&b, `<rect x="%s" y="%s" width="%s" height="16" rx="8" style="fill:var(--surface);stroke:var(--line)"/>`, num(hx), num(hy), num(hw))
			fmt.Fprintf(&b, `<text x="%s" y="%s" text-anchor="middle" style="font-size:10.5px;font-weight:700;fill:var(--muted)">%s</text>`, num(hx+hw/2), num(hy+11.5), esc(HandleLabel(hd)))
		}
		b.WriteString(`</g>`)
	}
	b.WriteString(`</g></svg>`)
	return b.String()
}

// RelDash is the line pattern of a child that is not a child by birth:
// adopted dashed, foster dotted, step dash-dot.
func RelDash(k string) string {
	switch k {
	case "adopted":
		return "6 4"
	case "foster":
		return "0.5 4"
	}
	return "8 3 1 3"
}

// RelLabel is the marker on the box of an adopted, foster or step child.
func RelLabel(k, lang string) string {
	de := lang == "de"
	switch k {
	case "adopted":
		return map[bool]string{true: "adoptiert", false: "adopted"}[de]
	case "foster":
		return map[bool]string{true: "Pflegekind", false: "foster"}[de]
	case "step":
		return map[bool]string{true: "Stiefkind", false: "stepchild"}[de]
	}
	return ""
}

// SibLabel is the marker on the box of a step or foster sibling.
func SibLabel(k, sex, lang string) string {
	words := map[string][3]string{ // male, female, unknown
		"step|de":   {"Stiefbruder", "Stiefschwester", "Stiefgeschwister"},
		"step|en":   {"stepbrother", "stepsister", "step-sibling"},
		"foster|de": {"Pflegebruder", "Pflegeschwester", "Pflegegeschwister"},
		"foster|en": {"foster brother", "foster sister", "foster sibling"},
	}
	l := "en"
	if lang == "de" {
		l = "de"
	}
	w, ok := words[k+"|"+l]
	if !ok {
		return ""
	}
	switch sex {
	case "male":
		return w[0]
	case "female":
		return w[1]
	}
	return w[2]
}

// RelPillWidth is the width of the marker for a label.
func RelPillWidth(t string) float64 { return float64(len([]rune(t)))*5.4 + 12 }

// BoxLines are the text lines of a box: name, life with birth name, place.
func BoxLines(x Box) []string {
	out := []string{clip(x.Name, 24)}
	second := x.Life
	if x.Born != "" {
		if second != "" {
			second += " · "
		}
		second += x.Born
	}
	if second != "" {
		out = append(out, clip(second, 28))
	}
	if x.Place != "" {
		out = append(out, clip(x.Place, 28))
	}
	return out
}
