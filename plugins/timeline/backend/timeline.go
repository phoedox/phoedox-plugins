// Package main is the timeline block: dated events, one per line, with an
// optional end date, a colour and indented description lines. It is drawn
// as a vertical list grouped by year (default) or on a horizontal time axis.
// block_render returns the SVG for pages, the app, exports and publications;
// frontend/index.ts shows the vertical list as HTML with links and parses
// the same way. The logic has no build tag so it is tested natively.
package main

import (
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// MaxEvents is the most events a timeline may have.
const MaxEvents = 300

// Colors are the palette names an event can carry ([green]); they map to the
// theme's --tc-<name> and --tb-<name> variables.
var Colors = []string{"blue", "green", "orange", "purple", "pink", "red", "yellow", "gray"}

// Date is a day, month or year; Prec says which (3 day, 2 month, 1 year).
type Date struct {
	Y, M, D int
	Prec    int
}

// Start is the first day the date covers, End the last.
func (d Date) Start() time.Time {
	m, day := max(d.M, 1), max(d.D, 1)
	return time.Date(d.Y, time.Month(m), day, 0, 0, 0, 0, time.UTC)
}

func (d Date) End() time.Time {
	switch d.Prec {
	case 1:
		return time.Date(d.Y, 12, 31, 0, 0, 0, 0, time.UTC)
	case 2:
		return time.Date(d.Y, time.Month(d.M)+1, 0, 0, 0, 0, 0, time.UTC)
	}
	return d.Start()
}

// Event is one line of the timeline (with its description lines).
type Event struct {
	From   Date
	To     *Date // nil: a point in time
	Open   bool  // "– today": still going on
	Title  string
	Text   string
	Color  string
	Line   int
	Number int // order in the source, for stable sorting
	// Entry is the slug of the graph entry the event comes from (ADR-0105).
	Entry string
}

// Source is one part of a from: line: every date attribute of a kind, one
// attribute, or a range from two attributes of the same kind (ADR-0105).
type Source struct {
	Kind, Attr, End string
	Color           string
	Line            int
}

// Timeline is a parsed block.
type Timeline struct {
	Title  string
	Layout string // vertical | horizontal
	Group  string // year | month | none
	Order  string // asc | desc
	Events []Event
	// Sources are the from: lines; Only limits their events (future | past).
	Sources []Source
	Only    string
}

// Problem is a finding in the source; Line counts from 1.
type Problem struct {
	Line    int
	Message string
}

const dateRe = `(\d{4}-\d{2}-\d{2}|\d{4}-\d{2}|\d{1,2}\.\d{1,2}\.\d{4}|\d{1,2}\.\d{4}|\d{4})`

var (
	optionRe = regexp.MustCompile(`^(title|layout|group|order|from|only)\s*:\s*(.*)$`)
	identRe  = regexp.MustCompile(`^[a-z][a-z0-9_-]*$`)
	eventRe  = regexp.MustCompile(`^` + dateRe + `(?:\s*(?:–|—|-|\.\.|bis|to)\s*(` + dateRe[1:len(dateRe)-1] + `|today|heute|now|jetzt))?(?:\s*[:|]\s*|\s+)(.+)$`)
	colorRe  = regexp.MustCompile(`\s*\[(\w+)\]\s*$`)
	escaper  = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;", "'", "&#39;")
	// markRe removes Markdown marks and link syntax for plain SVG text.
	markRe = regexp.MustCompile(`\*\*|__|\x60|\[\[(?:[^\]|]*\|)?([^\]]*)\]\]|\[([^\]]*)\]\([^)]*\)`)
)

// ParseDate reads 2024, 2024-05, 2024-05-17, 17.5.2024 or 5.2024.
func ParseDate(s string) (Date, bool) {
	s = strings.TrimSpace(s)
	var d Date
	var err error
	atoi := func(x string) int {
		if err != nil {
			return 0
		}
		var n int
		n, err = strconv.Atoi(x)
		return n
	}
	switch {
	case strings.Count(s, "-") == 2:
		p := strings.Split(s, "-")
		d = Date{Y: atoi(p[0]), M: atoi(p[1]), D: atoi(p[2]), Prec: 3}
	case strings.Count(s, "-") == 1:
		p := strings.Split(s, "-")
		d = Date{Y: atoi(p[0]), M: atoi(p[1]), Prec: 2}
	case strings.Count(s, ".") == 2:
		p := strings.Split(s, ".")
		d = Date{Y: atoi(p[2]), M: atoi(p[1]), D: atoi(p[0]), Prec: 3}
	case strings.Count(s, ".") == 1:
		p := strings.Split(s, ".")
		d = Date{Y: atoi(p[1]), M: atoi(p[0]), Prec: 2}
	default:
		d = Date{Y: atoi(s), Prec: 1}
	}
	if err != nil || d.Y < 1 || d.Y > 9999 || (d.Prec >= 2 && (d.M < 1 || d.M > 12)) {
		return Date{}, false
	}
	if d.Prec == 3 {
		if d.D < 1 || d.D > time.Date(d.Y, time.Month(d.M)+1, 0, 0, 0, 0, 0, time.UTC).Day() {
			return Date{}, false
		}
	}
	return d, true
}

// Parse reads a timeline. Option lines (title:, layout:, group:, order:)
// come first; each event starts with a date, an optional end date after
// "–", "-", ".." or "to", then its title, optionally ending in [colour].
// Indented lines below an event are its description. Empty lines and lines
// starting with # are skipped.
func Parse(src string) (*Timeline, []Problem) {
	tl := &Timeline{Layout: "vertical", Group: "year", Order: "asc"}
	var problems []Problem
	var cur *Event
	started := false
	for i, raw := range strings.Split(strings.ReplaceAll(src, "\r\n", "\n"), "\n") {
		line := strings.TrimRight(raw, " \t")
		trim := strings.TrimSpace(line)
		if trim == "" || strings.HasPrefix(trim, "#") {
			continue
		}
		if cur != nil && (strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t")) {
			if cur.Text != "" {
				cur.Text += "\n"
			}
			cur.Text += trim
			continue
		}
		if !started {
			if m := optionRe.FindStringSubmatch(trim); m != nil {
				v := strings.ToLower(strings.TrimSpace(m[2]))
				switch m[1] {
				case "title":
					tl.Title = strings.TrimSpace(m[2])
				case "layout":
					if v != "vertical" && v != "horizontal" {
						problems = append(problems, Problem{i + 1, "layout is vertical or horizontal"})
					}
					tl.Layout = v
				case "group":
					if v != "year" && v != "month" && v != "none" {
						problems = append(problems, Problem{i + 1, "group is year, month or none"})
					}
					tl.Group = v
				case "order":
					if v == "newest" || v == "desc" {
						tl.Order = "desc"
					} else if v != "oldest" && v != "asc" {
						problems = append(problems, Problem{i + 1, "order is oldest or newest"})
					}
				case "only":
					if v != "future" && v != "past" {
						problems = append(problems, Problem{i + 1, "only is future or past"})
					}
					tl.Only = v
				case "from":
					src, p := parseFrom(strings.TrimSpace(m[2]), i+1)
					tl.Sources = append(tl.Sources, src...)
					problems = append(problems, p...)
				}
				continue
			}
		}
		m := eventRe.FindStringSubmatch(trim)
		if m == nil {
			problems = append(problems, Problem{i + 1, "an event starts with a date (2024, 2024-05, 2024-05-17 or 17.5.2024)"})
			cur = nil
			continue
		}
		started = true
		from, ok := ParseDate(m[1])
		if !ok {
			problems = append(problems, Problem{i + 1, "unknown date " + m[1]})
			cur = nil
			continue
		}
		ev := Event{From: from, Line: i + 1, Number: len(tl.Events)}
		switch strings.ToLower(m[2]) {
		case "":
		case "today", "heute", "now", "jetzt":
			ev.Open = true
		default:
			to, ok := ParseDate(m[2])
			if !ok {
				problems = append(problems, Problem{i + 1, "unknown date " + m[2]})
				cur = nil
				continue
			}
			if to.End().Before(from.Start()) {
				problems = append(problems, Problem{i + 1, "the end is before the start"})
				cur = nil
				continue
			}
			ev.To = &to
		}
		title := m[3]
		if c := colorRe.FindStringSubmatch(title); c != nil && contains(Colors, strings.ToLower(c[1])) {
			ev.Color = strings.ToLower(c[1])
			title = strings.TrimSpace(title[:len(title)-len(c[0])])
		}
		ev.Title = title
		if len(tl.Events) >= MaxEvents {
			problems = append(problems, Problem{i + 1, fmt.Sprintf("at most %d events", MaxEvents)})
			break
		}
		tl.Events = append(tl.Events, ev)
		cur = &tl.Events[len(tl.Events)-1]
	}
	if len(tl.Events) == 0 && len(tl.Sources) == 0 && len(problems) == 0 {
		problems = append(problems, Problem{1, "the timeline has no events"})
	}
	if len(problems) > 0 {
		return nil, problems
	}
	sortEvents(tl)
	return tl, nil
}

// parseFrom reads "contract [blue], device.warranty_until, contract.start .. contract.end [red]";
// a colour belongs to the source it follows.
func parseFrom(s string, line int) ([]Source, []Problem) {
	var out []Source
	bad := func(part string) []Problem {
		return []Problem{{line, "from takes kinds (contract), attributes (contract.cancel_by) or ranges (contract.start .. contract.end), not " + part}}
	}
	for _, part := range strings.Split(s, ",") {
		part = strings.TrimSpace(part)
		color := ""
		if c := colorRe.FindStringSubmatch(part); c != nil && contains(Colors, strings.ToLower(c[1])) {
			color = strings.ToLower(c[1])
			part = strings.TrimSpace(part[:len(part)-len(c[0])])
		}
		if part == "" {
			continue
		}
		src := Source{Color: color, Line: line}
		a, b, isRange := strings.Cut(part, "..")
		first := strings.Split(strings.TrimSpace(a), ".")
		if len(first) > 2 || !identRe.MatchString(strings.ToLower(first[0])) {
			return nil, bad(part)
		}
		src.Kind = strings.ToLower(first[0])
		if len(first) == 2 {
			src.Attr = first[1]
		}
		if isRange {
			second := strings.Split(strings.TrimSpace(b), ".")
			if src.Attr == "" || len(second) != 2 || strings.ToLower(second[0]) != src.Kind || second[1] == "" {
				return nil, []Problem{{line, "a range takes two attributes of the same kind: contract.start .. contract.end"}}
			}
			src.End = second[1]
		}
		out = append(out, src)
	}
	if len(out) == 0 {
		return nil, bad(s)
	}
	return out, nil
}

// Kinds are the kinds the from: lines read.
func (tl *Timeline) Kinds() []string {
	var out []string
	for _, s := range tl.Sources {
		if !contains(out, s.Kind) {
			out = append(out, s.Kind)
		}
	}
	return out
}

// GraphEntry is what Expand needs of an entry of the knowledge graph.
type GraphEntry struct {
	Kind, Slug, Name string
	Attrs            map[string]any
}

var isoRe = regexp.MustCompile(`^(\d{4})-(\d{2})(?:-(\d{2}))?(?:[T ].*)?$`)

// AttrDate reads an attribute value as a date: an ISO date or month,
// optionally with a time.
func AttrDate(v any) (Date, bool) {
	s, ok := v.(string)
	if !ok {
		return Date{}, false
	}
	m := isoRe.FindStringSubmatch(strings.TrimSpace(s))
	if m == nil {
		return Date{}, false
	}
	if m[3] == "" {
		return ParseDate(m[1] + "-" + m[2])
	}
	return ParseDate(m[1] + "-" + m[2] + "-" + m[3])
}

// AttrLabel turns an attribute name into words: cancel_by -> cancel by.
func AttrLabel(attr string) string {
	return strings.TrimSpace(strings.NewReplacer("_", " ", "-", " ").Replace(attr))
}

// Expand adds the events of the from: lines (ADR-0105) and sorts again;
// today decides only: future / past. It stops at MaxEvents.
func Expand(tl *Timeline, entries []GraphEntry, today time.Time) {
	day := time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, time.UTC)
	keep := func(d Date, end *Date) bool {
		last := d.End()
		if end != nil {
			last = end.End()
		}
		switch tl.Only {
		case "future":
			return !last.Before(day)
		case "past":
			return d.Start().Before(day)
		}
		return true
	}
	seen := map[string]bool{}
	add := func(e Event) {
		if len(tl.Events) < MaxEvents {
			tl.Events = append(tl.Events, e)
		}
	}
	for _, src := range tl.Sources {
		for _, en := range entries {
			if !strings.EqualFold(en.Kind, src.Kind) {
				continue
			}
			attrs := []string{src.Attr}
			if src.Attr == "" {
				attrs = attrs[:0]
				for k := range en.Attrs {
					attrs = append(attrs, k)
				}
				sort.Strings(attrs)
			}
			for _, a := range attrs {
				d, ok := AttrDate(en.Attrs[a])
				if !ok {
					continue
				}
				key := en.Slug + "\x00" + a
				ev := Event{From: d, Title: en.Name + " – " + AttrLabel(a), Color: src.Color, Line: src.Line, Entry: en.Slug, Number: MaxEvents + len(tl.Events)}
				if src.End != "" {
					if to, ok := AttrDate(en.Attrs[src.End]); ok && !to.End().Before(d.Start()) {
						ev.To = &to
						ev.Title = en.Name
						key += "\x00" + src.End
					}
				}
				if seen[key] || !keep(ev.From, ev.To) {
					continue
				}
				seen[key] = true
				add(ev)
			}
		}
	}
	sortEvents(tl)
}

