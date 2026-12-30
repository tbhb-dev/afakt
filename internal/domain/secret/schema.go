// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package secret

import (
	"encoding/json/v2"
	"errors"
	"maps"
	"slices"
	"unicode/utf8"
)

var errSchema = errors.New("unreadable schema of a secret type")

// Schema says which fields the data of a secret type has.
type Schema struct {
	required   []string
	properties map[string]property
}

type property struct {
	MinLength int `json:"minLength"`
	MaxLength int `json:"maxLength"`
}

// ParseSchema reads the schema file of a type, whose fields are all text. The files are a
// part of the program, and a test holds each one to the keywords that Check applies.
func ParseSchema(file []byte) (Schema, error) {
	var document struct {
		Defs map[string]struct {
			Required   []string            `json:"required"`
			Properties map[string]property `json:"properties"`
		} `json:"$defs"`
	}

	err := json.Unmarshal(file, &document)
	if err != nil || len(document.Defs) != 1 {
		return Schema{}, errSchema
	}

	var schema Schema

	for _, definition := range document.Defs {
		schema = Schema{definition.Required, definition.Properties}
	}

	return schema, nil
}

// Check returns nil if the data fits the schema. Otherwise, its [*Error] names one field and
// the rule that it breaks, and holds nothing else of the data.
func (s Schema) Check(data Data) error {
	fields := data.fields()

	for name := range fields {
		if _, known := s.properties[name]; !known {
			return dataError("data", "UnknownField")
		}
	}

	for _, name := range slices.Sorted(maps.Keys(s.properties)) {
		value, found := fields[name]
		if !found {
			if slices.Contains(s.required, name) {
				return dataError(name, "Required")
			}

			continue
		}

		text, isText := value.(string)

		switch rule := s.properties[name]; {
		case !isText:
			return dataError(name, "NotString")
		case utf8.RuneCountInString(text) < rule.MinLength:
			return dataError(name, "TooShort")
		case utf8.RuneCountInString(text) > rule.MaxLength:
			return dataError(name, "TooLong")
		}
	}

	return nil
}
