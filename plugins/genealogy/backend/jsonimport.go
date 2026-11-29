package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
)

// ParseFamilyJSON reads a family tree file in the add_family format: an
// object with people, parents, partners, siblings and sources, or just an
// array of people. The file name is only used in error messages.
func ParseFamilyJSON(content, filename string) (AddInput, error) {
	var in AddInput
	data := bytes.TrimSpace([]byte(strings.TrimPrefix(content, "\uFEFF")))
	if len(data) == 0 {
		return in, fmt.Errorf("%s is empty", nameOr(filename))
	}
	var err error
	if data[0] == '[' {
		err = json.Unmarshal(data, &in.People)
	} else {
		err = json.Unmarshal(data, &in)
	}
	if err != nil {
		return in, fmt.Errorf("%s is not a family tree in the add_family format: %v", nameOr(filename), err)
	}
	if len(in.People) == 0 && len(in.Parents) == 0 && len(in.Partners) == 0 && len(in.Siblings) == 0 {
		return in, fmt.Errorf("%s has no people, parents, partners or siblings", nameOr(filename))
	}
	return in, nil
}

func nameOr(filename string) string {
	if filename == "" {
		return "the file"
	}
	return filename
}