func sortEvents(tl *Timeline) {
	sort.SliceStable(tl.Events, func(i, j int) bool {
		a, b := tl.Events[i].From.Start(), tl.Events[j].From.Start()
		if tl.Order == "desc" {
			return a.After(b)
		}
		return a.Before(b)
	})
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

var months = map[string][]string{
	"en": {"Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"},
	"de": {"Jan.", "Feb.", "März", "Apr.", "Mai", "Juni", "Juli", "Aug.", "Sep.", "Okt.", "Nov.", "Dez."},
}

func lang(locale string) string {
	if strings.HasPrefix(strings.ToLower(locale), "de") {
		return "de"
	}
	return "en"
}

// FormatDate writes a date in the reader's language: 2024, May 2024, 17 May 2024 / 17. Mai 2024.
func FormatDate(d Date, locale string) string {
	l := lang(locale)
	switch d.Prec {
	case 1:
		return strconv.Itoa(d.Y)
	case 2:
		return months[l][d.M-1] + " " + strconv.Itoa(d.Y)
	}
	if l == "de" {
		return fmt.Sprintf("%d. %s %d", d.D, months[l][d.M-1], d.Y)
	}
	return fmt.Sprintf("%d %s %d", d.D, months[l][d.M-1], d.Y)
}

// When is the event's date or range as text.
func When(e Event, locale string) string {
	s := FormatDate(e.From, locale)
	switch {
	case e.Open:
		if lang(locale) == "de" {
			return s + " – heute"
		}
		return s + " – today"
	case e.To != nil:
		return s + " – " + FormatDate(*e.To, locale)
	}
	return s
}

// GroupKey is the heading an event falls under ("" without grouping).
func GroupKey(tl *Timeline, e Event, locale string) string {
	switch tl.Group {
	case "year":
		return strconv.Itoa(e.From.Y)
	case "month":
		if e.From.Prec == 1 {
			return strconv.Itoa(e.From.Y)
		}
		return FormatDate(Date{Y: e.From.Y, M: e.From.M, Prec: 2}, locale)
	}
	return ""
}

// Plain is the title or text without Markdown marks (for SVG).
func Plain(s string) string {
	return markRe.ReplaceAllStringFunc(s, func(m string) string {
		sm := markRe.FindStringSubmatch(m)
		if sm[1] != "" {
			return sm[1]
		}
		return sm[2]
	})
}

func num(f float64) string { return strconv.FormatFloat(math.Round(f*100)/100, 'f', -1, 64) }

// TextWidth is a rough text width without a font engine.
func TextWidth(s string, size float64) float64 {
	w := 0.0
	for _, r := range s {
		switch {
		case strings.ContainsRune("MWmw@%", r):
			w += 0.9
		case r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("ÄÖÜ", r):
			w += 0.68
		case strings.ContainsRune("iljtf.,:;'|! ", r):
			w += 0.3
		default:
			w += 0.55
		}
	}
	return w * size
}

// wrap breaks text into lines of at most width pixels (at most maxLines).
func wrap(s string, size, width float64, maxLines int) []string {
	var lines []string
	for _, para := range strings.Split(s, "\n") {
		cur := ""
		for _, w := range strings.Fields(para) {
			next := strings.TrimSpace(cur + " " + w)
			if cur != "" && TextWidth(next, size) > width {
				lines = append(lines, cur)
				cur = w
			} else {
				cur = next
			}
		}
		if cur != "" {
			lines = append(lines, cur)
		}
	}
	if len(lines) > maxLines {
		lines = append(lines[:maxLines-1], strings.TrimSpace(lines[maxLines-1])+" …")
	}
	return lines
}

func clip(s string, n int) string {
	if utf8.RuneCountInString(s) > n {
		return string([]rune(s)[:n-1]) + "…"
	}
	return s
}

func color(e Event) string {
	if e.Color != "" {
		return e.Color
	}
	return "blue"
}

// SVG draws the timeline; width is the space available.
func SVG(tl *Timeline, width int, locale string) string {
	if len(tl.Events) == 0 {
		// from: lines that found no dates (ADR-0105).
		msg := "No dates found in the knowledge graph."
		if lang(locale) == "de" {
			msg = "Keine Daten im Wissensgraphen gefunden."
		}
		w := float64(max(width, 320))
		return fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %s 40" width="%s" height="40" role="img" aria-label="%s" style="font-family:var(--font-body,system-ui,sans-serif);max-width:100%%;height:auto"><text x="0" y="24" style="font-size:13px;fill:var(--muted)">%s</text></svg>`,
			num(w), num(w), escaper.Replace(ariaLabel(tl, locale)), escaper.Replace(msg))
	}
	if tl.Layout == "horizontal" {
		return horizontal(tl, width, locale)
	}
	return vertical(tl, width, locale)
}

