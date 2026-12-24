// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package claudecode

import (
	"errors"
	"testing"

	"go.tbhb.dev/afakt/internal/domain/port"
)

func FuzzParseCheck(f *testing.F) {
	for _, seed := range []string{
		`{"type":"result","is_error":false,"num_turns":1}`,
		`{"type":"result","is_error":false,"num_turns":1,"api_error_status":null}`,
		"{\"type\":\"assistant\",\"error\":\"rate_limit\"}\n" +
			`{"type":"result","is_error":true,"num_turns":1,"api_error_status":429}`,
		"{\"type\":\"assistant\",\"error\":\"authentication_failed\"}\n" +
			`{"type":"result","is_error":true,"num_turns":1,"api_error_status":401}`,
		`{"type":"result","num_turns":1}`, `{"type":"result","is_err`, "",
	} {
		f.Add([]byte(seed), 0)
		f.Add([]byte(seed), 1)
	}
	f.Fuzz(func(t *testing.T, out []byte, status int) {
		if err := parseCheck(out, status); err != nil {
			if got, ok := errors.AsType[*port.SecretError](err); !ok || got.Granted ||
				(got.Code != port.SecretValueRefused && got.Code != port.SecretCheckFailed) {
				t.Fatalf("unexpected error: %v", err)
			}
		}
	})
}
