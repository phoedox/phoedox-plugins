package main

import (
	"fmt"
	"html"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/phoedox/phoedox-sdk/go/pdk"
)

// The ```tree block (ADR-0087, moved from the Phoedox core): an entry and
// everything linked to it by one relation, laid out top-down – a network
// (router → switches → devices), people and teams, or any hierarchy. Each
// box shows the entry's live status and opens it.

// Spec is a parsed block.
type Spec struct {
	Root      string `json:"root"`
	Relation  string `json:"relation,omitempty"`
	Direction string `json:"direction"` // in (default): entries whose relation points to the root
	Depth     int    `json:"depth"`
	Title     string `json:"title,omitempty"`
}

// Problem is a finding in the source.
type Problem struct {
	Line    int
	Message string
}

var (
	slugRe   = regexp.MustCompile(`^@?([a-z0-9]+(?:-[a-z0-9]+)*)$`)
	keyRe    = regexp.MustCompile(`^(?i)(root|wurzel|relation|beziehung|direction|richtung|depth|tiefe|title|titel)\s*:\s*(.*)$`)
	dirInRe  = regexp.MustCompile(`(?i)^(in|ein|eingehend|up)$`)
	dirOutRe = regexp.MustCompile(`(?i)^(out|aus|ausgehend|down)$`)
)

// MaxNodes is the most entries a tree shows.
const MaxNodes = 300

// Parse reads a block: "root: @router", "relation: wired_to",
// "direction: in|out", "depth: 1–8", "title: …"; a bare "@slug" line is
// the root.
func Parse(src string) (Spec, []Problem) {
	s := Spec{Direction: "in", Depth: 4}
	var ps []Problem
	for i, raw := range strings.Split(strings.ReplaceAll(src, "\r\n", "\n"), "\n") {
		l := strings.TrimSpace(raw)
		if l == "" || strings.HasPrefix(l, "#") {
			continue
		}
		m := keyRe.FindStringSubmatch(l)
		if m == nil {
			if sm := slugRe.FindStringSubmatch(l); sm != nil && s.Root == "" {
				s.Root = sm[1]
				continue
			}
			ps = append(ps, Problem{Line: i + 1, Message: fmt.Sprintf("unknown line %q", l)})
			continue
		}
		k, v := strings.ToLower(m[1]), strings.TrimSpace(m[2])
		switch k {
		case "root", "wurzel":
			if sm := slugRe.FindStringSubmatch(v); sm != nil {
				s.Root = sm[1]
			} else {
				ps = append(ps, Problem{Line: i + 1, Message: fmt.Sprintf("the root %q is not an entry (root: @slug)", v)})
			}
		case "relation", "beziehung":
			s.Relation = v
		case "direction", "richtung":
			switch {
			case dirInRe.MatchString(v):
				s.Direction = "in"
			case dirOutRe.MatchString(v):
				s.Direction = "out"
			default:
				ps = append(ps, Problem{Line: i + 1, Message: fmt.Sprintf("%q is not a direction (in or out)", v)})
			}
		case "depth", "tiefe":
			n, _ := strconv.Atoi(v)
			if n == 0 {
				n = 4
			}
			s.Depth = min(8, max(1, n))
		default:
			s.Title = v
		}
	}
	if s.Root == "" && len(ps) == 0 {
		ps = append(ps, Problem{Line: 1, Message: "the root is missing (root: @slug)"})
	}
	return s, ps
}

// Node is an entry in the tree.
type Node struct {
	Slug     string  `json:"slug"`
	Name     string  `json:"name"`
	Kind     string  `json:"kind"`
	Status   string  `json:"status,omitempty"`
	Children []*Node `json:"children,omitempty"`
}

// Box is a laid-out node; Parent is the index of the parent box (-1 for
// the root).
type Box struct {
	Slug   string `json:"slug"`
	Name   string `json:"name"`
	Kind   string `json:"kind"`
	Status string `json:"status,omitempty"`
	X      int    `json:"x"`
	Y      int    `json:"y"`
	W      int    `json:"w"`
	H      int    `json:"h"`
	Parent int    `json:"parent"`
	Depth  int    `json:"depth"`
}

