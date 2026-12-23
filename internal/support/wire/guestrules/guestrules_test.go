// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package guestrules_test

import (
	"errors"
	"testing"

	"go.tbhb.dev/afakt/internal/support/wire"
	"go.tbhb.dev/afakt/internal/support/wire/guestrules"
)

// check decodes each message, and runs the rule on it.
func check[T any](t *testing.T, rule func(T) error, messages map[string]error) {
	t.Helper()

	for message, want := range messages {
		params, err := wire.Decode[T]([]byte(message))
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

	check(t, guestrules.Signal, map[string]error{
		`{"signal":"TERM","container":"main"}`:               nil,
		`{"signal":"TERM","task_id":"a"}`:                    nil,
		`{"signal":"TERM"}`:                                  wire.ErrInvalid,
		`{"signal":"TERM","container":"main","task_id":"a"}`: wire.ErrInvalid,
	})
}

func TestContainerCreate(t *testing.T) {
	t.Parallel()

	const (
		held = `{"hold":true,"security":{"exec":{"landlock":"wide"}}`
		main = `{"args":["sh"],"working_dir":"/w","security":{"main":{"landlock":"none"}}`
	)

	check(t, guestrules.ContainerCreate, map[string]error{
		held + `}`:                                   nil,
		main + `}`:                                   nil,
		held + `,"args":["sh"]}`:                     wire.ErrInvalid,
		held + `,"working_dir":"/"}`:                 wire.ErrInvalid,
		held + `,"tty":true}`:                        wire.ErrInvalid,
		held + `,"stdin":true}`:                      wire.ErrInvalid,
		`{"hold":true,` + main[1:] + `}`:             wire.ErrInvalid,
		`{"working_dir":"/","security":{"main":{}}}`: wire.ErrInvalid,
		`{"args":["sh"],"security":{"main":{}}}`:     wire.ErrInvalid,
		`{"args":["sh"],"working_dir":"/"}`:          wire.ErrInvalid,
		main + `,"env":["A=\u0000"]}`:                wire.ErrInvalid,
		main + `,"image_env":["A=\u0000"]}`:          wire.ErrInvalid,
		`{"args":["sh"],"working_dir":"/w/../etc","security":{"main":{}}}`: wire.ErrInvalid,
	})
}

func TestTasks(t *testing.T) {
	t.Parallel()

	check(t, guestrules.ContainerStart, map[string]error{
		`{"name":"main"}`: nil,
		`{"task_id":"a","tunnel":{"id":"a","input_id":"b"}}`: nil,
		`{"tunnel":{"id":"a","input_id":"b"}}`:               wire.ErrInvalid,
		`{"tty_size":{"width":1,"height":1}}`:                wire.ErrInvalid,
		`{"task_id":"a","tunnel":{"id":"a","input_id":"a"}}`: wire.ErrInvalid,
	})
	check(t, guestrules.Exec, map[string]error{
		`{"command":{"args":["ls"]}}`:                                    nil,
		`{"command":{"args":["\u0000"]}}`:                                wire.ErrInvalid,
		`{"command":{"args":["ls"],"dir":"/\u0000"}}`:                    wire.ErrInvalid,
		`{"command":{"args":["ls"]},"tunnel":{"id":"a","input_id":"a"}}`: wire.ErrInvalid,
	})
	check(t, guestrules.Attach, map[string]error{
		`{"tunnel":{"id":"a","input_id":"b"}}`: nil,
		`{"tunnel":{"id":"a","input_id":"a"}}`: wire.ErrInvalid,
	})
}

func TestExits(t *testing.T) {
	t.Parallel()

	check(t, guestrules.ContainerExited, map[string]error{
		`{"reason":"exited","code":0}`:       nil,
		`{"reason":"oom_killed","code":137}`: nil,
		`{"reason":"lost"}`:                  nil,
		`{"reason":"exited"}`:                wire.ErrInvalid,
		`{"reason":"lost","code":0}`:         wire.ErrInvalid,
	})
	check(t, guestrules.ExecStatus, map[string]error{
		`{"type":"truncated","missed_bytes":1}`:          nil,
		`{"type":"exit","code":0}`:                       nil,
		`{"type":"exit","lost":true}`:                    nil,
		`{"type":"truncated"}`:                           wire.ErrInvalid,
		`{"type":"truncated","missed_bytes":1,"code":0}`: wire.ErrInvalid,
		`{"type":"exit","code":0,"missed_bytes":1}`:      wire.ErrInvalid,
		`{"type":"exit"}`:                                wire.ErrInvalid,
		`{"type":"exit","code":0,"lost":true}`:           wire.ErrInvalid,
	})
}
