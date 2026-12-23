// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package wirecheck_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/support/wire"
	"go.tbhb.dev/afakt/internal/support/wirecheck"
)

func checker(t *testing.T) *wirecheck.Checker {
	t.Helper()

	loaded, err := wirecheck.New(guestv1.Schemas)
	if err != nil {
		t.Fatal(err)
	}

	return loaded
}

// TestGolden checks each file of testdata/golden against the definition that its
// folder names. The file's name starts with what Decode makes of it.
func TestGolden(t *testing.T) {
	t.Parallel()

	wants := map[string]error{
		"good":      nil,
		"invalid":   wire.ErrInvalid,
		"duplicate": wire.ErrDuplicate,
		"malformed": wire.ErrMalformed,
	}
	decoders := map[string]func(*wirecheck.Checker, []byte) error{
		"HelloParams": decoder[guestv1.HelloParams]("HelloParams"),
		"HelloResult": decoder[guestv1.HelloResult]("HelloResult"),
	}
	loaded := checker(t)

	files, err := filepath.Glob("testdata/golden/*/*.json")
	if err != nil || len(files) == 0 {
		t.Fatalf("no golden messages: %v", err)
	}

	for _, file := range files {
		definition := filepath.Base(filepath.Dir(file))
		kind, _, _ := strings.Cut(filepath.Base(file), "_")
		want, known := wants[kind]
		decode := decoders[definition]

		if !known || decode == nil {
			t.Fatalf("%s: unknown kind or definition", file)
		}

		data, err := os.ReadFile(filepath.Clean(file))
		if err != nil {
			t.Fatal(err)
		}

		err = decode(loaded, data)
		if !errors.Is(err, want) {
			t.Errorf("%s: %v, want %v", file, err, want)
		}
	}
}

func decoder[T any](definition string) func(*wirecheck.Checker, []byte) error {
	return func(loaded *wirecheck.Checker, data []byte) error {
		_, err := wirecheck.Decode[T](loaded, definition, data)

		return err
	}
}

func TestDecodeRefusesAnUnknownDefinition(t *testing.T) {
	t.Parallel()

	_, err := wirecheck.Decode[guestv1.HelloParams](checker(t), "Nothing", []byte(`{}`))
	if !errors.Is(err, wirecheck.ErrDefinition) {
		t.Fatalf("Decode = %v", err)
	}
}