// Tree is what the block shows.
type Tree struct {
	Title     string `json:"title,omitempty"`
	Relation  string `json:"relation,omitempty"`
	Root      *Node  `json:"root,omitempty"`
	Boxes     []Box  `json:"boxes"`
	Width     int    `json:"width"`
	Height    int    `json:"height"`
	Truncated bool   `json:"truncated,omitempty"`
	// Missing is set when there is no entry for the root.
	Missing string `json:"missing,omitempty"`
}

// Host is what the plugin reads from Phoedox.
type Host interface {
	Subgraph() (pdk.Subgraph, error)
	Status(refs []string) ([]pdk.EntryStatus, error)
}

// Walk builds the tree from the graph: breadth first from the root along
// the relation (all relations when empty), each entry once, up to Depth.
func Walk(g pdk.Subgraph, s Spec) (*Node, bool, bool) {
	byID := map[string]pdk.Entity{}
	var root *pdk.Entity
	for i, e := range g.Entities {
		byID[e.ID] = e
		if e.Slug == s.Root || e.ID == s.Root {
			root = &g.Entities[i]
		}
	}
	if root == nil {
		return nil, false, false
	}
	next := map[string][]string{} // id -> neighbour ids in the walking direction
	for _, e := range g.Edges {
		if s.Relation != "" && e.Rel != s.Relation {
			continue
		}
		if s.Direction == "out" {
			next[e.From] = append(next[e.From], e.To)
		} else {
			next[e.To] = append(next[e.To], e.From)
		}
	}
	mk := func(e pdk.Entity) *Node { return &Node{Slug: e.Slug, Name: e.Name, Kind: e.Kind} }
	top := mk(*root)
	seen := map[string]bool{root.ID: true}
	type item struct {
		id    string
		node  *Node
		depth int
	}
	queue := []item{{root.ID, top, 0}}
	count, truncated := 1, false
	for len(queue) > 0 {
		it := queue[0]
		queue = queue[1:]
		if it.depth >= s.Depth {
			continue
		}
		for _, id := range next[it.id] {
			e, ok := byID[id]
			if !ok || seen[id] {
				continue
			}
			if count >= MaxNodes {
				truncated = true
				break
			}
			seen[id] = true
			count++
			n := mk(e)
			it.node.Children = append(it.node.Children, n)
			queue = append(queue, item{id, n, it.depth + 1})
		}
	}
	var sortKids func(n *Node)
	sortKids = func(n *Node) {
		sort.SliceStable(n.Children, func(i, j int) bool { return strings.ToLower(n.Children[i].Name) < strings.ToLower(n.Children[j].Name) })
		for _, c := range n.Children {
			sortKids(c)
		}
	}
	sortKids(top)
	return top, true, truncated
}

// Box sizes and gaps of the layout.
const (
	BoxW = 150
	BoxH = 44
	GapX = 16
	GapY = 46
)

// Layout places the tree top-down: leaves side by side, parents centred
// over their children.
func Layout(root *Node) (boxes []Box, width, height int) {
	next, maxDepth := 0, 0
	var place func(n *Node, depth, parent int) int
	place = func(n *Node, depth, parent int) int {
		maxDepth = max(maxDepth, depth)
		i := len(boxes)
		boxes = append(boxes, Box{Slug: n.Slug, Name: n.Name, Kind: n.Kind, Status: n.Status, Y: depth * (BoxH + GapY), W: BoxW, H: BoxH, Parent: parent, Depth: depth})
		if len(n.Children) == 0 {
			boxes[i].X = next
			next += BoxW + GapX
			return i
		}
		first, last := -1, -1
		for _, c := range n.Children {
			k := place(c, depth+1, i)
			if first < 0 {
				first = k
			}
			last = k
		}
		boxes[i].X = (boxes[first].X + boxes[last].X) / 2
		return i
	}
	place(root, 0, -1)
	return boxes, max(BoxW, next-GapX), (maxDepth+1)*(BoxH+GapY) - GapY
}

