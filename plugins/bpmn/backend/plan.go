package main

import (
	"fmt"
	"strings"
	"unicode"

	"github.com/phoedox/phoedox-sdk/go/pdk"
)

// Kinds and relations of the plugin (see the manifest).
const (
	KindProcess = "process"
	KindStep    = "process_step"
	KindRole    = "process_role"
	KindSystem  = "process_system"

	RelStepOf      = "step_of"      // step -> process
	RelFlowsTo     = "flows_to"     // step -> step (sequence flow)
	RelPerformedBy = "performed_by" // step -> role
	RelUses        = "uses_system"  // step -> system
	RelPartOf      = "part_of"      // process -> process (subprocess, call activity)
	RelMessage     = "sends_to"     // step -> step, role or system (message flow)
)

// Plan is what an import writes: entries, links and one board per
// top-level process.
type Plan struct {
	Entries []Entry
	Links   []Link
	Boards  []Board
}

// Entry is an entry of the knowledge graph.
type Entry struct {
	Kind, Slug, Name string
	Attrs            map[string]any
}

// Link is a relation between two entries (by slug).
type Link struct {
	From, Rel, To string
	Attrs         map[string]any
}

// Board is a whiteboard for one process (and its subprocesses).
type Board struct {
	Process string // slug
	Title   string
	Content map[string]any
}

// Counts summarises a plan (dry run and result).
type Counts struct {
	Processes int `json:"processes"`
	Steps     int `json:"steps"`
	Roles     int `json:"roles"`
	Systems   int `json:"systems"`
	Flows     int `json:"flows"`
	Boards    int `json:"boards"`
}

func (p Plan) Counts() Counts {
	var c Counts
	for _, e := range p.Entries {
		switch e.Kind {
		case KindProcess:
			c.Processes++
		case KindStep:
			c.Steps++
		case KindRole:
			c.Roles++
		case KindSystem:
			c.Systems++
		}
	}
	for _, l := range p.Links {
		if l.Rel == RelFlowsTo {
			c.Flows++
		}
	}
	c.Boards = len(p.Boards)
	return c
}

// translit spells common letters with accents in plain letters (German
// umlauts as ae, oe, ue like Phoedox does).
var translit = strings.NewReplacer("ä", "ae", "ö", "oe", "ü", "ue", "ß", "ss", "æ", "ae", "ø", "o", "œ", "oe", "ł", "l",
	"á", "a", "à", "a", "â", "a", "ã", "a", "å", "a", "ā", "a", "é", "e", "è", "e", "ê", "e", "ë", "e", "ē", "e",
	"í", "i", "ì", "i", "î", "i", "ï", "i", "ó", "o", "ò", "o", "ô", "o", "õ", "o", "ú", "u", "ù", "u", "û", "u",
	"ñ", "n", "ç", "c", "č", "c", "š", "s", "ž", "z", "ř", "r", "ý", "y", "ğ", "g", "ş", "s", "ı", "i")

// Slugify makes an entry slug: lowercase letters, digits and hyphens.
func Slugify(s string) string {
	s = translit.Replace(strings.ToLower(s))
	var b strings.Builder
	dash := false
	for _, r := range s {
		switch {
		case r < 128 && (unicode.IsLetter(r) || unicode.IsDigit(r)):
			b.WriteRune(r)
			dash = false
		default:
			if !dash && b.Len() > 0 {
				b.WriteByte('-')
				dash = true
			}
		}
	}
	out := strings.Trim(b.String(), "-")
	if len(out) > 60 {
		out = strings.Trim(out[:60], "-")
	}
	return out
}

