package main

import (
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/phoedox/phoedox-sdk/go/pdk"
)

//go:embed guide.md
var guide string

//go:embed extract.md
var extractPrompt string

//go:embed suggest.md
var suggestPrompt string

// Host is what the plugin needs from Phoedox (pdk in WASM, a fake in tests).
type Host interface {
	Apply(*pdk.GraphOps) (pdk.ApplyResult, error)
	Extract(data []byte, filename string) (pdk.TextResult, error)
	Ask(system, prompt string, maxTokens int) (string, error)
	KVGet(key string, out any) (bool, error)
	KVSet(key string, value any) error
	Subgraph(kinds ...string) (pdk.Subgraph, error)
	SaveDoc(pdk.DocSave) (pdk.DocResult, error)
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

// Result is what an import did (or would do with dry_run).
type Result struct {
	Requirements int      `json:"requirements"`
	Regulations  int      `json:"regulations"`
	Must         int      `json:"must,omitempty"`
	Should       int      `json:"should,omitempty"`
	May          int      `json:"may,omitempty"`
	Examples     []string `json:"examples,omitempty"`
	Columns      []string `json:"columns,omitempty"` // table import: which column became which field
	Method       string   `json:"method,omitempty"`  // document import: ai or rules
	Applied      int      `json:"applied,omitempty"`
	Changed      int      `json:"changed,omitempty"` // re-import: wording changed while linked
	Suggestions  int      `json:"suggestions,omitempty"`
	Hint         string   `json:"hint,omitempty"`
}

func summarize(reqs []Requirement) Result {
	r := Result{Requirements: len(reqs)}
	srcs := map[string]bool{}
	for i, q := range reqs {
		if q.Source != "" {
			srcs[q.Source] = true
		}
		switch q.Level {
		case "must":
			r.Must++
		case "should":
			r.Should++
		case "may":
			r.May++
		}
		if i < 5 {
			ex := q.Title
			if q.Number != "" {
				ex = q.Number + " " + ex
			}
			r.Examples = append(r.Examples, ex)
		}
	}
	r.Regulations = len(srcs)
	return r
}

func write(h Host, reqs []Requirement, res Result, dryRun bool) (Result, error) {
	if len(reqs) == 0 {
		return res, errors.New("no requirements found")
	}
	if dryRun {
		return res, nil
	}
	ops := Plan(reqs)
	// Requirements whose wording changed while something satisfies them are
	// marked "changed" with the previous text, so people check the links.
	if g, err := h.Subgraph(KindRequirement); err == nil {
		res.Changed = markChanged(ops, g)
	}
	// Large catalogs in batches (Phoedox takes 500 ops per call).
	for i := 0; i < len(ops.Ops); i += 400 {
		part := &pdk.GraphOps{Ops: ops.Ops[i:min(i+400, len(ops.Ops))]}
		ar, err := h.Apply(part)
		if err != nil {
			return res, err
		}
		res.Applied += ar.Applied
		res.Suggestions += ar.Suggestions
	}
	if res.Suggestions > 0 {
		res.Hint = "Some changes wait as suggestions that a person accepts in Phoedox."
	}
	return res, nil
}

func sourceName(source, filename string) string {
	if strings.TrimSpace(source) != "" {
		return strings.TrimSpace(source)
	}
	base := strings.TrimSuffix(filepath.Base(filename), filepath.Ext(filename))
	return strings.TrimSpace(strings.NewReplacer("_", " ", "-", " ").Replace(base))
}

// RunTool answers the plugin's tools.
func RunTool(h Host, tc pdk.ToolCall) (any, error) {
	switch tc.Name {
	case "requirements.guide":
		return guide, nil
	case "requirements.add":
		in, err := decodeArgs[struct {
			Requirements []Requirement `json:"requirements"`
			Source       string        `json:"source"`
			DryRun       bool          `json:"dry_run"`
		}](tc.Args)
		if err != nil {
			return nil, err
		}
		if len(in.Requirements) > 2000 {
			return nil, errors.New("at most 2000 requirements per call")
		}
		reqs := clean(in.Requirements, in.Source)
		return write(h, reqs, summarize(reqs), in.DryRun)
	case "requirements.coverage":
		in, err := decodeArgs[struct {
			Scope  string `json:"scope"`
			Level  string `json:"level"`
			Format string `json:"format"`
		}](tc.Args)
		if err != nil {
			return nil, err
		}
		g, err := h.Subgraph()
		if err != nil {
			return nil, err
		}
		rep, err := Coverage(g, in.Scope, in.Level)
		if err != nil {
			return nil, err
		}
		switch in.Format {
		case "csv":
			return rep.CSV(), nil
		case "json":
			return rep, nil
		}
		return rep.Markdown(coverageTitle(g, in.Scope)), nil
	case "requirements.report":
		in, err := decodeArgs[struct {
			Scope    string `json:"scope"`
			Category string `json:"category"`
		}](tc.Args)
		if err != nil {
			return nil, err
		}
		g, err := h.Subgraph()
		if err != nil {
			return nil, err
		}
		rep, err := Coverage(g, in.Scope, "")
		if err != nil {
			return nil, err
		}
		return SaveReport(h, rep, coverageTitle(g, in.Scope), in.Category)
	case "requirements.suggest_links":
		in, err := decodeArgs[struct {
			Process    string `json:"process"`
			Regulation string `json:"regulation"`
			Apply      bool   `json:"apply"`
		}](tc.Args)
		if err != nil {
			return nil, err
		}
		g, err := h.Subgraph()
		if err != nil {
			return nil, err
		}
		return SuggestLinks(h, g, in.Process, in.Regulation, in.Apply)
	case "requirements.import_table":
		in, err := decodeArgs[struct {
			pdk.ImportFile
			Source  string            `json:"source"`
			Sheet   string            `json:"sheet"`
			Columns map[string]string `json:"columns"`
		}](tc.Args)
		if err != nil {
			return nil, err
		}
		data, err := in.Bytes()
		if err != nil || len(data) == 0 {
			return nil, errors.New("content is required: the CSV text, or an Excel file as content_base64")
		}
		t, err := ReadTable(data, in.Sheet)
		if err != nil {
			return nil, err
		}
		cols, err := DetectColumns(t.Header, in.Columns)
		if err != nil {
			return nil, err
		}
		reqs := FromTable(t, cols, sourceName(in.Source, in.Filename))
		res := summarize(reqs)
		for _, f := range []string{"number", "title", "text", "source", "location", "level", "category", "status"} {
			if i, ok := cols[f]; ok {
				res.Columns = append(res.Columns, fmt.Sprintf("%s → %s", t.Header[i], f))
			}
		}
		return write(h, reqs, res, in.DryRun)
	case "requirements.import_document":
		in, err := decodeArgs[struct {
			pdk.ImportFile
			Source string `json:"source"`
			Method string `json:"method"` // ai (default) or rules
		}](tc.Args)
		if err != nil {
			return nil, err
		}
		data, err := in.Bytes()
		if err != nil || len(data) == 0 {
			return nil, errors.New("content is required: the document's text, or a PDF/Word file as content_base64")
		}
		reqs, method, err := FromDocument(h, data, in.Filename, sourceName(in.Source, in.Filename), in.Method)
		if err != nil {
			return nil, err
		}
		res := summarize(reqs)
		res.Method = method
		if method == "rules" {
			res.Hint = "Read by rules (numbered clauses with must/shall/muss …) because the project has no AI for background jobs; check the result, or let an AI client import with requirements.add."
		}
		return write(h, reqs, res, in.DryRun)
	}
	return nil, fmt.Errorf("unknown tool %s", tc.Name)
}

// FromDocument reads requirements from a document: with the AI if the
// project has one (the answer is kept, so the import after a preview does
// not ask again), else by rules.
func FromDocument(h Host, data []byte, filename, source, method string) ([]Requirement, string, error) {
	tr, err := h.Extract(data, filename)
	if err != nil {
		return nil, "", err
	}
	if strings.TrimSpace(tr.Text) == "" {
		return nil, "", errors.New("the document has no text (scanned pages need OCR)")
	}
	if method == "rules" {
		return Heuristic(tr.Text, tr.Pages, source), "rules", nil
	}
	sum := sha256.Sum256(data)
	key := "extract:" + hex.EncodeToString(sum[:12])
	var cached []Requirement
	if ok, _ := h.KVGet(key, &cached); ok && len(cached) > 0 {
		return clean(cached, source), "ai", nil
	}
	var all []Requirement
	for i, p := range Parts(tr.Text, tr.Pages) {
		prompt := fmt.Sprintf("Document: %s\nPart %d\n\n%s", source, i+1, p.Text)
		answer, err := h.Ask(extractPrompt, prompt, 8000)
		if err != nil {
			if i == 0 && method == "" {
				// No AI for this project: read by rules instead.
				return Heuristic(tr.Text, tr.Pages, source), "rules", nil
			}
			return nil, "", err
		}
		part, err := ParseAIAnswer(answer)
		if err != nil {
			return nil, "", fmt.Errorf("part %d: %v", i+1, err)
		}
		all = append(all, part...)
	}
	all = clean(all, source)
	if b, _ := json.Marshal(all); len(b) < 240<<10 {
		_ = h.KVSet(key, all)
	}
	return all, "ai", nil
}
