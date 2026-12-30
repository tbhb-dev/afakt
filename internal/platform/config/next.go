// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package config

import (
	"errors"
	"fmt"
	"reflect"
	"strings"

	"github.com/pelletier/go-toml/v2"

	"go.tbhb.dev/afakt/internal/platform/osdrivers/folders"
)

const nextConfigEnv = "AFAKT_NEXT_CONFIG"

var (
	errConfigTarget = errors.New("config target must be a non-nil pointer to a struct")
	errInvalidTOML  = errors.New("invalid TOML")
	errEncodeTOML   = errors.New("could not encode TOML")
	errUnknownKey   = errors.New("unknown key")
	errConfigValue  = errors.New("invalid configuration value")
)

var _ error = (*toml.StrictMissingError)(nil)

// LoadNext overlays the afakt-next host files on a struct initialized with the
// caller's defaults. A nonempty AFAKT_NEXT_CONFIG selects one required file.
// otherTables lists top-level tables owned by other programs in the family.
// The caller discards dst on error and applies its environment and flags on success.
func (l Loader) LoadNext(dst any, lookup folders.Lookup, otherTables ...string) error {
	target := reflect.ValueOf(dst)
	if target.Kind() != reflect.Pointer || target.IsNil() ||
		target.Elem().Kind() != reflect.Struct {
		return errConfigTarget
	}

	load := func(path, source string, optional bool) error {
		return read(path, source, optional, func(data []byte) error {
			return decodeNext(data, dst, source, otherTables)
		})
	}

	if path, _ := lookup(nextConfigEnv); path != "" {
		return load(path, nextConfigEnv, false)
	}

	return l.host(lookup, "afakt-next", func(path string) error {
		return load(path, path, true)
	})
}

func decodeNext(data []byte, dst any, source string, otherTables []string) error {
	var document map[string]any

	err := toml.Unmarshal(data, &document)
	if err != nil {
		if invalid, ok := errors.AsType[*toml.DecodeError](err); ok {
			line, column := invalid.Position()

			return fmt.Errorf(
				"config file (%s): %w at line %d, column %d",
				source,
				errInvalidTOML,
				line,
				column,
			)
		}

		return fmt.Errorf("config file (%s): %w", source, errInvalidTOML)
	}

	for _, name := range otherTables {
		if _, table := document[name].(map[string]any); table {
			delete(document, name)
		}
	}

	// Write maps as tables so an inline table also overlays its keys in place.
	data, err = toml.Marshal(document)
	if err != nil {
		return fmt.Errorf("config file (%s): %w", source, errEncodeTOML)
	}

	err = strictDecoder(data).Decode(dst)
	if err != nil {
		if unknown, ok := errors.AsType[*toml.StrictMissingError](err); ok {
			return fmt.Errorf(
				"config file (%s): %w %q",
				source,
				errUnknownKey,
				strings.Join(unknown.Errors[0].Key(), "."),
			)
		}

		// Decoder errors can include values from the file.
		return fmt.Errorf("config file (%s): %w", source, errConfigValue)
	}

	return nil
}
