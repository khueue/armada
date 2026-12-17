// Package jsonfmt is the one format of the JSON Armada writes, in its files
// and for scripts, and the one way it reads the JSON of other tools.
package jsonfmt

import (
	"encoding/json/jsontext"
	"encoding/json/v2"

	"github.com/khueue/armada/internal/atomicfile"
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

// Write puts v in the file at path as JSON, replacing it in one step: the
// screen may be reading it.
func Write(path string, v any) error {
	data, err := Marshal(v)
	if err != nil {
		return err
	}
	return atomicfile.Write(path, data)
}

// UnmarshalLenient reads JSON that another tool wrote. Armada cannot mend
// that, so text that is not valid Unicode and a name given twice are let
// through: half an emoji in one session's name must not hide every session.
// What is not valid Unicode becomes U+FFFD, and of two values the last
// counts. Armada's own files are read with json.Unmarshal, which is strict.
func UnmarshalLenient(data []byte, v any) error {
	return json.Unmarshal(data, v, jsontext.AllowInvalidUTF8(true), jsontext.AllowDuplicateNames(true))
}