const (
	titleSize = 14.0
	textSize  = 12.5
	dateSize  = 12.0
)

func vertical(tl *Timeline, width int, locale string) string {
	w := float64(max(width, 320))
	esc := escaper.Replace
	var body strings.Builder
	y := 8.0
	if tl.Title != "" {
		fmt.Fprintf(&body, `<text x="0" y="%s" style="font-size:16px;font-weight:600;fill:var(--fg)">%s</text>`, num(y+14), esc(Plain(tl.Title)))
		y += 32
	}
	lineX, textX := 18.0, 40.0
	top := y
	group := "\x00"
	for _, e := range tl.Events {
		if g := GroupKey(tl, e, locale); g != "" && g != group {
			group = g
			fmt.Fprintf(&body, `<rect x="%s" y="%s" width="%s" height="22" rx="11" style="fill:var(--surface2);stroke:var(--line)"/>`, num(lineX-18), num(y), num(TextWidth(g, 12)+24))
			fmt.Fprintf(&body, `<text x="%s" y="%s" style="font-size:12px;font-weight:600;fill:var(--fg)">%s</text>`, num(lineX-6), num(y+15), esc(g))
			y += 32
		}
		c := color(e)
		fmt.Fprintf(&body, `<circle cx="%s" cy="%s" r="6" style="fill:var(--tc-%s);stroke:var(--surface)" stroke-width="2"/>`, num(lineX), num(y+8), c)
		fmt.Fprintf(&body, `<text x="%s" y="%s" style="font-size:%spx;fill:var(--muted)">%s</text>`, num(textX), num(y+12), num(dateSize), esc(When(e, locale)))
		y += 18
		for _, l := range wrap(Plain(e.Title), titleSize, w-textX-8, 3) {
			fmt.Fprintf(&body, `<text x="%s" y="%s" style="font-size:%spx;font-weight:600;fill:var(--fg)">%s</text>`, num(textX), num(y+14), num(titleSize), esc(l))
			y += 19
		}
		for _, l := range wrap(Plain(e.Text), textSize, w-textX-8, 6) {
			fmt.Fprintf(&body, `<text x="%s" y="%s" style="font-size:%spx;fill:var(--fg)">%s</text>`, num(textX), num(y+13), num(textSize), esc(l))
			y += 17
		}
		y += 14
	}
	h := y
	var sb strings.Builder
	fmt.Fprintf(&sb, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %s %s" width="%s" height="%s" role="img" aria-label="%s" style="font-family:var(--font-body,system-ui,sans-serif);max-width:100%%;height:auto">`,
		num(w), num(h), num(w), num(h), esc(ariaLabel(tl, locale)))
	fmt.Fprintf(&sb, `<line x1="%s" y1="%s" x2="%s" y2="%s" style="stroke:var(--line)" stroke-width="2"/>`, num(lineX), num(top+4), num(lineX), num(h-10))
	sb.WriteString(body.String())
	sb.WriteString(`</svg>`)
	return sb.String()
}

