// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package strictjson

import (
	"encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"
	"net/url"

	"github.com/google/jsonschema-go/jsonschema" //nolint:depguard // Moved from wirecheck; validates guest schemas.
)

// ErrDefinition reports a name that no schema file defines.
var ErrDefinition = errors.New("unknown schema definition")

// Checker holds the definitions of one folder of schemas. It's safe for
// concurrent use.
type Checker struct {
	definitions *jsonschema.Resolved // Has a property for each definition, with its name.
	names       map[string]bool
	limits      Limits
}

// New resolves every definition in the *.json files and sets the limits for
// Decode. A $ref can reach only those files. Definition names must be unique.
func New(files fs.FS, limits Limits) (*Checker, error) {
	paths, err := fs.Glob(files, "*.json")
	if err != nil {
		return nil, fmt.Errorf("list schemas: %w", err)
	}

	documents := map[string]*jsonschema.Schema{}

	for _, path := range paths {
		document, err := read(files, path)
		if err != nil {
			return nil, err
		}

		documents[document.ID] = document
	}

	var options jsonschema.ResolveOptions

	options.Loader = func(address *url.URL) (*jsonschema.Schema, error) {
		document, ok := documents[address.String()]
		if !ok {
			return nil, fmt.Errorf("no schema file is %s: %w", address, fs.ErrNotExist)
		}

		return document.CloneSchemas(), nil
	}

	// One schema for all of them, because resolving each on its own reads every file that it
	// can reach again.
	var all jsonschema.Schema

	all.Properties = map[string]*jsonschema.Schema{}
	names := map[string]bool{}

	for address, document := range documents {
		for name := range document.Defs {
			var definition jsonschema.Schema

			definition.Ref = address + "#/$defs/" + name
			all.Properties[name] = &definition
			names[name] = true
		}
	}

	definitions, err := all.Resolve(&options)
	if err != nil {
		return nil, fmt.Errorf("resolve schemas: %w", err)
	}

	return &Checker{definitions: definitions, names: names, limits: limits}, nil
}

// Decode scans data, checks it against the named definition and decodes it into
// a T, in that order. Its errors for data are ErrMalformed, ErrDuplicate and ErrInvalid.
//
//nolint:ireturn // The caller's own type.
func Decode[T any](checker *Checker, definition string, data []byte) (T, error) {
	var value, zero T

	err := checker.check(definition, data)
	if err != nil {
		return zero, err
	}

	// The typed decode also refuses what the validator rounds, such as 1e-999999999.
	err = decodeInto(&value, data)
	if err != nil {
		return zero, fmt.Errorf("%s: %w", definition, err)
	}

	return value, nil
}

// Validate checks a value that's already decoded, such as a plain text, against the named
// definition.
func (c *Checker) Validate(definition string, value any) error {
	if !c.names[definition] {
		return fmt.Errorf("%w: %s", ErrDefinition, definition)
	}

	err := c.definitions.Validate(map[string]any{definition: value})
	if err != nil {
		// The outer two errors only tell where the definition is in the schema for all, and
		// a long message gets cut at its end.
		for range 2 {
			inner := errors.Unwrap(err)
			if inner != nil {
				err = inner
			}
		}

		return fmt.Errorf("%s: %w", definition, Invalid(err))
	}

	return nil
}

func (c *Checker) check(definition string, data []byte) error {
	// A wrong name is the caller's mistake, whatever the data is.
	if !c.names[definition] {
		return fmt.Errorf("%w: %s", ErrDefinition, definition)
	}

	err := Scan(data, c.limits)
	if err != nil {
		return fmt.Errorf("%s: %w", definition, err)
	}

	var instance any

	err = json.Unmarshal(data, &instance)
	if err != nil {
		return fmt.Errorf("%s: %w", definition, Invalid(err))
	}

	return c.Validate(definition, instance)
}

func read(files fs.FS, name string) (*jsonschema.Schema, error) {
	var document jsonschema.Schema

	data, err := fs.ReadFile(files, name)
	if err == nil {
		err = document.UnmarshalJSON(data)
	}

	if err != nil {
		return nil, fmt.Errorf("read schema %s: %w", name, err)
	}

	return &document, nil
}
