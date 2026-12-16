// Package jsonfmt is the one format of the JSON Armada writes, in its files
// and for scripts.
package jsonfmt

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
)

// Marshal returns v as JSON indented by two spaces and ended by a newline,
// with the keys of maps sorted: the same value gives the same text.
func Marshal(v any) ([]byte, error) {
	data, err := json.Marshal(v, json.Deterministic(true), jsontext.WithIndent("  "))
	if err != nil {
		return nil, err
	}
	return append(data, '\n'), nil
}
