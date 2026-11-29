package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/phoedox/phoedox-sdk/go/pdk"
)

// markChanged sets status "changed" and previous_text on upserts of
// requirements whose text differs from the stored one while something
// satisfies them; it returns how many.
func markChanged(ops *pdk.GraphOps, g pdk.Subgraph) int {
	type cur struct {
		text   string
		linked bool
	}
	old := map[string]*cur{}
	ids := map[string]string{}
	for _, e := range g.Entities {
		if e.Kind == KindRequirement {
			t, _ := e.Attrs["text"].(string)
			old[e.Slug] = &cur{text: t}
			ids[e.ID] = e.Slug
		}
	}
	for _, ed := range g.Edges {
		if ed.Rel == RelSatisfies {
			if c := old[ids[ed.To]]; c != nil {
				c.linked = true
			}
		}
	}
	n := 0
	for i, o := range ops.Ops {
		c := old[o.ID]
		if o.Op != "upsert" || o.Kind != KindRequirement || c == nil || !c.linked {
			continue
		}
		t, _ := o.Attrs["text"].(string)
		if t != "" && c.text != "" && strings.Join(strings.Fields(t), " ") != strings.Join(strings.Fields(c.text), " ") {
			ops.Ops[i].Attrs["status"] = "changed"
			ops.Ops[i].Attrs["previous_text"] = c.text
			n++
		}
	}
	return n
}

// coverageTitle names a report after its scope.
func coverageTitle(g pdk.Subgraph, scope string) string {
	scope = strings.TrimPrefix(strings.TrimSpace(scope), "@")
	for _, e := range g.Entities {
		if e.Slug == scope {
			return "Coverage: " + e.Name
		}
	}
	return "Coverage of all requirements"
}

// SaveReport writes the coverage as a page (and updates it later); the
// page can be printed as PDF for audits.
func SaveReport(h Host, rep CoverageReport, title, category string) (map[string]any, error) {
	if category == "" {
		category = "Requirements"
	}
	md := rep.Markdown(title)
	key := "report:" + rep.Scope
	var ref string
	_, _ = h.KVGet(key, &ref)
	var dr pdk.DocResult
	var err error
	if ref != "" {
		dr, err = h.SaveDoc(pdk.DocSave{Ref: ref, Markdown: &md})
	}
	if ref == "" || err != nil {
		dr, err = h.SaveDoc(pdk.DocSave{Type: "markdown", Title: title, Category: category, Markdown: &md})
		if err == nil && dr.Document != nil {
			_ = h.KVSet(key, dr.Document.ID)
		}
	}
	if err != nil {
		return nil, err
	}
	out := map[string]any{"satisfied": rep.Satisfied, "open": rep.Open, "open_must": rep.OpenMust, "changed": rep.Changed}
	if dr.Document != nil {
		out["page"] = dr.Document.Slug
	} else {
		out["hint"] = "The page waits as a suggestion that a person accepts in Phoedox."
	}
	return out, nil
}

// Suggestion is a proposed satisfies link.
type Suggestion struct {
	Step        string `json:"step"`
	Requirement string `json:"requirement"`
	Reason      string `json:"reason,omitempty"`
	Confidence  string `json:"confidence,omitempty"`
}

// SuggestLinks asks the AI which steps of a process satisfy which
// requirements (of a regulation, or all). With apply the links are made
// (as the caller: AI clients' writes may become suggestions).
func SuggestLinks(h Host, g pdk.Subgraph, process, regulation string, apply bool) (map[string]any, error) {
	process = strings.TrimPrefix(strings.TrimSpace(process), "@")
	regulation = strings.TrimPrefix(strings.TrimSpace(regulation), "@")
	if process == "" {
		return nil, errors.New("process is required: the slug of a process (bpmn.process lists them)")
	}
	byID := map[string]pdk.Entity{}
	bySlug := map[string]pdk.Entity{}
	for _, e := range g.Entities {
		byID[e.ID] = e
		bySlug[e.Slug] = e
	}
	proc, ok := bySlug[process]
	if !ok {
		return nil, fmt.Errorf("no process %q", process)
	}
	regID := ""
	if regulation != "" {
		r, ok := bySlug[regulation]
		if !ok || r.Kind != KindRegulation {
			return nil, fmt.Errorf("no regulation %q", regulation)
		}
		regID = r.ID
	}
	var steps, reqs strings.Builder
	have := map[string]bool{}
	nSteps, nReqs := 0, 0
	for _, ed := range g.Edges {
		if ed.Rel == "step_of" && ed.To == proc.ID {
			st := byID[ed.From]
			typ := fmt.Sprint(st.Attrs["step_type"])
			if strings.HasSuffix(typ, "_event") || strings.HasSuffix(typ, "_gateway") {
				continue
			}
			desc, _ := st.Attrs["description"].(string)
			fmt.Fprintf(&steps, "- %s: %s (%s) %s\n", st.Slug, st.Name, typ, desc)
			nSteps++
		}
		if ed.Rel == RelSatisfies {
			have[byID[ed.From].Slug+">"+byID[ed.To].Slug] = true
		}
	}
	regOf := map[string]string{}
	for _, ed := range g.Edges {
		if ed.Rel == RelRequirementOf {
			regOf[ed.From] = ed.To
		}
	}
	for _, e := range g.Entities {
		if e.Kind != KindRequirement || (regID != "" && regOf[e.ID] != regID) {
			continue
		}
		text, _ := e.Attrs["text"].(string)
		fmt.Fprintf(&reqs, "- %s: %s – %s\n", e.Slug, e.Name, text)
		nReqs++
	}
	if nSteps == 0 || nReqs == 0 {
		return nil, fmt.Errorf("nothing to match: %d steps, %d requirements", nSteps, nReqs)
	}
	if reqs.Len()+steps.Len() > 150_000 {
		return nil, errors.New("too many requirements for one call: limit it to one regulation")
	}
	answer, err := h.Ask(suggestPrompt, "Steps:\n"+steps.String()+"\nRequirements:\n"+reqs.String(), 6000)
	if err != nil {
		return nil, err
	}
	s := strings.TrimSpace(answer)
	if i := strings.Index(s, "["); i >= 0 {
		if j := strings.LastIndex(s, "]"); j > i {
			s = s[i : j+1]
		}
	}
	var sugs []Suggestion
	if err := json.Unmarshal([]byte(s), &sugs); err != nil {
		return nil, fmt.Errorf("the AI's answer is not a JSON list: %v", err)
	}
	var out []Suggestion
	for _, sg := range sugs {
		st, ok1 := bySlug[sg.Step]
		rq, ok2 := bySlug[sg.Requirement]
		if !ok1 || !ok2 || rq.Kind != KindRequirement || st.Kind == KindRequirement || have[sg.Step+">"+sg.Requirement] {
			continue
		}
		out = append(out, sg)
	}
	res := map[string]any{"suggestions": out}
	if apply && len(out) > 0 {
		ops := &pdk.GraphOps{}
		for _, sg := range out {
			ops.Link(sg.Step, RelSatisfies, sg.Requirement, map[string]any{"reason": sg.Reason, "by": "ai"})
		}
		ar, err := h.Apply(ops)
		if err != nil {
			return nil, err
		}
		res["applied"], res["waiting"] = ar.Applied, ar.Suggestions
	}
	return res, nil
}
