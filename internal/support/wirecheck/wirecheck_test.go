// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package wirecheck_test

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
	"go.tbhb.dev/afakt/internal/support/wire"
	"go.tbhb.dev/afakt/internal/support/wirecheck"
)

var errChanged = errors.New("the generated type changed the message")

func checker(t *testing.T) *wirecheck.Checker {
	t.Helper()

	loaded, err := wirecheck.New(guestv1.Schemas)
	if err != nil {
		panic(err) // nilaway doesn't see that t.Fatal ends the test
	}

	return loaded
}

// Safety: a guest's message never gets more than its own limit, and a checker with
// another limit changes nothing for the first one.
func TestLimit(t *testing.T) {
	t.Parallel()

	guest := checker(t)
	wide := guest.Within(2 * wire.MaxMessage)

	for _, test := range []struct {
		checker *wirecheck.Checker
		size    int
		want    error
	}{
		{guest, wire.MaxMessage, nil},
		{guest, wire.MaxMessage + 1, wire.ErrMalformed},
		{wide, 2 * wire.MaxMessage, nil},
		{wide, 2*wire.MaxMessage + 1, wire.ErrMalformed},
	} {
		message := "{}" + strings.Repeat(" ", test.size-len("{}"))

		_, err := wirecheck.Decode[guestv1.HealthParams](
			test.checker,
			"HealthParams",
			[]byte(message),
		)
		if !errors.Is(err, test.want) {
			t.Errorf("%d bytes: %v, want %v", test.size, err, test.want)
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
		"invalid":   wire.ErrInvalid,
		"duplicate": wire.ErrDuplicate,
		"malformed": wire.ErrMalformed,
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

// A name that no schema has is an error of its own, also for data that isn't JSON.
func TestUnknownDefinition(t *testing.T) {
	t.Parallel()

	_, err := wirecheck.Decode[guestv1.HelloParams](checker(t), "Nobody", []byte("{"))
	if !errors.Is(err, wirecheck.ErrDefinition) {
		t.Errorf("got %v, want %v", err, wirecheck.ErrDefinition)
	}
}

// golden has a decoder for each definition with golden messages.
func golden() map[string]func(*wirecheck.Checker, []byte) error {
	return map[string]func(*wirecheck.Checker, []byte) error{
		"HelloParams":           decoder[guestv1.HelloParams]("HelloParams"),
		"HelloResult":           decoder[guestv1.HelloResult]("HelloResult"),
		"HealthParams":          decoder[guestv1.HealthParams]("HealthParams"),
		"HealthResult":          decoder[guestv1.HealthResult]("HealthResult"),
		"SyncClockParams":       decoder[guestv1.SyncClockParams]("SyncClockParams"),
		"SyncClockResult":       decoder[guestv1.SyncClockResult]("SyncClockResult"),
		"ShutdownParams":        decoder[guestv1.ShutdownParams]("ShutdownParams"),
		"ShutdownResult":        decoder[guestv1.ShutdownResult]("ShutdownResult"),
		"SignalParams":          decoder[guestv1.SignalParams]("SignalParams"),
		"SignalResult":          decoder[guestv1.SignalResult]("SignalResult"),
		"CancelRequestParams":   decoder[guestv1.CancelRequestParams]("CancelRequestParams"),
		"ContainerCreateParams": decoder[guestv1.ContainerCreateParams]("ContainerCreateParams"),
		"ContainerCreateResult": decoder[guestv1.ContainerCreateResult]("ContainerCreateResult"),
		"ContainerStartParams":  decoder[guestv1.ContainerStartParams]("ContainerStartParams"),
		"ContainerStartResult":  decoder[guestv1.ContainerStartResult]("ContainerStartResult"),
		"ContainerExitedParams": decoder[guestv1.ContainerExitedParams]("ContainerExitedParams"),
		"ExecParams":            decoder[guestv1.ExecParams]("ExecParams"),
		"ExecResult":            decoder[guestv1.ExecResult]("ExecResult"),
		"AttachParams":          decoder[guestv1.AttachParams]("AttachParams"),
		"AttachResult":          decoder[guestv1.AttachResult]("AttachResult"),
		"ExecStatus":            decoder[guestv1.ExecStatus]("ExecStatus"),
		"TtySize":               decoder[guestv1.TtySize]("TtySize"),
		"Request":               decoder[guestv1.Request]("Request"),
		"Notification":          decoder[guestv1.Notification]("Notification"),
		"ResultResponse":        decoder[guestv1.ResultResponse]("ResultResponse"),
		"ErrorResponse":         decoder[guestv1.ErrorResponse]("ErrorResponse"),
		"WorkspaceCheckoutParams": decoder[guestv1.WorkspaceCheckoutParams](
			"WorkspaceCheckoutParams",
		),
		"WorkspaceCheckoutResult": decoder[guestv1.WorkspaceCheckoutResult](
			"WorkspaceCheckoutResult",
		),
		"WorkspaceDiffParams": decoder[guestv1.WorkspaceDiffParams]("WorkspaceDiffParams"),
		"WorkspaceDiffResult": decoder[guestv1.WorkspaceDiffResult]("WorkspaceDiffResult"),
		"TransferStatus":      decoder[guestv1.TransferStatus]("TransferStatus"),
	}
}

func decoder[T any](definition string) func(*wirecheck.Checker, []byte) error {
	return func(loaded *wirecheck.Checker, data []byte) error {
		value, err := wirecheck.Decode[T](loaded, definition, data)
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
