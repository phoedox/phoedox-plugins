package main

import (
	"archive/zip"
	"bytes"
	"encoding/csv"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Tables of requirements: CSV (comma, semicolon or tab) and Excel (.xlsx).
// The first row with several filled cells is the header; columns are
// recognised by their names in English and German, or given explicitly.

// Table is a header and rows of cells.
type Table struct {
	Header []string
	Rows   [][]string
}

// ReadTable reads CSV or XLSX (by content); sheet picks an Excel sheet by
// name (empty: the first).
func ReadTable(data []byte, sheet string) (Table, error) {
	if bytes.HasPrefix(data, []byte("PK\x03\x04")) {
		rows, err := readXLSX(data, sheet)
		if err != nil {
			return Table{}, err
		}
		return toTable(rows)
	}
	if !utf8.Valid(data) {
		// Excel's "CSV" in Windows-1252: read as Latin-1.
		r := make([]rune, len(data))
		for i, b := range data {
			r[i] = rune(b)
		}
		data = []byte(string(r))
	}
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	first := string(data)
	if i := strings.IndexByte(first, '\n'); i >= 0 {
		first = first[:i]
	}
	sep := ','
	for _, c := range []rune{';', '\t'} {
		if strings.Count(first, string(c)) > strings.Count(first, string(sep)) {
			sep = c
		}
	}
	r := csv.NewReader(bytes.NewReader(data))
	r.Comma, r.FieldsPerRecord, r.LazyQuotes = sep, -1, true
	rows, err := r.ReadAll()
	if err != nil {
		return Table{}, fmt.Errorf("the CSV cannot be read: %v", err)
	}
	return toTable(rows)
}

func toTable(rows [][]string) (Table, error) {
	filled := func(r []string) int {
		n := 0
		for _, c := range r {
			if strings.TrimSpace(c) != "" {
				n++
			}
		}
		return n
	}
	for i, r := range rows {
		if filled(r) >= 2 {
			t := Table{Header: trimAll(r)}
			for _, row := range rows[i+1:] {
				if filled(row) > 0 {
					t.Rows = append(t.Rows, trimAll(row))
				}
			}
			return t, nil
		}
	}
	return Table{}, errors.New("the table has no header row (a row with at least two column names)")
}

func trimAll(r []string) []string {
	out := make([]string, len(r))
	for i, c := range r {
		out[i] = strings.TrimSpace(c)
	}
	return out
}

// Fields of a requirement a column can hold.
var fieldNames = map[string][]string{
	"number":   {"id", "nr", "nr.", "no", "no.", "number", "nummer", "req-id", "req id", "requirement id", "anforderungs-id", "anforderungsnummer", "kennung", "ref", "referenz", "reference", "key", "schlüssel"},
	"title":    {"title", "titel", "name", "kurztitel", "short title", "summary", "bezeichnung", "überschrift", "heading", "thema", "subject"},
	"text":     {"text", "description", "beschreibung", "anforderung", "requirement", "anforderungstext", "requirement text", "inhalt", "details", "wortlaut", "content", "statement"},
	"source":   {"source", "quelle", "vorschrift", "regulation", "norm", "standard", "gesetz", "law", "document", "dokument", "regelwerk"},
	"location": {"section", "kapitel", "abschnitt", "paragraph", "paragraf", "§", "fundstelle", "location", "page", "seite", "clause", "artikel", "article", "ziffer"},
	"level":    {"level", "priority", "priorität", "prioritaet", "verbindlichkeit", "obligation", "muss/soll", "must/should", "moscow", "relevanz", "einstufung"},
	"category": {"category", "kategorie", "bereich", "domain", "group", "gruppe", "area", "themenbereich", "typ", "type", "art"},
	"status":   {"status", "state", "zustand"},
}

// Columns maps fields to column indexes.
type Columns map[string]int

// DetectColumns finds the columns by header names; explicit maps a field
// to a column name or letter (A, B …) and wins.
func DetectColumns(header []string, explicit map[string]string) (Columns, error) {
	cols := Columns{}
	norm := func(s string) string { return strings.ToLower(strings.Trim(strings.TrimSpace(s), ":*")) }
	for i, h := range header {
		n := norm(h)
		for field, names := range fieldNames {
			if _, done := cols[field]; done {
				continue
			}
			for _, name := range names {
				if n == name {
					cols[field] = i
				}
			}
		}
	}
	for field, want := range explicit {
		if _, ok := fieldNames[field]; !ok {
			return nil, fmt.Errorf("columns: unknown field %q (number, title, text, source, location, level, category, status)", field)
		}
		idx := -1
		for i, h := range header {
			if norm(h) == norm(want) {
				idx = i
			}
		}
		if idx < 0 {
			if l := strings.ToUpper(strings.TrimSpace(want)); len(l) == 1 && l[0] >= 'A' && l[0] <= 'Z' {
				idx = int(l[0] - 'A')
			}
		}
		if idx < 0 || idx >= len(header) {
			return nil, fmt.Errorf("columns: %s → %q is not a column of the table (%s)", field, want, strings.Join(header, ", "))
		}
		cols[field] = idx
	}
	if _, ok := cols["text"]; !ok {
		if _, ok := cols["title"]; !ok {
			return nil, fmt.Errorf("no column for the requirement's text or title among %s; name one with columns, e.g. {\"text\": \"C\"}", strings.Join(header, ", "))
		}
	}
	return cols, nil
}

func (c Columns) get(row []string, field string) string {
	i, ok := c[field]
	if !ok || i >= len(row) {
		return ""
	}
	return row[i]
}

// --- XLSX ---

type xlsxSheet struct {
	Rows []struct {
		Cells []struct {
			Ref  string `xml:"r,attr"`
			Type string `xml:"t,attr"`
			V    string `xml:"v"`
			IS   struct {
				T  string `xml:"t"`
				Rs []struct {
					T string `xml:"t"`
				} `xml:"r"`
			} `xml:"is"`
		} `xml:"c"`
	} `xml:"sheetData>row"`
}

func readXLSX(data []byte, want string) ([][]string, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, errors.New("the file is neither CSV nor an Excel workbook (.xlsx)")
	}
	files := map[string]*zip.File{}
	for _, f := range zr.File {
		files[f.Name] = f
	}
	read := func(name string, v any) error {
		f, ok := files[name]
		if !ok {
			return fmt.Errorf("%s missing", name)
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		defer rc.Close()
		return xml.NewDecoder(io.LimitReader(rc, 64<<20)).Decode(v)
	}
	var shared struct {
		SI []struct {
			T  string `xml:"t"`
			Rs []struct {
				T string `xml:"t"`
			} `xml:"r"`
		} `xml:"si"`
	}
	_ = read("xl/sharedStrings.xml", &shared)
	strs := make([]string, len(shared.SI))
	for i, si := range shared.SI {
		s := si.T
		for _, r := range si.Rs {
			s += r.T
		}
		strs[i] = s
	}
	// Sheet by name: workbook.xml names, rels map to files.
	var wb struct {
		Sheets []struct {
			Name string `xml:"name,attr"`
			RID  string `xml:"http://schemas.openxmlformats.org/officeDocument/2006/relationships id,attr"`
		} `xml:"sheets>sheet"`
	}
	var rels struct {
		Rels []struct {
			ID     string `xml:"Id,attr"`
			Target string `xml:"Target,attr"`
		} `xml:"Relationship"`
	}
	path := "xl/worksheets/sheet1.xml"
	if read("xl/workbook.xml", &wb) == nil && read("xl/_rels/workbook.xml.rels", &rels) == nil && len(wb.Sheets) > 0 {
		pick := wb.Sheets[0]
		if want != "" {
			found := false
			for _, s := range wb.Sheets {
				if strings.EqualFold(s.Name, want) {
					pick, found = s, true
				}
			}
			if !found {
				names := []string{}
				for _, s := range wb.Sheets {
					names = append(names, s.Name)
				}
				return nil, fmt.Errorf("no sheet %q (sheets: %s)", want, strings.Join(names, ", "))
			}
		}
		for _, r := range rels.Rels {
			if r.ID == pick.RID {
				path = "xl/" + strings.TrimPrefix(strings.TrimPrefix(r.Target, "/xl/"), "/")
				if strings.HasPrefix(r.Target, "/") {
					path = strings.TrimPrefix(r.Target, "/")
				}
			}
		}
	}
	var sh xlsxSheet
	if err := read(path, &sh); err != nil {
		return nil, fmt.Errorf("the workbook cannot be read: %v", err)
	}
	var rows [][]string
	for _, r := range sh.Rows {
		var row []string
		for i, c := range r.Cells {
			col := i
			if c.Ref != "" {
				col = colIndex(c.Ref)
			}
			for len(row) < col {
				row = append(row, "")
			}
			v := c.V
			switch c.Type {
			case "s":
				if n, err := strconv.Atoi(c.V); err == nil && n >= 0 && n < len(strs) {
					v = strs[n]
				}
			case "inlineStr":
				v = c.IS.T
				for _, x := range c.IS.Rs {
					v += x.T
				}
			}
			if len(row) == col {
				row = append(row, v)
			} else {
				row[col] = v
			}
		}
		rows = append(rows, row)
	}
	return rows, nil
}

// colIndex turns a cell reference like C12 into its column (2).
func colIndex(ref string) int {
	n := 0
	for _, c := range ref {
		if c < 'A' || c > 'Z' {
			break
		}
		n = n*26 + int(c-'A'+1)
	}
	return n - 1
}