func ariaLabel(tl *Timeline, locale string) string {
	if tl.Title != "" {
		return Plain(tl.Title)
	}
	if lang(locale) == "de" {
		return "Zeitstrahl"
	}
	return "Timeline"
}

// horizontal draws the events on a time axis: points as dots, ranges as
// bars, labels alternating above and below and spread so they do not overlap.
func horizontal(tl *Timeline, width int, locale string) string {
	esc := escaper.Replace
	events := append([]Event(nil), tl.Events...)
	sort.SliceStable(events, func(i, j int) bool { return events[i].From.Start().Before(events[j].From.Start()) })
	start := events[0].From.Start()
	end := start
	now := time.Now().UTC()
	for _, e := range events {
		t := e.From.End()
		if e.To != nil {
			t = e.To.End()
		}
		if e.Open {
			t = now
		}
		if t.After(end) {
			end = t
		}
	}
	span := end.Sub(start).Hours()
	if span <= 0 {
		span = 24
	}
	labelW := 150.0
	w := math.Max(float64(max(width, 480)), float64(len(events))*labelW/2+80)
	pad := 70.0
	xOf := func(t time.Time) float64 { return pad + (w-2*pad)*t.Sub(start).Hours()/span }
	axisY := 130.0
	if tl.Title != "" {
		axisY += 28
	}
	var body strings.Builder
	if tl.Title != "" {
		fmt.Fprintf(&body, `<text x="0" y="20" style="font-size:16px;font-weight:600;fill:var(--fg)">%s</text>`, esc(Plain(tl.Title)))
	}
	fmt.Fprintf(&body, `<line x1="%s" y1="%s" x2="%s" y2="%s" style="stroke:var(--line)" stroke-width="2"/>`, num(pad-20), num(axisY), num(w-pad+20), num(axisY))
	// Year ticks (or every few years on long spans).
	years := end.Year() - start.Year()
	step := max(1, years/8)
	for y := start.Year(); y <= end.Year(); y += step {
		t := time.Date(y, 1, 1, 0, 0, 0, 0, time.UTC)
		if t.Before(start) {
			continue
		}
		x := xOf(t)
		fmt.Fprintf(&body, `<line x1="%s" y1="%s" x2="%s" y2="%s" style="stroke:var(--line)"/><text x="%s" y="%s" text-anchor="middle" style="font-size:11px;fill:var(--muted)">%d</text>`,
			num(x), num(axisY-4), num(x), num(axisY+4), num(x), num(axisY+18), y)
	}
	// Labels: alternate above/below; on each side keep a row free of overlap.
	type slot struct{ right float64 }
	rows := map[int][]slot{}
	maxBelow := axisY + 30
	minAbove := axisY
	for i, e := range events {
		c := color(e)
		x1 := xOf(e.From.Start())
		if e.To != nil || e.Open {
			t := now
			if e.To != nil {
				t = e.To.End()
			}
			x2 := math.Max(xOf(t), x1+4)
			fmt.Fprintf(&body, `<rect x="%s" y="%s" width="%s" height="10" rx="5" style="fill:var(--tc-%s);opacity:.85"/>`, num(x1), num(axisY-5), num(x2-x1), c)
		} else {
			fmt.Fprintf(&body, `<circle cx="%s" cy="%s" r="6" style="fill:var(--tc-%s);stroke:var(--surface)" stroke-width="2"/>`, num(x1), num(axisY), c)
		}
		side := 1 // below
		if i%2 == 0 {
			side = -1 // above
		}
		title := clip(Plain(e.Title), 28)
		when := When(e, locale)
		lw := math.Max(TextWidth(title, 12.5), TextWidth(when, 11)) + 16
		lx := math.Min(math.Max(x1-lw/2, 0), w-lw)
		row := 0
		for ; ; row++ {
			ok := true
			for _, s := range rows[side*100+row] {
				if lx < s.right+6 {
					ok = false
					break
				}
			}
			if ok {
				break
			}
		}
		rows[side*100+row] = append(rows[side*100+row], slot{right: lx + lw})
		var ly float64
		if side < 0 {
			ly = axisY - 26 - float64(row)*44 - 36
			minAbove = math.Min(minAbove, ly)
		} else {
			ly = axisY + 26 + float64(row)*44
			maxBelow = math.Max(maxBelow, ly+40)
		}
		cy := ly + 36
		if side > 0 {
			cy = ly
		}
		fmt.Fprintf(&body, `<line x1="%s" y1="%s" x2="%s" y2="%s" style="stroke:var(--tc-%s)" stroke-dasharray="2 3"/>`, num(x1), num(axisY), num(x1), num(cy), c)
		fmt.Fprintf(&body, `<g><rect x="%s" y="%s" width="%s" height="36" rx="8" style="fill:var(--tb-%s);stroke:var(--tc-%s)"/>`, num(lx), num(ly), num(lw), c, c)
		fmt.Fprintf(&body, `<text x="%s" y="%s" style="font-size:11px;fill:var(--muted)">%s</text>`, num(lx+8), num(ly+14), esc(when))
		fmt.Fprintf(&body, `<text x="%s" y="%s" style="font-size:12.5px;font-weight:600;fill:var(--fg)">%s</text>`, num(lx+8), num(ly+29), esc(title))
		body.WriteString(`<title>` + esc(Plain(e.Title)) + `</title></g>`)
	}
	top := math.Min(0, minAbove-8)
	h := maxBelow + 8 - top
	var sb strings.Builder
	fmt.Fprintf(&sb, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 %s %s %s" width="%s" height="%s" role="img" aria-label="%s" style="font-family:var(--font-body,system-ui,sans-serif);max-width:100%%;height:auto">`,
		num(top), num(w), num(h), num(w), num(h), esc(ariaLabel(tl, locale)))
	sb.WriteString(body.String())
	sb.WriteString(`</svg>`)
	return sb.String()
}