// BuildPlan turns a model into entries, links and boards. Slugs come from
// names (the process's name first for steps), so a second import of the
// same file updates the same entries.
func BuildPlan(m *Model, source string) Plan {
	var p Plan
	used := map[string]string{} // slug -> key that took it
	slug := func(key, base string) string {
		s := Slugify(base)
		if s == "" {
			s = "bpmn"
		}
		cand := s
		for i := 2; used[cand] != "" && used[cand] != key; i++ {
			cand = fmt.Sprintf("%s-%d", s, i)
		}
		used[cand] = key
		return cand
	}
	procSlug := map[string]string{}
	stepSlug := map[string]string{}
	roleSlug := map[string]string{}
	sysSlug := map[string]string{}
	stepProc := map[string]*Process{}
	for _, pr := range m.Processes {
		procSlug[pr.ID] = slug("p:"+pr.ID, pr.Name)
		for _, n := range pr.Nodes {
			stepProc[n.ID] = pr
		}
	}
	add := func(e Entry) { p.Entries = append(p.Entries, e) }
	link := func(from, rel, to string, attrs map[string]any) {
		if from != "" && to != "" {
			p.Links = append(p.Links, Link{From: from, Rel: rel, To: to, Attrs: attrs})
		}
	}
	for _, pr := range m.Processes {
		ps := procSlug[pr.ID]
		attrs := map[string]any{"bpmn_id": pr.ID}
		if pr.Doc != "" {
			attrs["description"] = pr.Doc
		}
		if source != "" {
			attrs["source"] = source
		}
		add(Entry{Kind: KindProcess, Slug: ps, Name: pr.Name, Attrs: attrs})
		if pr.Parent != "" {
			link(ps, RelPartOf, procSlug[pr.Parent], nil)
		}
		for _, l := range pr.Lanes {
			if l.Name == "" {
				continue
			}
			// The same role name in several processes is one role.
			rs := slug("r:"+strings.ToLower(l.Name), l.Name)
			if _, done := roleSlug["n:"+strings.ToLower(l.Name)]; !done {
				add(Entry{Kind: KindRole, Slug: rs, Name: l.Name, Attrs: map[string]any{"bpmn_id": l.ID}})
				roleSlug["n:"+strings.ToLower(l.Name)] = rs
			}
			roleSlug[l.ID] = roleSlug["n:"+strings.ToLower(l.Name)]
		}
		for _, s := range pr.Stores {
			name := s.Name
			if name == "" {
				name = s.ID
			}
			key := "n:" + strings.ToLower(name)
			if _, done := sysSlug[key]; !done {
				sysSlug[key] = slug("s:"+strings.ToLower(name), name)
				add(Entry{Kind: KindSystem, Slug: sysSlug[key], Name: name, Attrs: map[string]any{"bpmn_id": s.ID, "system_type": "data_store"}})
			}
			sysSlug[s.ID] = sysSlug[key]
		}
		for i, n := range pr.Order() {
			name := n.Name
			if name == "" {
				name = stepLabel(n.Kind)
			}
			ss := slug("s:"+n.ID, pr.Name+" "+name)
			stepSlug[n.ID] = ss
			attrs := map[string]any{"bpmn_id": n.ID, "step_type": n.Kind, "order": i + 1}
			if n.Doc != "" {
				attrs["description"] = n.Doc
			}
			if n.Event != "" {
				attrs["trigger"] = n.Event
			}
			add(Entry{Kind: KindStep, Slug: ss, Name: name, Attrs: attrs})
			link(ss, RelStepOf, ps, nil)
			link(ss, RelPerformedBy, roleSlug[n.Lane], nil)
		}
	}
	for _, pt := range m.Partners {
		if pt.Name == "" {
			continue
		}
		key := "n:" + strings.ToLower(pt.Name)
		if _, done := sysSlug[key]; !done {
			sysSlug[key] = slug("s:"+strings.ToLower(pt.Name), pt.Name)
			add(Entry{Kind: KindSystem, Slug: sysSlug[key], Name: pt.Name, Attrs: map[string]any{"bpmn_id": pt.ID, "system_type": "partner"}})
		}
		sysSlug[pt.ID] = sysSlug[key]
	}
	// Second pass: links that need every slug.
	for _, pr := range m.Processes {
		for _, n := range pr.Nodes {
			for _, s := range n.Stores {
				link(stepSlug[n.ID], RelUses, sysSlug[s], nil)
			}
			if n.Kind == "call_activity" && n.Calls != "" {
				link(procSlug[n.Calls], RelPartOf, procSlug[pr.ID], nil)
			}
		}
		for _, f := range pr.Flows {
			var attrs map[string]any
			if f.Name != "" || f.Condition != "" {
				attrs = map[string]any{}
				if f.Name != "" {
					attrs["label"] = f.Name
				}
				if f.Condition != "" {
					attrs["condition"] = f.Condition
				}
			}
			link(stepSlug[f.From], RelFlowsTo, stepSlug[f.To], attrs)
		}
	}
	ref := func(id string) string {
		if s := stepSlug[id]; s != "" {
			return s
		}
		return sysSlug[id]
	}
	for _, f := range m.Messages {
		var attrs map[string]any
		if f.Name != "" {
			attrs = map[string]any{"label": f.Name}
		}
		link(ref(f.From), RelMessage, ref(f.To), attrs)
	}
	for _, pr := range m.Processes {
		if pr.Parent == "" {
			p.Boards = append(p.Boards, Board{Process: procSlug[pr.ID], Title: pr.Name, Content: BoardFor(m, pr, stepSlug, sysSlug)})
		}
	}
	return p
}

// stepLabel names steps without a name.
func stepLabel(kind string) string {
	switch kind {
	case "start_event":
		return "Start"
	case "end_event":
		return "End"
	}
	return strings.ReplaceAll(kind, "_", " ")
}

// Ops turns the plan into graph changes (entries first, then links).
func (p Plan) Ops() *pdk.GraphOps {
	ops := &pdk.GraphOps{}
	for _, e := range p.Entries {
		ops.UpsertNamed(e.Kind, e.Slug, e.Name, e.Attrs)
	}
	for _, l := range p.Links {
		ops.Link(l.From, l.Rel, l.To, l.Attrs)
	}
	return ops
}
