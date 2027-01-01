// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package audittest_test

import (
	"errors"
	"reflect"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/audit"
	"go.tbhb.dev/afakt/internal/modules/audit/audittest"
)

var errFull = errors.New("disk full")

func TestLogger(t *testing.T) {
	t.Parallel()

	var (
		logger      audittest.Logger
		first, next audit.Record
	)

	first.SecretID, next.SecretID = "first", "next"

	err := logger.Log(t.Context(), first)
	if err != nil {
		t.Fatal(err)
	}

	logger.Err = errFull

	err = logger.Log(t.Context(), next)
	if !errors.Is(err, logger.Err) {
		t.Errorf("Log = %v, want %v", err, logger.Err)
	}

	got := logger.Records()
	if !reflect.DeepEqual(got, []audit.Record{first, next}) {
		t.Errorf("Records = %+v", got)
	}
}
