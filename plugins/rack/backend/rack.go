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

// The ```rack block (ADR-0087, moved from the Phoedox core): a 19" rack
// entry with the devices mounted in it by height unit. Devices carry the
// relation mounted_in with u (lowest height unit, 1 = bottom) and height
// (units); the rack's attribute height_units sets its size (default 42).

// Spec is a parsed block: the rack's entry and an optional title.
type Spec struct {
	Rack  string `json:"rack"`
	Title string `json:"title,omitempty"`
}

// Problem is a finding in the source.
type Problem struct {
	Line    int
	Message string
}

var (
	slugRe = regexp.MustCompile(`^@?([a-z0-9]+(?:-[a-z0-9]+)*)$`)
	keyRe  = regexp.MustCompile(`^(?i)(rack|title|titel)\s*:\s*(.*)$`)
)

// Parse reads a block: "@rack-basement", or "rack: @rack-basement" and
// "title: …" lines. Empty lines and "#" comments are skipped.
func Parse(src string) (Spec, []Problem) {
	var s Spec
	var ps []Problem
	for i, raw := range strings.Split(strings.ReplaceAll(src, "\r\n", "\n"), "\n") {
		l := strings.TrimSpace(raw)
		if l == "" || strings.HasPrefix(l, "#") {
			continue
		}
		v := l
		if m := keyRe.FindStringSubmatch(l); m != nil {
			if !strings.EqualFold(m[1], "rack") {
				s.Title = strings.TrimSpace(m[2])
				continue
			}
			v = strings.TrimSpace(m[2])
		}
		if m := slugRe.FindStringSubmatch(v); m != nil && s.Rack == "" {
			s.Rack = m[1]
			continue
		}
		ps = append(ps, Problem{Line: i + 1, Message: fmt.Sprintf("unknown line %q (the rack's entry, e.g. @rack-basement)", l)})
	}
	if s.Rack == "" && len(ps) == 0 {
		ps = append(ps, Problem{Line: 1, Message: "which rack? write its entry, e.g. @rack-basement"})
	}
	return s, ps
}

// Device is a device mounted in the rack.
type Device struct {
	Slug   string `json:"slug"`
	Name   string `json:"name"`
	Kind   string `json:"kind"`
	U      int    `json:"u,omitempty"`
	Height int    `json:"height"`
	// Status is ok, warn, down or unknown.
	Status string `json:"status,omitempty"`
}

// Slot is a range of height units from Top down to Bottom, free or taken
// by a device.
type Slot struct {
	Top      int     `json:"top"`
	Bottom   int     `json:"bottom"`
	Device   *Device `json:"device,omitempty"`
	Conflict bool    `json:"conflict,omitempty"`
}

// Rack is the laid-out rack the block shows.
type Rack struct {
	Slug     string   `json:"slug"`
	Name     string   `json:"name"`
	Title    string   `json:"title,omitempty"`
	Units    int      `json:"units"`
	Slots    []Slot   `json:"slots"`
	Unplaced []Device `json:"unplaced"`
	// Conflicts are slugs of devices that share height units.
	Conflicts []string `json:"conflicts"`
	Devices   int      `json:"devices"`
	// Missing is set when there is no entry for the rack.
	Missing string `json:"missing,omitempty"`
}

// Layout sorts the devices into units from top to bottom; devices without
// a position (or outside the rack) are unplaced, overlaps are conflicts.
func Layout(units int, devices []Device) (slots []Slot, unplaced []Device, conflicts []string) {
	var placed []Device
	for _, d := range devices {
		if d.U >= 1 && d.U+d.Height-1 <= units {
			placed = append(placed, d)
		} else {
			unplaced = append(unplaced, d)
		}
	}
	sort.SliceStable(placed, func(i, j int) bool { return placed[i].U > placed[j].U })
	taken := map[int]*Device{}
	bad := map[string]bool{}
	for i := range placed {
		d := &placed[i]
		for u := d.U; u < d.U+d.Height; u++ {
			if other, ok := taken[u]; ok {
				bad[d.Slug], bad[other.Slug] = true, true
			} else {
				taken[u] = d
			}
		}
	}
	for u := units; u >= 1; {
		if d, ok := taken[u]; ok {
			bottom := max(d.U, u-d.Height+1)
			slots = append(slots, Slot{Top: u, Bottom: bottom, Device: d, Conflict: bad[d.Slug]})
			u = bottom - 1
		} else {
			slots = append(slots, Slot{Top: u, Bottom: u})
			u--
		}
	}
	for s := range bad {
		conflicts = append(conflicts, s)
	}
	sort.Strings(conflicts)
	return slots, unplaced, conflicts
}

// Host is what the plugin reads from Phoedox (pdk in the WASM build, a
// fake in tests).
type Host interface {
	Subgraph() (pdk.Subgraph, error)
	Status(refs []string) ([]pdk.EntryStatus, error)
}

