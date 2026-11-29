package main

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

// Requirements from a regulation's text (PDF, Word …). With the project's
// AI the text is read in parts of about 12 000 characters (whole pages for
// PDFs); without it a heuristic finds numbered clauses with an obligation
// (must, shall, muss, hat … zu …).

// Part is a piece of the document and where it starts.
type Part struct {
	Text string
	Page int // first page (PDF), 0 otherwise
}

const partSize = 12_000

// Parts splits a document into parts for the AI.
func Parts(text string, pages []string) []Part {
	var out []Part
	if len(pages) > 0 {
		var b strings.Builder
		start := 1
		for i, p := range pages {
			if b.Len() > 0 && b.Len()+len(p) > partSize {
				out = append(out, Part{Text: b.String(), Page: start})
				b.Reset()
				start = i + 1
			}
			fmt.Fprintf(&b, "\n[Page %d]\n%s", i+1, p)
		}
		if b.Len() > 0 {
			out = append(out, Part{Text: b.String(), Page: start})
		}
		return out
	}
	paras := strings.Split(text, "\n")
	var b strings.Builder
	for _, p := range paras {
		if b.Len() > 0 && b.Len()+len(p) > partSize {
			out = append(out, Part{Text: b.String()})
			b.Reset()
		}
		b.WriteString(p + "\n")
	}
	if strings.TrimSpace(b.String()) != "" {
		out = append(out, Part{Text: b.String()})
	}
	return out
}

// ParseAIAnswer reads the JSON list the AI answers (code fences allowed).
func ParseAIAnswer(answer string) ([]Requirement, error) {
	s := strings.TrimSpace(answer)
	if i := strings.Index(s, "["); i >= 0 {
		if j := strings.LastIndex(s, "]"); j > i {
			s = s[i : j+1]
		}
	}
	var out []Requirement
	if err := json.Unmarshal([]byte(s), &out); err != nil {
		return nil, fmt.Errorf("the AI's answer is not a JSON list: %v", err)
	}
	return out, nil
}

var (
	clauseRe     = regexp.MustCompile(`^\s*((§|Art\.?|Artikel|Article|Ziffer|Nr\.)\s*\d+[a-z]?(\s*(Abs\.|para\.?)\s*\d+)?|\(\d+[a-z]?\)|\d+(\.\d+){0,5}\.?|[A-Z]{1,6}[-_ ]?\d+(\.\d+)*)\s+(.+)$`)
	obligationRe = regexp.MustCompile(`(?i)\b(muss|müssen|hat\b.*\bzu\b|haben\b.*\bzu\b|ist\b.*\bzu\b|sind\b.*\bzu\b|darf nicht|dürfen nicht|soll|sollen|sollte|shall|must|is required|are required|shall not|must not|should|may not)\b`)
	pageRe       = regexp.MustCompile(`^\[Page (\d+)\]$`)
)

// Heuristic finds requirements without AI: numbered clauses (with the
// lines that follow them) that contain an obligation.
func Heuristic(text string, pages []string, source string) []Requirement {
	type clause struct {
		num, text string
		page      int
	}
	var cs []clause
	var cur *clause
	top := "" // the last § or article
	lines := strings.Split(text, "\n")
	pageOf := make([]int, len(lines))
	if len(pages) > 0 {
		lines = nil
		pageOf = nil
		for i, p := range pages {
			for _, l := range strings.Split(p, "\n") {
				lines = append(lines, l)
				pageOf = append(pageOf, i+1)
			}
		}
	}
	for i, l := range lines {
		l = strings.TrimSpace(l)
		if l == "" || pageRe.MatchString(l) {
			continue
		}
		if m := clauseRe.FindStringSubmatch(l); m != nil && len([]rune(m[len(m)-1])) > 2 {
			num := strings.TrimSpace(m[1])
			// Paragraphs (1), (2) belong to the § or article above them.
			if strings.HasPrefix(num, "(") {
				num = strings.TrimSpace(top + " " + num)
			} else if m[2] != "" {
				top = num
			}
			cs = append(cs, clause{num: num, text: m[len(m)-1], page: pageOf[i]})
			cur = &cs[len(cs)-1]
			continue
		}
		if cur != nil && len(cur.text) < 3000 {
			cur.text += " " + l
		}
	}
	var out []Requirement
	for _, c := range cs {
		t := strings.Join(strings.Fields(c.text), " ")
		if !obligationRe.MatchString(t) {
			continue
		}
		r := Requirement{Number: c.num, Text: t, Source: source, Level: levelOf(t)}
		if c.page > 0 {
			r.Location = fmt.Sprintf("%s, p. %d", c.num, c.page)
		} else {
			r.Location = c.num
		}
		out = append(out, r)
	}
	return clean(out, source)
}

var (
	mustRe   = regexp.MustCompile(`(?i)\b(muss|müssen|shall|must|darf nicht|dürfen nicht|is required|are required)\b|\b(hat|haben|ist|sind)\b.*\bzu\b`)
	shouldRe = regexp.MustCompile(`(?i)\b(soll|sollen|sollte|should)\b`)
)

func levelOf(t string) string {
	switch {
	case mustRe.MatchString(t):
		return "must"
	case shouldRe.MatchString(t):
		return "should"
	}
	return "may"
}
