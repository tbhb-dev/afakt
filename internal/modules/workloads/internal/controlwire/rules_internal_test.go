// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package controlwire

import (
	"encoding/json/v2"
	"errors"
	"testing"

	"go.tbhb.dev/afakt/internal/platform/strictjson"
)

// check decodes each message, and runs the rule on it.
func check[T any](t *testing.T, rule func(T) error, messages map[string]error) {
	t.Helper()

	for message, want := range messages {
		var params T

		err := json.Unmarshal([]byte(message), &params)
		if err != nil {
			t.Fatal(err)
		}

		err = rule(params)
		if !errors.Is(err, want) {
			t.Errorf("%s: %v, want %v", message, err, want)
		}
	}
}

func TestSignal(t *testing.T) {
	t.Parallel()

	check(t, CheckSignal, map[string]error{
		`{"signal":"TERM","container":"main"}`:               nil,
		`{"signal":"TERM","task_id":"a"}`:                    nil,
		`{"signal":"TERM"}`:                                  strictjson.ErrInvalid,
		`{"signal":"TERM","container":"main","task_id":"a"}`: strictjson.ErrInvalid,
	})
}

func TestTasks(t *testing.T) {
	t.Parallel()

	check(t, CheckExec, map[string]error{
		`{"command":{"args":["ls"]}}`:                                    nil,
		`{"command":{"args":["\u0000"]}}`:                                strictjson.ErrInvalid,
		`{"command":{"args":["ls"],"dir":"/\u0000"}}`:                    strictjson.ErrInvalid,
		`{"command":{"args":["ls"]},"tunnel":{"id":"a","input_id":"a"}}`: strictjson.ErrInvalid,
	})
	check(t, CheckAttach, map[string]error{
		`{"tunnel":{"id":"a","input_id":"b"}}`: nil,
		`{"tunnel":{"id":"a","input_id":"a"}}`: strictjson.ErrInvalid,
	})
}

func TestExecStatus(t *testing.T) {
	t.Parallel()

	check(t, CheckExecStatus, map[string]error{
		`{"type":"truncated","missed_bytes":1}`:          nil,
		`{"type":"exit","code":0}`:                       nil,
		`{"type":"exit","lost":true}`:                    nil,
		`{"type":"truncated"}`:                           strictjson.ErrInvalid,
		`{"type":"truncated","missed_bytes":1,"code":0}`: strictjson.ErrInvalid,
		`{"type":"exit","code":0,"missed_bytes":1}`:      strictjson.ErrInvalid,
		`{"type":"exit"}`:                                strictjson.ErrInvalid,
		`{"type":"exit","code":0,"lost":true}`:           strictjson.ErrInvalid,
	})
}
