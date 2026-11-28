package main

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// Date is a genealogical date: exact, partial (month or year only) or
// approximate ("about 1850", "before 1900", "between 1850 and 1855").
type Date struct {
	Year, Month, Day int
	// Qual is "", "about", "before", "after", "between" or "calculated".
	Qual string
	// To is the second date of "between".
	To *Date
	// Text is what was written when it could not be read.
	Text string
}

func (d Date) Known() bool { return d.Year > 0 }

// Sort is a number for sorting (unknown dates last).
func (d Date) Sort() int {
	if d.Year == 0 {
		return 99999999
	}
	return d.Year*10000 + d.Month*100 + d.Day
}

var months = map[string]int{
	"jan": 1, "januar": 1, "january": 1, "jänner": 1, "feb": 2, "februar": 2, "february": 2, "mar": 3, "mär": 3, "märz": 3, "maerz": 3, "march": 3,
	"apr": 4, "april": 4, "may": 5, "mai": 5, "jun": 6, "juni": 6, "june": 6, "jul": 7, "juli": 7, "july": 7, "aug": 8, "august": 8,
	"sep": 9, "sept": 9, "september": 9, "oct": 10, "okt": 10, "oktober": 10, "october": 10, "nov": 11, "november": 11, "dec": 12, "dez": 12, "dezember": 12, "december": 12,
}

var (
	isoRe    = regexp.MustCompile(`^(\d{3,4})(?:-(\d{1,2})(?:-(\d{1,2}))?)?$`)
	dotRe    = regexp.MustCompile(`^(?:(\d{1,2})\.\s*)?(\d{1,2})\.\s*(\d{3,4})$`)
	monRe    = regexp.MustCompile(`^(?:(\d{1,2})\.?\s+)?([a-zäöü]{3,9})\.?\s+(\d{3,4})$`)
	betRe    = regexp.MustCompile(`^(?:between|bet|zwischen)\s+(.+?)\s+(?:and|und|-|–)\s+(.+)$`)
	rangeRe  = regexp.MustCompile(`^(\d{3,4})\s*[-–/]\s*(\d{3,4})$`)
	prefixes = []struct {
		words []string
		qual  string
	}{
		{[]string{"about", "abt", "abt.", "approx", "approx.", "circa", "ca", "ca.", "c.", "um", "etwa", "~", "est", "est."}, "about"},
		{[]string{"before", "bef", "bef.", "vor", "<"}, "before"},
		{[]string{"after", "aft", "aft.", "nach", ">"}, "after"},
		{[]string{"cal", "cal.", "calculated", "errechnet", "err."}, "calculated"},
	}
)

// ParseDate reads the usual ways to write a date in German and English
// records and in GEDCOM ("12 MAR 1850", "ABT 1850", "BET 1850 AND 1855").
func ParseDate(s string) Date {
	raw := strings.TrimSpace(s)
	t := strings.ToLower(raw)
	if t == "" {
		return Date{}
	}
	if m := betRe.FindStringSubmatch(t); m != nil {
		a, b := ParseDate(m[1]), ParseDate(m[2])
		if a.Known() && b.Known() {
			a.Qual, b.Qual = "between", ""
			a.To = &b
			return a
		}
	}
	if m := rangeRe.FindStringSubmatch(t); m != nil {
		a, _ := strconv.Atoi(m[1])
		b, _ := strconv.Atoi(m[2])
		if b > a {
			return Date{Year: a, Qual: "between", To: &Date{Year: b}}
		}
	}
	qual := ""
	for _, p := range prefixes {
		for _, w := range p.words {
			if strings.HasPrefix(t, w+" ") || (len(w) == 1 && strings.HasPrefix(t, w)) {
				qual, t = p.qual, strings.TrimSpace(strings.TrimPrefix(t, w))
				break
			}
		}
		if qual != "" {
			break
		}
	}
	d := Date{Qual: qual}
	switch {
	case isoRe.MatchString(t):
		m := isoRe.FindStringSubmatch(t)
		d.Year, _ = strconv.Atoi(m[1])
		d.Month, _ = strconv.Atoi(m[2])
		d.Day, _ = strconv.Atoi(m[3])
	case dotRe.MatchString(t):
		m := dotRe.FindStringSubmatch(t)
		d.Day, _ = strconv.Atoi(m[1])
		d.Month, _ = strconv.Atoi(m[2])
		d.Year, _ = strconv.Atoi(m[3])
	case monRe.MatchString(t):
		m := monRe.FindStringSubmatch(t)
		mo, ok := months[m[2]]
		if !ok {
			return Date{Text: raw}
		}
		d.Day, _ = strconv.Atoi(m[1])
		d.Month = mo
		d.Year, _ = strconv.Atoi(m[3])
	default:
		return Date{Text: raw}
	}
	if d.Month > 12 || d.Day > 31 || d.Year < 300 || d.Year > 2200 {
		return Date{Text: raw}
	}
	return d
}

