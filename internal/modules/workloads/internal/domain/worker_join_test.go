// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package domain_test

import (
	"errors"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
)

func TestJudgeJoin(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)
	mine, other := []byte("mine"), []byte("other")

	for name, test := range map[string]struct {
		used   bool
		left   time.Duration
		key    []byte
		repeat bool
		want   error
	}{
		"unused":                    {false, time.Second, mine, false, nil},
		"used with this key":        {true, time.Second, mine, true, nil},
		"used with another key":     {true, time.Second, other, false, workloads.ErrWorkerTokenUsed},
		"used with another, ended":  {true, 0, other, false, workloads.ErrWorkerTokenUsed},
		"used with this key, ended": {true, 0, mine, false, workloads.ErrWorkerTokenRefused},
		"unused, ended":             {false, 0, mine, false, workloads.ErrWorkerTokenRefused},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			var token workloads.WorkerToken

			token.ExpiresAt = now.Add(test.left)
			if test.used {
				token.UsedAt, token.LastingKey = now, mine
			}

			repeat, err := domain.JudgeJoin(token, test.key, now)
			if repeat != test.repeat || !errors.Is(err, test.want) {
				t.Errorf("got %t and %v, want %t and %v", repeat, err, test.repeat, test.want)
			}
		})
	}
}