// num reads a number attribute (JSON numbers or strings such as "4").
func num(v any) int {
	switch x := v.(type) {
	case float64:
		return int(x)
	case int:
		return x
	case string:
		n, _ := strconv.Atoi(strings.TrimSpace(x))
		return n
	}
	return 0
}

// Build reads the rack from the graph and lays it out with live status.
func Build(h Host, s Spec) (Rack, error) {
	g, err := h.Subgraph()
	if err != nil {
		return Rack{}, err
	}
	r := Rack{Title: s.Title, Slots: []Slot{}, Unplaced: []Device{}, Conflicts: []string{}}
	byID := map[string]pdk.Entity{}
	var rack *pdk.Entity
	for i, e := range g.Entities {
		byID[e.ID] = e
		if e.Slug == s.Rack || e.ID == s.Rack {
			rack = &g.Entities[i]
		}
	}
	if rack == nil {
		r.Slug, r.Missing = s.Rack, s.Rack
		return r, nil
	}
	r.Slug, r.Name = rack.Slug, rack.Name
	r.Units = min(max(num(rack.Attrs["height_units"]), 0), 60)
	if r.Units == 0 {
		r.Units = 42
	}
	var devices []Device
	for _, e := range g.Edges {
		if e.Rel != "mounted_in" || e.To != rack.ID {
			continue
		}
		d, ok := byID[e.From]
		if !ok {
			continue
		}
		devices = append(devices, Device{Slug: d.Slug, Name: d.Name, Kind: d.Kind, U: num(e.Attrs["u"]), Height: max(1, num(e.Attrs["height"]))})
	}
	sort.SliceStable(devices, func(i, j int) bool { return devices[i].Name < devices[j].Name })
	if len(devices) > 0 {
		refs := make([]string, len(devices))
		for i, d := range devices {
			refs[i] = d.Slug
		}
		if st, err := h.Status(refs); err == nil {
			by := map[string]string{}
			for _, x := range st {
				by[x.Ref] = x.Status
			}
			for i := range devices {
				devices[i].Status = by[devices[i].Slug]
			}
		}
	}
	r.Devices = len(devices)
	r.Slots, r.Unplaced, r.Conflicts = Layout(r.Units, devices)
	if r.Unplaced == nil {
		r.Unplaced = []Device{}
	}
	if r.Conflicts == nil {
		r.Conflicts = []string{}
	}
	return r, nil
}

// statusColor is the colour of a status (the same as the status tiles).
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
	Units, Empty, Unplaced, Conflict, Missing, Private string
}

var texts = map[string]Texts{
	"en": {Units: "%d U", Empty: "No devices yet. Connect devices with “mounted in” this rack.", Unplaced: "%d device(s) without a position",
		Conflict: "Two devices take the same height units.", Missing: "There is no entry “%s”.", Private: "Rack – only shown inside the project"},
	"de": {Units: "%d HE", Empty: "Noch keine Geräte. Verbinde Geräte mit „eingebaut in“ diesem Schrank.", Unplaced: "%d Gerät(e) ohne Position",
		Conflict: "Zwei Geräte belegen dieselben Höheneinheiten.", Missing: "Es gibt keinen Eintrag „%s“.", Private: "Serverschrank – nur innerhalb des Projekts sichtbar"},
}

// TextsFor picks the texts of a locale ("de-AT" → de, else English).
func TextsFor(locale string) Texts {
	if strings.HasPrefix(strings.ToLower(locale), "de") {
		return texts["de"]
	}
	return texts["en"]
}

const unitH = 16

func esc(s string) string { return html.EscapeString(s) }

func clip(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		return string(r[:n-1]) + "…"
	}
	return s
}

