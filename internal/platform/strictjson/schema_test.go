// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package strictjson_test

import (
	"errors"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"go.tbhb.dev/afakt/internal/platform/strictjson"
)

func TestDecodeSchema(t *testing.T) {
	t.Parallel()

	files := fstest.MapFS{
		"message.json": {
			Data: []byte(`{
				"$id": "https://example.invalid/message.json",
				"$defs": {"Message": {"type": "object", "required": ["value"]}}
			}`),
			Mode:    0,
			ModTime: time.Time{},
			Sys:     nil,
		},
	}

	checker, err := strictjson.New(files, strictjson.Limits{Bytes: 1024, Depth: 64})
	if err != nil {
		t.Fatal(err)
	}

	type message struct {
		Value any `json:"value"`
	}

	for depth, want := range map[int]error{64: nil, 65: strictjson.ErrMalformed} {
		data := `{"value":` + strings.Repeat("[", depth-1) + strings.Repeat("]", depth-1) + "}"

		_, err = strictjson.Decode[message](checker, "Message", []byte(data))
		if !errors.Is(err, want) {
			t.Errorf("depth %d: %v, want %v", depth, err, want)
		}
	}

	for _, data := range []string{`{}`, `{"value":1,"extra":true}`} {
		_, err = strictjson.Decode[message](checker, "Message", []byte(data))
		if !errors.Is(err, strictjson.ErrInvalid) {
			t.Errorf("Decode(%s): %v, want %v", data, err, strictjson.ErrInvalid)
		}
	}

	// An unknown definition takes precedence over invalid JSON.
	_, err = strictjson.Decode[message](checker, "Nobody", []byte("{"))
	if !errors.Is(err, strictjson.ErrDefinition) {
		t.Errorf("Decode with unknown definition: %v, want %v", err, strictjson.ErrDefinition)
	}
}
