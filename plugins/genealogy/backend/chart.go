package main

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// Spec is a ```familytree block: a person and which way the tree grows.
type Spec struct {
	Root        string
	View        string // ancestors | descendants
	Generations int
	Title       string
}

// Problem is a finding in a block's source.
type Problem struct {
	Line    int
	Message string
}

var slugLine = regexp.MustCompile(`^@?([a-z0-9]+(?:-[a-z0-9]+)*)$`)

// ParseSpec reads the block: "@slug" or "person: @slug", "view: ancestors"
// (or descendants; German: Vorfahren, Nachkommen), "generations: 4", "title: …".
func ParseSpec(src string) (Spec, []Problem) {
	s := Spec{View: "ancestors", Generations: 4}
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
			ps = append(ps, Problem{i + 1, fmt.Sprintf("unknown line %q: write @person, view: ancestors|descendants, generations: 1–8 or title: …", l)})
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
			switch strings.ToLower(v) {
			case "ancestors", "vorfahren", "ahnen", "up", "pedigree", "ahnentafel":
				s.View = "ancestors"
			case "descendants", "nachkommen", "down", "nachfahren":
				s.View = "descendants"
			default:
				ps = append(ps, Problem{i + 1, fmt.Sprintf("view %q: write ancestors or descendants", v)})
			}
		case "generations", "generationen", "depth", "tiefe":
			n, err := strconv.Atoi(v)
			if err != nil || n < 1 || n > 8 {
				ps = append(ps, Problem{i + 1, "generations must be a number from 1 to 8"})
				continue
			}
			s.Generations = n
		case "title", "titel":
			s.Title = v
		default:
			ps = append(ps, Problem{i + 1, fmt.Sprintf("unknown key %q", k)})
		}
	}
	if s.Root == "" {
		ps = append(ps, Problem{1, "the block needs a person: @slug of a relative"})
	}
	return s, ps
}

// Box is one person in the chart.
type Box struct {
	Slug      string  `json:"slug,omitempty"`
	X         float64 `json:"x"`
	Y         float64 `json:"y"`
	W         float64 `json:"w"`
	H         float64 `json:"h"`
	Name      string  `json:"name"`
	// Born is the birth name line ("geb. Schmidt") when it differs.
	Born      string  `json:"born,omitempty"`
	Life      string  `json:"life,omitempty"`
	Place     string  `json:"place,omitempty"`
	Sex       string  `json:"sex,omitempty"`
	Root      bool    `json:"root,omitempty"`
	Anonymous bool    `json:"anonymous,omitempty"`
	// More: the person has relatives beyond the chart in its direction.
	More bool `json:"more,omitempty"`
}

// Line connects boxes (orthogonal: from, a bend at Mid, to).
type Line struct {
	X1, Y1, X2, Y2 float64
	Partner        bool `json:",omitempty"`
}

// Chart is a laid-out family tree.
type Chart struct {
	Title  string  `json:"title,omitempty"`
	View   string  `json:"view"`
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
	Boxes  []Box   `json:"boxes"`
	Lines  []Line  `json:"lines"`
	// Missing names people the chart could not find.
	Missing string `json:"missing,omitempty"`
}

const (
	boxW, boxH = 172.0, 72.0
	gapX, gapY = 18.0, 46.0
	partnerGap = 10.0
	margin     = 12.0
)

// node is a person in the tree with its parents (ancestors) or children
// (descendants) as children of the node.
type node struct {
	p        *Person
	partners []*Person
	kids     []*node
	x, w     float64 // left edge and width of the unit (person and partners)
	depth    int
	more     bool
}

