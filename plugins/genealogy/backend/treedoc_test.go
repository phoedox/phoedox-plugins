package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestTreeDoc(t *testing.T) {
	f, focus := bigFamily(3)
	ok := ValidateTreeDoc(f, json.RawMessage(`{"root":"@`+focus+`","side":"mütterlicherseits","open":["@`+focus+` siblings"],"title":" Our family "}`))
	if len(ok.Problems) != 0 || !strings.Contains(ok.Text, "@"+focus) {
		t.Fatalf("valid doc: %+v", ok)
	}
	var d TreeDoc
	_ = json.Unmarshal(ok.Content, &d)
	if d.Root != focus || d.View != "family" || d.Generations != 4 || d.Side != "mother" || d.Title != "Our family" {
		t.Fatalf("cleaned: %+v", d)
	}
	if empty := ValidateTreeDoc(f, json.RawMessage(`{}`)); len(empty.Problems) != 0 {
		t.Fatalf("a new document is empty: %+v", empty.Problems)
	}
	for _, bad := range []string{`{"root":"nobody-here"}`, `{"view":"map"}`, `{"generations":12}`, `{"side":"uncle"}`, `{"open":["@anna cousins"]}`, `[1]`} {
		if r := ValidateTreeDoc(f, json.RawMessage(bad)); len(r.Problems) == 0 {
			t.Fatalf("accepted %s", bad)
		}
	}
	ch := Layout(f, d.Spec(), open(), "en")
	checkChart(t, "doc", ch)
}