// Build reads the tree with live status and lays it out.
func Build(h Host, s Spec) (Tree, error) {
	g, err := h.Subgraph()
	if err != nil {
		return Tree{}, err
	}
	t := Tree{Title: s.Title, Relation: s.Relation, Boxes: []Box{}}
	root, ok, truncated := Walk(g, s)
	if !ok {
		t.Missing = s.Root
		return t, nil
	}
	t.Root, t.Truncated = root, truncated || g.Truncated
	var all []*Node
	var collect func(n *Node)
	collect = func(n *Node) {
		all = append(all, n)
		for _, c := range n.Children {
			collect(c)
		}
	}
	collect(root)
	refs := make([]string, len(all))
	for i, n := range all {
		refs[i] = n.Slug
	}
	if st, err := h.Status(refs); err == nil {
		by := map[string]string{}
		for _, x := range st {
			by[x.Ref] = x.Status
		}
		for _, n := range all {
			n.Status = by[n.Slug]
		}
	}
	t.Boxes, t.Width, t.Height = Layout(root)
	return t, nil
}

func statusColor(s string) string {
	switch s {
	case "ok":
		return "var(--tc-green)"
	case "warn":
		return "var(--tc-yellow)"
	case "down", "fail":
		return "var(--tc-red)"
	}
	return "var(--line)"
}

// Texts of the picture in the reader's language.
type Texts struct {
	Empty, Missing, Private, More string
	Status                        map[string]string
}

var texts = map[string]Texts{
	"en": {Empty: "Nothing is linked to the root via “%s”. Are relation and direction right?", Missing: "There is no entry “%s”.",
		Private: "Tree of entries – only shown inside the project", More: "More entries than one tree shows (%d).",
		Status: map[string]string{"ok": "OK", "warn": "Warning", "down": "Down"}},
	"de": {Empty: "Über „%s“ ist nichts mit der Wurzel verbunden. Stimmen Beziehung und Richtung?", Missing: "Es gibt keinen Eintrag „%s“.",
		Private: "Baum aus Einträgen – nur innerhalb des Projekts sichtbar", More: "Mehr Einträge, als ein Baum zeigt (%d).",
		Status: map[string]string{"ok": "OK", "warn": "Warnung", "down": "Ausgefallen"}},
}

// TextsFor picks the texts of a locale.
func TextsFor(locale string) Texts {
	if strings.HasPrefix(strings.ToLower(locale), "de") {
		return texts["de"]
	}
	return texts["en"]
}

func esc(s string) string { return html.EscapeString(s) }

func clip(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		return string(r[:n-1]) + "…"
	}
	return s
}