// Layout builds and places the chart of a spec.
func Layout(f *Family, s Spec, pv Privacy, lang string) Chart {
	ch := Chart{Title: s.Title, View: s.View, Boxes: []Box{}, Lines: []Line{}}
	root := f.Find(s.Root)
	if root == nil {
		ch.Missing = s.Root
		return ch
	}
	seen := map[*Person]bool{}
	var build func(p *Person, depth int) *node
	build = func(p *Person, depth int) *node {
		n := &node{p: p, depth: depth}
		seen[p] = true
		var next []*Person
		if s.View == "descendants" {
			for _, pa := range p.Partners {
				if !seen[pa.With] && !pv.Hidden(pa.With) {
					n.partners = append(n.partners, pa.With)
					seen[pa.With] = true
				}
			}
			next = p.Children
		} else {
			next = parentsOrdered(p)
		}
		for _, c := range next {
			if seen[c] || pv.Hidden(c) {
				continue
			}
			if depth+1 >= s.Generations {
				n.more = true
				continue
			}
			n.kids = append(n.kids, build(c, depth+1))
		}
		return n
	}
	top := build(root, 0)
	// Leaves side by side, parents centred over their children.
	cursor := margin
	var shift func(n *node, d float64)
	shift = func(n *node, d float64) {
		n.x += d
		for _, k := range n.kids {
			shift(k, d)
		}
	}
	var place func(n *node)
	place = func(n *node) {
		n.w = boxW + float64(len(n.partners))*(boxW+partnerGap)
		if len(n.kids) == 0 {
			n.x = cursor
			cursor += n.w + gapX
			return
		}
		start := cursor
		for _, k := range n.kids {
			place(k)
		}
		first, last := n.kids[0], n.kids[len(n.kids)-1]
		mid := (first.x + first.w/2 + last.x + last.w/2) / 2
		n.x = mid - n.w/2
		// A unit wider than its children's span must not reach into the
		// subtree on its left: move the whole subtree right instead.
		if n.x < start {
			d := start - n.x
			n.x = start
			for _, k := range n.kids {
				shift(k, d)
			}
			cursor += d
		}
		cursor = max(cursor, n.x+n.w+gapX)
	}
	place(top)
	// Shift right when a wide unit sticks out on the left.
	minX := margin
	var walk func(n *node, fn func(*node))
	walk = func(n *node, fn func(*node)) {
		fn(n)
		for _, k := range n.kids {
			walk(k, fn)
		}
	}
	walk(top, func(n *node) {
		if n.x < minX {
			minX = n.x
		}
	})
	maxDepth, maxX := 0, 0.0
	walk(top, func(n *node) {
		n.x += margin - minX
		if n.depth > maxDepth {
			maxDepth = n.depth
		}
		if n.x+n.w > maxX {
			maxX = n.x + n.w
		}
	})
	yOf := func(depth int) float64 {
		if s.View == "descendants" {
			return margin + float64(depth)*(boxH+gapY)
		}
		return margin + float64(maxDepth-depth)*(boxH+gapY) // ancestors above
	}
	box := func(p *Person, x, y float64, rootBox, more bool) Box {
		b := Box{Slug: p.Slug, X: x, Y: y, W: boxW, H: boxH, Root: rootBox, More: more}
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
			b.Born = map[bool]string{true: "geb. ", false: "née "}[lang == "de"] + bn
		}
		if pl := p.PlaceOf(relBorn); pl != nil {
			b.Place = pl.Place.Name
		} else if pl := p.PlaceOf(relBaptized); pl != nil {
			b.Place = pl.Place.Name
		}
		return b
	}
	walk(top, func(n *node) {
		y := yOf(n.depth)
		ch.Boxes = append(ch.Boxes, box(n.p, n.x, y, n == top, n.more))
		for i, pa := range n.partners {
			px := n.x + float64(i+1)*(boxW+partnerGap)
			ch.Boxes = append(ch.Boxes, box(pa, px, y, false, false))
			ch.Lines = append(ch.Lines, Line{X1: px - partnerGap, Y1: y + boxH/2, X2: px, Y2: y + boxH/2, Partner: true})
		}
		// The line starts at the person (or between the person and the
		// first partner for children of a couple).
		cx := n.x + boxW/2
		if len(n.partners) > 0 {
			cx = n.x + boxW + partnerGap/2
		}
		for _, k := range n.kids {
			kx := k.x + boxW/2
			ky := yOf(k.depth)
			if s.View == "descendants" {
				ch.Lines = append(ch.Lines, Line{X1: cx, Y1: y + boxH, X2: kx, Y2: ky})
			} else {
				ch.Lines = append(ch.Lines, Line{X1: n.x + boxW/2, Y1: y, X2: kx, Y2: ky + boxH})
			}
		}
	})
	ch.Width = maxX + margin
	ch.Height = yOf(0) + boxH + margin
	if s.View == "descendants" {
		ch.Height = yOf(maxDepth) + boxH + margin
	}
	return ch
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
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && rank(out[j]) < rank(out[j-1]); j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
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

// SVG draws the chart with the host's colour variables (light and dark).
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
	for _, l := range ch.Lines {
		if l.Partner {
			fmt.Fprintf(&b, `<line x1="%s" y1="%s" x2="%s" y2="%s" style="stroke:var(--muted);stroke-width:1.5;stroke-dasharray:3 2"/>`, num(l.X1), num(l.Y1), num(l.X2), num(l.Y2))
			continue
		}
		my := (l.Y1 + l.Y2) / 2
		fmt.Fprintf(&b, `<path d="M%s %sV%sH%sV%s" style="fill:none;stroke:var(--line);stroke-width:1.5"/>`, num(l.X1), num(l.Y1), num(my), num(l.X2), num(l.Y2))
	}
	for _, x := range ch.Boxes {
		fill, stroke := "var(--surface)", "var(--line)"
		switch x.Sex {
		case "male":
			fill, stroke = "var(--tb-blue)", "var(--tc-blue)"
		case "female":
			fill, stroke = "var(--tb-pink)", "var(--tc-pink)"
		}
		if x.Anonymous {
			fill, stroke = "var(--surface)", "var(--line)"
		}
		sw := "1"
		if x.Root {
			sw = "2.5"
		}
		fmt.Fprintf(&b, `<rect x="%s" y="%s" width="%s" height="%s" rx="8" style="fill:%s;stroke:%s;stroke-width:%s"/>`, num(x.X), num(x.Y), num(x.W), num(x.H), fill, stroke, sw)
		y := x.Y + 19
		fmt.Fprintf(&b, `<text x="%s" y="%s" style="font-size:12.5px;font-weight:600;fill:var(--fg)">%s</text>`, num(x.X+9), num(y), esc(clip(x.Name, 25)))
		for _, l := range []struct{ text, style string }{{x.Born, "font-size:11.5px;fill:var(--muted)"}, {x.Life, "font-size:11.5px;fill:var(--fg)"}, {x.Place, "font-size:11px;fill:var(--muted)"}} {
			if l.text != "" {
				y += 15.5
				fmt.Fprintf(&b, `<text x="%s" y="%s" style="%s">%s</text>`, num(x.X+9), num(y), l.style, esc(clip(l.text, 27)))
			}
		}
		if x.More {
			mx, my := x.X+x.W-14, x.Y+8
			if ch.View == "descendants" {
				my = x.Y + x.H - 14
			}
			fmt.Fprintf(&b, `<text x="%s" y="%s" style="font-size:11px;fill:var(--muted)">+</text>`, num(mx), num(my+8))
		}
	}
	b.WriteString(`</g></svg>`)
	_ = lang
	return b.String()
}
