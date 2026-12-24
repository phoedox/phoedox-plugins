package main

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/phoedox/phoedox-sdk/go/pdk"
)

// TreeDoc is the content of a family tree document (ADR-0128): the start
// person and the view of its "Tree" tab. The other tabs (people, origin
// map, sources) come from the project's relatives.
type TreeDoc struct {
	Root        string   `json:"root,omitempty"`
	View        string   `json:"view,omitempty"` // family | ancestors | descendants
	Generations int      `json:"generations,omitempty"`
	Side        string   `json:"side,omitempty"` // "" | mother | father
	Open        []string `json:"open,omitempty"`
	Closed      []string `json:"closed,omitempty"`
	Title       string   `json:"title,omitempty"`
}

// ReadTreeDoc reads and cleans a document's content; problems name the field.
func ReadTreeDoc(raw json.RawMessage) (TreeDoc, []pdk.DocProblem) {
	var d TreeDoc
	var ps []pdk.DocProblem
	if len(strings.TrimSpace(string(raw))) > 0 {
		if err := json.Unmarshal(raw, &d); err != nil {
			return TreeDoc{}, []pdk.DocProblem{{Message: "content must be an object {root, view, generations, side, open, closed, title}: " + err.Error()}}
		}
	}
	d.Root = strings.TrimPrefix(strings.TrimSpace(d.Root), "@")
	if d.Root != "" && slugLine.FindStringSubmatch("@"+d.Root) == nil {
		ps = append(ps, pdk.DocProblem{Path: "root", Message: fmt.Sprintf("%q is not an entry like anna-mueller", d.Root)})
	}
	if d.View == "" {
		d.View = "family"
	} else if v, ok := ParseView(d.View); ok && v != "map" {
		d.View = v
	} else {
		ps = append(ps, pdk.DocProblem{Path: "view", Message: fmt.Sprintf("view %q: write family, ancestors or descendants (the origin map is its own tab)", d.View)})
	}
	if d.Generations == 0 {
		d.Generations = 4
	} else if d.Generations < 1 || d.Generations > 8 {
		ps = append(ps, pdk.DocProblem{Path: "generations", Message: "generations must be a number from 1 to 8"})
	}
	if s, ok := ParseSide(d.Side); ok {
		d.Side = s
	} else {
		ps = append(ps, pdk.DocProblem{Path: "side", Message: fmt.Sprintf("side %q: write mother, father or leave it empty", d.Side)})
	}
	tg := map[string]map[string]bool{}
	for _, o := range d.Open {
		if err := ParseToggles(o, true, tg); err != nil {
			ps = append(ps, pdk.DocProblem{Path: "open", Message: err.Error()})
		}
	}
	for _, c := range d.Closed {
		if err := ParseToggles(c, false, tg); err != nil {
			ps = append(ps, pdk.DocProblem{Path: "closed", Message: err.Error()})
		}
	}
	d.Title = strings.TrimSpace(d.Title)
	return d, ps
}

// Spec is the chart of the document's tree tab.
func (d TreeDoc) Spec() Spec {
	s := Spec{Root: d.Root, View: d.View, Generations: d.Generations, Side: d.Side, Title: d.Title, Toggles: map[string]map[string]bool{}}
	for _, o := range d.Open {
		_ = ParseToggles(o, true, s.Toggles)
	}
	for _, c := range d.Closed {
		_ = ParseToggles(c, false, s.Toggles)
	}
	return s
}

// ValidateTreeDoc checks a family tree document (doc_validate): the fields,
// and that the start person is a relative of the project.
func ValidateTreeDoc(f *Family, raw json.RawMessage) pdk.DocValidateResult {
	d, ps := ReadTreeDoc(raw)
	res := pdk.DocValidateResult{Problems: ps}
	if d.Root != "" && len(ps) == 0 {
		if p := f.Find(d.Root); p == nil {
			res.Problems = append(res.Problems, pdk.DocProblem{Path: "root", Message: "no relative @" + d.Root + " in this project (genealogy.find finds people)"})
		} else {
			d.Root = p.Slug
		}
	}
	if len(res.Problems) > 0 {
		return res
	}
	res.Content, _ = json.Marshal(d)
	text := []string{}
	if d.Title != "" {
		text = append(text, d.Title)
	}
	if d.Root != "" {
		text = append(text, "@"+d.Root)
	}
	res.Text = strings.Join(text, "\n")
	return res
}

// RenderTreeDoc draws the document's tree for publications, the offline
// copy and printing (doc_render); living people follow the privacy setting
// when the copy is public.
func RenderTreeDoc(h Host, in pdk.DocRenderInput) (pdk.DocRenderResult, error) {
	d, _ := ReadTreeDoc(in.Content)
	if d.Root == "" {
		return pdk.DocRenderResult{SVG: `<svg xmlns="http://www.w3.org/2000/svg" width="320" height="40"></svg>`}, nil
	}
	f, err := load(h)
	if err != nil {
		return pdk.DocRenderResult{}, err
	}
	pv := open()
	if in.Public {
		opts := h.Settings().withDefaults()
		pv = Privacy{f: f, now: h.Now().Year(), years: opts.LivingYears, Mode: opts.LivingPublic}
	}
	s := d.Spec()
	if s.Title == "" {
		s.Title = in.Title
	}
	l := lang(in.Locale)
	return pdk.DocRenderResult{SVG: SVG(Layout(f, s, pv, l), l)}, nil
}
