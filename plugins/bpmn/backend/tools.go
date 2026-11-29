package main

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/phoedox/phoedox-sdk/go/pdk"
)

//go:embed guide.md
var guide string

// Host is what the plugin needs from Phoedox (pdk in WASM, a fake in tests).
type Host interface {
	Apply(*pdk.GraphOps) (pdk.ApplyResult, error)
	Subgraph(kinds ...string) (pdk.Subgraph, error)
	SaveDoc(pdk.DocSave) (pdk.DocResult, error)
	KVGet(key string, out any) (bool, error)
	KVSet(key string, value any) error
}

func decodeArgs[T any](raw json.RawMessage) (T, error) {
	var v T
	if len(raw) == 0 {
		return v, nil
	}
	if err := json.Unmarshal(raw, &v); err != nil {
		return v, fmt.Errorf("arguments: %v", err)
	}
	return v, nil
}

// ImportResult is what an import did (or would do with dry_run).
type ImportResult struct {
	Counts
	Processes []string      `json:"process_names"`
	Boards    []BoardResult `json:"boards,omitempty"`
	Applied   int           `json:"applied,omitempty"`
	// Suggestions: AI writes in projects that only suggest.
	Suggestions int    `json:"suggestions,omitempty"`
	Hint        string `json:"hint,omitempty"`
}

// BoardResult is a whiteboard the import wrote.
type BoardResult struct {
	Process  string `json:"process"`
	Document string `json:"document,omitempty"`
	Status   string `json:"status"` // created | updated | suggested
}

// RunTool answers the plugin's tools.
func RunTool(h Host, tc pdk.ToolCall) (any, error) {
	switch tc.Name {
	case "bpmn.guide":
		return guide, nil
	case "bpmn.import":
		in, err := decodeArgs[struct {
			BPMN     string `json:"bpmn"`
			Content  string `json:"content"`
			Filename string `json:"filename"`
			Category string `json:"category"`
			DryRun   bool   `json:"dry_run"`
		}](tc.Args)
		if err != nil {
			return nil, err
		}
		// The import dialog (ADR-0098) sends content and filename.
		if in.BPMN == "" {
			in.BPMN = in.Content
		}
		if strings.TrimSpace(in.BPMN) == "" {
			return nil, errors.New("bpmn is required: the content of a BPMN 2.0 file (.bpmn or .xml)")
		}
		return Import(h, []byte(in.BPMN), in.Filename, in.Category, in.DryRun)
	case "bpmn.process":
		in, err := decodeArgs[struct {
			Process string `json:"process"`
		}](tc.Args)
		if err != nil {
			return nil, err
		}
		g, err := h.Subgraph(KindProcess, KindStep, KindRole, KindSystem)
		if err != nil {
			return nil, err
		}
		return Outline(g, in.Process)
	}
	return nil, fmt.Errorf("unknown tool %s", tc.Name)
}

// Import reads a BPMN file and writes entries, links and whiteboards.
func Import(h Host, data []byte, filename, category string, dryRun bool) (ImportResult, error) {
	m, err := Parse(data)
	if err != nil {
		return ImportResult{}, err
	}
	plan := BuildPlan(m, filename)
	res := ImportResult{Counts: plan.Counts()}
	for _, e := range plan.Entries {
		if e.Kind == KindProcess {
			res.Processes = append(res.Processes, e.Name)
		}
	}
	if dryRun {
		return res, nil
	}
	ar, err := h.Apply(plan.Ops())
	if err != nil {
		return res, err
	}
	res.Applied, res.Suggestions = ar.Applied, ar.Suggestions
	if category == "" {
		category = "Processes"
	}
	for _, b := range plan.Boards {
		content, _ := json.Marshal(b.Content)
		key := "board:" + b.Process
		var ref string
		_, _ = h.KVGet(key, &ref)
		br := BoardResult{Process: b.Process}
		save := pdk.DocSave{Type: "whiteboard", Title: b.Title, Category: category, Content: content}
		var dr pdk.DocResult
		if ref != "" {
			// A second import replaces the board's drawing (versions keep the old one).
			dr, err = h.SaveDoc(pdk.DocSave{Ref: ref, Content: content})
			br.Status = "updated"
		}
		if ref == "" || err != nil {
			dr, err = h.SaveDoc(save)
			br.Status = "created"
		}
		if err != nil {
			return res, fmt.Errorf("whiteboard %s: %v", b.Title, err)
		}
		if dr.Document != nil {
			br.Document = dr.Document.Slug
			if br.Status == "created" {
				_ = h.KVSet(key, dr.Document.ID)
			}
		} else if !dr.Applied {
			br.Status = "suggested"
		}
		res.Boards = append(res.Boards, br)
	}
	if res.Suggestions > 0 || slicesAny(res.Boards, func(b BoardResult) bool { return b.Status == "suggested" }) {
		res.Hint = "Some changes wait as suggestions that a person accepts in Phoedox."
	}
	return res, nil
}

