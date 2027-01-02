// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package controlwire_test

import (
	"encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/controlwire"
	"go.tbhb.dev/afakt/internal/platform/strictjson"
)

var errChanged = errors.New("the generated type changed the message")

func checker(t *testing.T) *strictjson.Checker {
	t.Helper()

	loaded, err := controlwire.NewChecker()
	if err != nil {
		panic(err) // nilaway doesn't see that t.Fatal ends the test
	}

	return loaded
}

// Safety: a message of the other end never gets more than the limit.
func TestLimit(t *testing.T) {
	t.Parallel()

	loaded := checker(t)

	for size, want := range map[int]error{
		controlwire.MaxMessage: nil, controlwire.MaxMessage + 1: strictjson.ErrMalformed,
	} {
		message := "{}" + strings.Repeat(" ", size-len("{}"))

		_, err := strictjson.Decode[guestv1.HealthParams](
			loaded, "HealthParams", []byte(message),
		)
		if !errors.Is(err, want) {
			t.Errorf("%d bytes: %v, want %v", size, err, want)
		}
	}
}

// TestGolden checks each file of testdata/golden against the definition that its
// folder names. The file's name starts with what Decode makes of it. A good one
// also comes back unchanged from its generated type.
func TestGolden(t *testing.T) {
	t.Parallel()

	wants := map[string]error{
		"good":      nil,
		"invalid":   strictjson.ErrInvalid,
		"duplicate": strictjson.ErrDuplicate,
		"malformed": strictjson.ErrMalformed,
	}
	decoders := golden()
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

func TestDepthLimit(t *testing.T) {
	t.Parallel()

	loaded := checker(t)

	for depth, want := range map[int]error{32: strictjson.ErrInvalid, 33: strictjson.ErrMalformed} {
		message := `{"extra":` + strings.Repeat("[", depth-1) + strings.Repeat("]", depth-1) + "}"

		_, err := strictjson.Decode[guestv1.HealthParams](loaded, "HealthParams", []byte(message))
		if !errors.Is(err, want) {
			t.Errorf("depth %d: %v, want %v", depth, err, want)
		}
	}
}

// golden has a decoder for each definition with golden messages.
func golden() map[string]func(*strictjson.Checker, []byte) error {
	return map[string]func(*strictjson.Checker, []byte) error{
		"HelloParams":    decoder[guestv1.HelloParams]("HelloParams"),
		"HealthParams":   decoder[guestv1.HealthParams]("HealthParams"),
		"HealthResult":   decoder[guestv1.HealthResult]("HealthResult"),
		"SignalParams":   decoder[guestv1.SignalParams]("SignalParams"),
		"SignalResult":   decoder[guestv1.SignalResult]("SignalResult"),
		"ExecParams":     decoder[guestv1.ExecParams]("ExecParams"),
		"ExecResult":     decoder[guestv1.ExecResult]("ExecResult"),
		"AttachParams":   decoder[guestv1.AttachParams]("AttachParams"),
		"AttachResult":   decoder[guestv1.AttachResult]("AttachResult"),
		"ExecStatus":     decoder[guestv1.ExecStatus]("ExecStatus"),
		"Request":        decoder[guestv1.Request]("Request"),
		"ResultResponse": decoder[guestv1.ResultResponse]("ResultResponse"),
		"ErrorResponse":  decoder[guestv1.ErrorResponse]("ErrorResponse"),
	}
}

func decoder[T any](definition string) func(*strictjson.Checker, []byte) error {
	return func(loaded *strictjson.Checker, data []byte) error {
		value, err := strictjson.Decode[T](loaded, definition, data)
		if err != nil {
			return err
		}

		written, err := json.Marshal(value)
		if err != nil {
			return fmt.Errorf("write %s: %w", definition, err)
		}

		var before, after any

		err = errors.Join(json.Unmarshal(data, &before), json.Unmarshal(written, &after))
		if err == nil && !reflect.DeepEqual(before, after) {
			err = fmt.Errorf("%w: %s became %s", errChanged, data, written)
		}

		return err
	}
}