// SVG draws the rack: units from top to bottom, devices with a status
// stripe, then unplaced devices and conflicts.
func SVG(r Rack, width int, tx Texts) string {
	width = max(240, width)
	var b strings.Builder
	title := r.Title
	if title == "" {
		title = r.Name
	}
	if r.Missing != "" {
		fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d 56" width="%d" height="56" style="font-family:var(--font-body,system-ui,sans-serif)">`, width, width)
		label := "@" + r.Missing
		if r.Title != "" {
			label = r.Title + " · " + label
		}
		fmt.Fprintf(&b, `<text x="6" y="22" style="font-size:15px;font-weight:600;fill:var(--fg)">%s</text>`, esc(label))
		fmt.Fprintf(&b, `<text x="6" y="44" style="font-size:12px;fill:var(--muted)">%s</text></svg>`, esc(fmt.Sprintf(tx.Missing, r.Missing)))
		return b.String()
	}
	rackW := min(380, width-12)
	x0 := 6
	top := 34
	bodyH := r.Units*unitH + 8
	notes := []string{}
	if len(r.Conflicts) > 0 {
		notes = append(notes, tx.Conflict)
	}
	if len(r.Unplaced) > 0 {
		names := make([]string, 0, len(r.Unplaced))
		for _, d := range r.Unplaced {
			names = append(names, d.Name)
		}
		notes = append(notes, fmt.Sprintf(tx.Unplaced, len(r.Unplaced))+": "+strings.Join(names, ", "))
	}
	if r.Devices == 0 {
		notes = append(notes, tx.Empty)
	}
	h := top + bodyH + 8 + len(notes)*18
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d %d" width="%d" height="%d" style="font-family:var(--font-body,system-ui,sans-serif)">`, width, h, width, h)
	fmt.Fprintf(&b, `<text x="%d" y="22" style="font-size:15px;font-weight:600;fill:var(--fg)">%s <tspan style="font-size:12px;font-weight:400;fill:var(--muted)">%s</tspan></text>`,
		x0, esc(title), esc(fmt.Sprintf(tx.Units, r.Units)))
	fmt.Fprintf(&b, `<rect x="%d" y="%d" width="%d" height="%d" rx="6" style="fill:var(--surface2,var(--surface));stroke:var(--muted)" stroke-width="2"/>`, x0, top, rackW, bodyH)
	y := top + 4
	for _, s := range r.Slots {
		n := s.Top - s.Bottom + 1
		sh := n*unitH - 2
		label := strconv.Itoa(s.Top)
		if n > 1 {
			label = fmt.Sprintf("%d–%d", s.Top, s.Bottom)
		}
		fmt.Fprintf(&b, `<text x="%d" y="%d" text-anchor="end" style="font-size:9.5px;fill:var(--muted);font-family:var(--font-mono,monospace)">%s</text>`, x0+34, y+sh/2+4, label)
		if s.Device != nil {
			stroke := "var(--line)"
			if s.Conflict {
				stroke = "var(--tc-red)"
			}
			fmt.Fprintf(&b, `<g><title>%s</title><rect x="%d" y="%d" width="%d" height="%d" rx="3" style="fill:var(--surface);stroke:%s"/>`, esc(s.Device.Name), x0+40, y, rackW-48, sh, stroke)
			fmt.Fprintf(&b, `<rect x="%d" y="%d" width="4" height="%d" rx="2" style="fill:%s"/>`, x0+40, y, sh, statusColor(s.Device.Status))
			fmt.Fprintf(&b, `<text x="%d" y="%d" style="font-size:11.5px;fill:var(--fg)">%s</text></g>`, x0+50, y+sh/2+4, esc(clip(s.Device.Name, (rackW-70)/7)))
		} else {
			fmt.Fprintf(&b, `<rect x="%d" y="%d" width="%d" height="%d" rx="3" style="fill:none;stroke:var(--line);stroke-dasharray:3 3"/>`, x0+40, y, rackW-48, sh)
		}
		y += n * unitH
	}
	ny := top + bodyH + 20
	for i, n := range notes {
		color := "var(--muted)"
		if i == 0 && len(r.Conflicts) > 0 {
			color = "var(--tc-red)"
		}
		fmt.Fprintf(&b, `<text x="%d" y="%d" style="font-size:12px;fill:%s">%s</text>`, x0, ny+i*18, color, esc(clip(n, width/6)))
	}
	b.WriteString(`</svg>`)
	return b.String()
}

// PrivateSVG is the picture outside the project (publications, shared
// pages): entries stay private, so only the rack's name is shown.
func PrivateSVG(s Spec, width int, tx Texts) string {
	width = max(240, width)
	return fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d 40" width="%d" height="40" style="font-family:var(--font-body,system-ui,sans-serif)"><rect x="1" y="1" width="%d" height="38" rx="8" style="fill:var(--surface);stroke:var(--line)"/><text x="14" y="25" style="font-size:13px;fill:var(--muted)">%s</text></svg>`,
		width, width, width-2, esc(tx.Private))
}

// Render is block_render: problems, the private picture, or the rack.
func Render(h Host, in pdk.BlockRender) (pdk.BlockResult, error) {
	s, ps := Parse(in.Source)
	out := pdk.BlockResult{}
	for _, p := range ps {
		out.Problems = append(out.Problems, pdk.BlockProblem{Line: p.Line, Message: p.Message, Severity: "error"})
	}
	if len(ps) > 0 {
		return out, nil
	}
	width := in.Width
	if width <= 0 {
		width = 720
	}
	tx := TextsFor(in.Locale)
	if in.Public {
		out.SVG = PrivateSVG(s, width, tx)
		return out, nil
	}
	r, err := Build(h, s)
	if err != nil {
		return out, err
	}
	if r.Missing != "" {
		out.Problems = append(out.Problems, pdk.BlockProblem{Line: 1, Message: fmt.Sprintf("there is no entry %q", r.Missing), Severity: "warning"})
	}
	out.SVG = SVG(r, width, tx)
	return out, nil
}
