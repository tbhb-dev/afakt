// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package controlwire

import (
	"errors"
	"testing"
)

// check decodes each message, and runs the rule on it.
func check[T any](t *testing.T, rule func(T) error, messages map[string]error) {
	t.Helper()

	for message, want := range messages {
		var params T

		err := decodeInto(&params, []byte(message))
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
		`{"signal":"TERM"}`:                                  ErrInvalid,
		`{"signal":"TERM","container":"main","task_id":"a"}`: ErrInvalid,
	})
}

func TestTasks(t *testing.T) {
	t.Parallel()

	check(t, CheckExec, map[string]error{
		`{"command":{"args":["ls"]}}`:                                    nil,
		`{"command":{"args":["\u0000"]}}`:                                ErrInvalid,
		`{"command":{"args":["ls"],"dir":"/\u0000"}}`:                    ErrInvalid,
		`{"command":{"args":["ls"]},"tunnel":{"id":"a","input_id":"a"}}`: ErrInvalid,
	})
	check(t, CheckAttach, map[string]error{
		`{"tunnel":{"id":"a","input_id":"b"}}`: nil,
		`{"tunnel":{"id":"a","input_id":"a"}}`: ErrInvalid,
	})
}

func TestExecStatus(t *testing.T) {
	t.Parallel()

	check(t, CheckExecStatus, map[string]error{
		`{"type":"truncated","missed_bytes":1}`:          nil,
		`{"type":"exit","code":0}`:                       nil,
		`{"type":"exit","lost":true}`:                    nil,
		`{"type":"truncated"}`:                           ErrInvalid,
		`{"type":"truncated","missed_bytes":1,"code":0}`: ErrInvalid,
		`{"type":"exit","code":0,"missed_bytes":1}`:      ErrInvalid,
		`{"type":"exit"}`:                                ErrInvalid,
		`{"type":"exit","code":0,"lost":true}`:           ErrInvalid,
	})
}