func slicesAny[T any](s []T, f func(T) bool) bool {
	for _, x := range s {
		if f(x) {
			return true
		}
	}
	return false
}

// Outline describes a process for AI clients: its steps in flow order
// with role, systems and what follows (with conditions), as Markdown.
func Outline(g pdk.Subgraph, ref string) (string, error) {
	byID := map[string]pdk.Entity{}
	var procs []pdk.Entity
	for _, e := range g.Entities {
		byID[e.ID] = e
		if e.Kind == KindProcess {
			procs = append(procs, e)
		}
	}
	sort.Slice(procs, func(i, j int) bool { return procs[i].Name < procs[j].Name })
	ref = strings.TrimPrefix(strings.TrimSpace(ref), "@")
	if ref == "" {
		if len(procs) == 0 {
			return "No processes yet. Import a BPMN file with bpmn.import (or New → Import in Phoedox).", nil
		}
		var b strings.Builder
		b.WriteString("Processes (call bpmn.process with one of them):\n")
		for _, p := range procs {
			fmt.Fprintf(&b, "- @%s %s\n", p.Slug, p.Name)
		}
		return b.String(), nil
	}
	var proc *pdk.Entity
	for i := range procs {
		if procs[i].Slug == ref || procs[i].ID == ref || strings.EqualFold(procs[i].Name, ref) {
			proc = &procs[i]
		}
	}
	if proc == nil {
		return "", fmt.Errorf("no process %q (bpmn.process without process lists them)", ref)
	}
	out := map[string][]pdk.Edge{}
	for _, e := range g.Edges {
		out[e.From] = append(out[e.From], e)
	}
	var steps []pdk.Entity
	var subs []pdk.Entity
	for _, e := range g.Edges {
		if e.Rel == RelStepOf && e.To == proc.ID {
			steps = append(steps, byID[e.From])
		}
		if e.Rel == RelPartOf && e.To == proc.ID {
			subs = append(subs, byID[e.From])
		}
	}
	order := func(e pdk.Entity) float64 { f, _ := e.Attrs["order"].(float64); return f }
	sort.SliceStable(steps, func(i, j int) bool { return order(steps[i]) < order(steps[j]) })
	var b strings.Builder
	fmt.Fprintf(&b, "# Process @%s %s\n", proc.Slug, proc.Name)
	if d, _ := proc.Attrs["description"].(string); d != "" {
		fmt.Fprintf(&b, "\n%s\n", d)
	}
	b.WriteString("\n## Steps in flow order\n")
	for i, s := range steps {
		typ, _ := s.Attrs["step_type"].(string)
		fmt.Fprintf(&b, "%d. @%s **%s** (%s)", i+1, s.Slug, s.Name, strings.ReplaceAll(typ, "_", " "))
		var role, systems, next []string
		for _, e := range out[s.ID] {
			t := byID[e.To]
			switch e.Rel {
			case RelPerformedBy:
				role = append(role, t.Name)
			case RelUses:
				systems = append(systems, "@"+t.Slug)
			case RelFlowsTo:
				n := "@" + t.Slug
				if l, _ := e.Attrs["label"].(string); l != "" {
					n += " [" + l + "]"
				} else if c, _ := e.Attrs["condition"].(string); c != "" {
					n += " [if " + c + "]"
				}
				next = append(next, n)
			}
		}
		if len(role) > 0 {
			fmt.Fprintf(&b, " – role: %s", strings.Join(role, ", "))
		}
		if len(systems) > 0 {
			fmt.Fprintf(&b, " – systems: %s", strings.Join(systems, ", "))
		}
		if len(next) > 0 {
			fmt.Fprintf(&b, " → %s", strings.Join(next, ", "))
		}
		b.WriteString("\n")
		if d, _ := s.Attrs["description"].(string); d != "" {
			fmt.Fprintf(&b, "   %s\n", strings.ReplaceAll(d, "\n", "\n   "))
		}
	}
	if len(subs) > 0 {
		b.WriteString("\n## Subprocesses\n")
		for _, s := range subs {
			fmt.Fprintf(&b, "- @%s %s\n", s.Slug, s.Name)
		}
	}
	return b.String(), nil
}