var monthNames = map[string][]string{
	"de": {"Januar", "Februar", "März", "April", "Mai", "Juni", "Juli", "August", "September", "Oktober", "November", "Dezember"},
	"en": {"January", "February", "March", "April", "May", "June", "July", "August", "September", "October", "November", "December"},
}

// Format writes the date for readers ("12. März 1850", "um 1850").
func (d Date) Format(lang string) string {
	if !d.Known() {
		return d.Text
	}
	if lang != "de" {
		lang = "en"
	}
	var s string
	switch {
	case d.Day > 0 && d.Month > 0 && lang == "de":
		s = fmt.Sprintf("%d. %s %d", d.Day, monthNames[lang][d.Month-1], d.Year)
	case d.Day > 0 && d.Month > 0:
		s = fmt.Sprintf("%d %s %d", d.Day, monthNames[lang][d.Month-1], d.Year)
	case d.Month > 0:
		s = fmt.Sprintf("%s %d", monthNames[lang][d.Month-1], d.Year)
	default:
		s = strconv.Itoa(d.Year)
	}
	words := map[string][2]string{"about": {"um", "about"}, "before": {"vor", "before"}, "after": {"nach", "after"}, "calculated": {"errechnet", "calculated"}, "between": {"zwischen", "between"}}
	if w, ok := words[d.Qual]; ok {
		i := 1
		if lang == "de" {
			i = 0
		}
		s = w[i] + " " + s
		if d.Qual == "between" && d.To != nil {
			and := " and "
			if lang == "de" {
				and = " und "
			}
			s += and + d.To.Format(lang)
		}
	}
	return s
}

// Short is the year with a mark for approximate dates ("~1850", "<1900").
func (d Date) Short() string {
	if !d.Known() {
		return ""
	}
	switch d.Qual {
	case "about", "calculated":
		return "~" + strconv.Itoa(d.Year)
	case "before":
		return "<" + strconv.Itoa(d.Year)
	case "after":
		return ">" + strconv.Itoa(d.Year)
	case "between":
		if d.To != nil {
			return fmt.Sprintf("%d–%d", d.Year, d.To.Year)
		}
	}
	return strconv.Itoa(d.Year)
}

var gedMonths = []string{"JAN", "FEB", "MAR", "APR", "MAY", "JUN", "JUL", "AUG", "SEP", "OCT", "NOV", "DEC"}

// GEDCOM writes the date as GEDCOM 5.5.1 ("12 MAR 1850", "ABT 1850").
func (d Date) GEDCOM() string {
	if !d.Known() {
		if d.Text != "" {
			return "(" + d.Text + ")"
		}
		return ""
	}
	s := strconv.Itoa(d.Year)
	if d.Month > 0 {
		s = gedMonths[d.Month-1] + " " + s
		if d.Day > 0 {
			s = strconv.Itoa(d.Day) + " " + s
		}
	}
	switch d.Qual {
	case "about":
		s = "ABT " + s
	case "before":
		s = "BEF " + s
	case "after":
		s = "AFT " + s
	case "calculated":
		s = "CAL " + s
	case "between":
		if d.To != nil {
			s = "BET " + s + " AND " + d.To.GEDCOM()
		}
	}
	return s
}

// ISO writes exact and partial dates as 1850-03-12, 1850-03 or 1850 and
// keeps the qualifier in words ("about 1850"); what is stored in entries.
func (d Date) ISO() string {
	if !d.Known() {
		return d.Text
	}
	s := fmt.Sprintf("%04d", d.Year)
	if d.Month > 0 {
		s += fmt.Sprintf("-%02d", d.Month)
		if d.Day > 0 {
			s += fmt.Sprintf("-%02d", d.Day)
		}
	}
	switch d.Qual {
	case "between":
		if d.To != nil {
			return "between " + s + " and " + d.To.ISO()
		}
	case "":
	default:
		return d.Qual + " " + s
	}
	return s
}