// SVG draws the tree with elbow lines; a title and notes above and below.
func SVG(t Tree, tx Texts) string {
	var b strings.Builder
	head := 0
	if t.Title != "" {
		head = 30
	}
	if t.Missing != "" {
		fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 420 %d" width="420" height="%d" style="font-family:var(--font-body,system-ui,sans-serif)">`, head+30, head+30)
		if t.Title != "" {
			fmt.Fprintf(&b, `<text x="6" y="22" style="font-size:15px;font-weight:600;fill:var(--fg)">%s</text>`, esc(t.Title))
		}
		fmt.Fprintf(&b, `<text x="6" y="%d" style="font-size:12.5px;fill:var(--muted)">%s</text></svg>`, head+20, esc(fmt.Sprintf(tx.Missing, t.Missing)))
		return b.String()
	}
	var notes []string
	if len(t.Boxes) <= 1 {
		rel := t.Relation
		if rel == "" {
			rel = "*"
		}
		notes = append(notes, fmt.Sprintf(tx.Empty, rel))
	}
	if t.Truncated {
		notes = append(notes, fmt.Sprintf(tx.More, MaxNodes))
	}
	pad := 8
	w := max(t.Width+2*pad, 320)
	h := head + t.Height + 2*pad + len(notes)*18
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d %d" width="%d" height="%d" style="font-family:var(--font-body,system-ui,sans-serif)">`, w, h, w, h)
	if t.Title != "" {
		fmt.Fprintf(&b, `<text x="6" y="22" style="font-size:15px;font-weight:600;fill:var(--fg)">%s</text>`, esc(t.Title))
	}
	ox, oy := pad, head+pad
	for _, bx := range t.Boxes {
		if bx.Parent < 0 {
			continue
		}
		p := t.Boxes[bx.Parent]
		x1, y1, x2, y2 := ox+p.X+p.W/2, oy+p.Y+p.H, ox+bx.X+bx.W/2, oy+bx.Y
		my := (y1 + y2) / 2
		fmt.Fprintf(&b, `<path d="M%d %d V%d H%d V%d" fill="none" style="stroke:var(--muted)" stroke-width="1.3"/>`, x1, y1, my, x2, y2)
	}
	for _, bx := range t.Boxes {
		x, y := ox+bx.X, oy+bx.Y
		sub := bx.Kind
		if st := tx.Status[bx.Status]; st != "" {
			sub += " · " + st
		}
		fmt.Fprintf(&b, `<g><title>%s</title><rect x="%d" y="%d" width="%d" height="%d" rx="8" style="fill:var(--surface);stroke:var(--line)"/>`, esc(bx.Name), x, y, bx.W, bx.H)
		fmt.Fprintf(&b, `<rect x="%d" y="%d" width="4" height="%d" rx="2" style="fill:%s"/>`, x, y+6, bx.H-12, statusColor(bx.Status))
		fmt.Fprintf(&b, `<text x="%d" y="%d" text-anchor="middle" style="font-size:13px;font-weight:600;fill:var(--fg)">%s</text>`, x+bx.W/2, y+19, esc(clip(bx.Name, 20)))
		fmt.Fprintf(&b, `<text x="%d" y="%d" text-anchor="middle" style="font-size:11px;fill:var(--muted)">%s</text></g>`, x+bx.W/2, y+35, esc(clip(sub, 24)))
	}
	for i, n := range notes {
		fmt.Fprintf(&b, `<text x="6" y="%d" style="font-size:12px;fill:var(--muted)">%s</text>`, head+t.Height+2*pad+14+i*18, esc(n))
	}
	b.WriteString(`</svg>`)
	return b.String()
}

// PrivateSVG is the picture outside the project: entries stay private.
func PrivateSVG(s Spec, width int, tx Texts) string {
	width = max(240, width)
	return fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d 40" width="%d" height="40" style="font-family:var(--font-body,system-ui,sans-serif)"><rect x="1" y="1" width="%d" height="38" rx="8" style="fill:var(--surface);stroke:var(--line)"/><text x="14" y="25" style="font-size:13px;fill:var(--muted)">%s</text></svg>`,
		width, width, width-2, esc(tx.Private))
}

// Render is block_render.
func Render(h Host, in pdk.BlockRender) (pdk.BlockResult, error) {
	s, ps := Parse(in.Source)
	out := pdk.BlockResult{}
	for _, p := range ps {
		out.Problems = append(out.Problems, pdk.BlockProblem{Line: p.Line, Message: p.Message, Severity: "error"})
	}
	if len(ps) > 0 {
		return out, nil
	}
	tx := TextsFor(in.Locale)
	if in.Public {
		w := in.Width
		if w <= 0 {
			w = 720
		}
		out.SVG = PrivateSVG(s, w, tx)
		return out, nil
	}
	t, err := Build(h, s)
	if err != nil {
		return out, err
	}
	if t.Missing != "" {
		out.Problems = append(out.Problems, pdk.BlockProblem{Line: 1, Message: fmt.Sprintf("there is no entry %q", t.Missing), Severity: "warning"})
	}
	out.SVG = SVG(t, tx)
	return out, nil
}
