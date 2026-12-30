// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package secrets

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"maps"
	"slices"
	"unicode/utf8"

	secretsv1 "go.tbhb.dev/afakt/api/secrets/v1"
	"go.tbhb.dev/afakt/internal/domain/secret"
)

// schemaFile is a type's file in api/secrets/v1. A keyword that isn't here fails the
// read, so that no rule of a schema is left out without anybody noticing.
type schemaFile struct {
	Schema string `json:"$schema"`
	ID     string `json:"$id"`
	Title  string `json:"title"`
	Defs   map[string]struct {
		Type, Description    string
		AdditionalProperties bool `json:"additionalProperties"`
		Required             []string
		Properties           map[string]struct {
			Type, Description string
			MaxLength         int `json:"maxLength"`
		}
	} `json:"$defs"`
}

// CheckData checks data against the schema of its type, whose fields are all text. Its
// error for data that doesn't fit is a *secret.Error that names a field and a rule. It
// never has a value, or the name of an unknown field, which could be a pasted token.
func CheckData(kind secret.Type, data secret.Data) error {
	if !slices.Contains(secret.Types(), kind) {
		return ErrUnknownType
	}

	var file schemaFile

	raw, err := secretsv1.Schemas.ReadFile(string(kind) + ".json")
	if err == nil {
		err = json.Unmarshal(raw, &file, json.RejectUnknownMembers(true),
			json.MatchCaseInsensitiveNames(true))
	}

	if err != nil || len(file.Defs) != 1 {
		return fmt.Errorf("read the schema of %s: %w", kind, secret.ErrInvalidData)
	}

	shape := file.Defs[slices.Collect(maps.Keys(file.Defs))[0]]
	fields := data.Fields()

	for name := range fields {
		if _, known := shape.Properties[name]; !known {
			return wrongData("data: UnknownField")
		}
	}

	for _, name := range slices.Sorted(maps.Keys(shape.Properties)) {
		rule := shape.Properties[name]
		value, present := fields[name]

		var text string

		switch {
		case !present:
			if slices.Contains(shape.Required, name) {
				return wrongData(name + ": Required")
			}
		case rule.Type != "string" || value.Kind() != jsontext.KindString ||
			json.Unmarshal(value, &text) != nil:
			return wrongData(name + ": WrongType")
		case utf8.RuneCountInString(text) > rule.MaxLength:
			return wrongData(name + ": TooLong")
		}
	}

	return nil
}

func wrongData(detail string) error {
	return &secret.Error{Code: secret.ValueInvalid, Detail: detail}
}
