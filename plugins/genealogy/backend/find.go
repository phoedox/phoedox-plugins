package main

import (
	"strings"
	"unicode"
)

// Found is a relative found by genealogy.find.
type Found struct {
	Slug  string `json:"slug"`
	Name  string `json:"name"`
	Born  string `json:"born,omitempty"`
	Life  string `json:"life,omitempty"`
	Place string `json:"place,omitempty"`
}

// foldSearch folds text for searching: lower case, umlauts and their
// spellings (ä, ae) to the plain letter, only letters, digits and spaces.
func foldSearch(s string) string {
	s = strings.ToLower(s)
	s = strings.NewReplacer("ä", "a", "ö", "o", "ü", "u", "ß", "ss", "ae", "a", "oe", "o", "ue", "u").Replace(s)
	var b strings.Builder
	for _, r := range s {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			if r > unicode.MaxASCII {
				// é → e and similar: drop the accent by the base of common letters.
				if base, ok := accents[r]; ok {
					r = base
				}
			}
			b.WriteRune(r)
		default:
			b.WriteByte(' ')
		}
	}
	return b.String()
}

var accents = map[rune]rune{'é': 'e', 'è': 'e', 'ê': 'e', 'ë': 'e', 'á': 'a', 'à': 'a', 'â': 'a', 'å': 'a', 'ó': 'o', 'ò': 'o', 'ô': 'o', 'ú': 'u', 'ù': 'u', 'û': 'u', 'í': 'i', 'ì': 'i', 'î': 'i', 'ï': 'i', 'č': 'c', 'ç': 'c', 'š': 's', 'ž': 'z', 'ř': 'r', 'ñ': 'n', 'ł': 'l', 'ý': 'y'}

// FindPeople finds relatives whose names, birth name, years or places
// contain every word of the query; at most limit (default 30), oldest first.
func FindPeople(f *Family, query string, limit int, lang string) []Found {
	if limit < 1 || limit > 100 {
		limit = 30
	}
	words := strings.Fields(foldSearch(query))
	out := []Found{}
	if len(words) == 0 {
		return out
	}
	for _, p := range f.People {
		b := box(p, open(), lang)
		hay := foldSearch(strings.Join([]string{p.Name, p.Given(), p.Surname(), attr(p.Entity, "birth_name"), strings.Join(p.AllSurnames(), " "), attr(p.Entity, "call_name"), p.Life(), b.Place, p.Slug}, " "))
		ok := true
		for _, w := range words {
			if !strings.Contains(hay, w) {
				ok = false
				break
			}
		}
		if !ok {
			continue
		}
		out = append(out, Found{Slug: p.Slug, Name: b.Name, Born: b.Born, Life: b.Life, Place: b.Place})
		if len(out) == limit {
			break
		}
	}
	return out
}
