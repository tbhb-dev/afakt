// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package secrets_test

import (
	"fmt"
	"log/slog"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/secrets"
)

func TestBytes(t *testing.T) {
	t.Parallel()

	data := []byte("made-up")
	value := secrets.NewBytes(data)
	data[0] = 'x'

	copy(value.Reveal(), "xx")

	if got := string(value.Reveal()); got != "made-up" || new(secrets.Bytes).Reveal() != nil {
		t.Errorf("Reveal() = %q, or a zero value reveals bytes", got)
	}

	if got := string(value.Without("-u").Reveal()); got != "madep" {
		t.Errorf("Without() keeps %q", got)
	}

	var log strings.Builder

	slog.New(slog.NewTextHandler(&log, nil)).Info("read", "value", value)

	if got := fmt.Sprintf("%v %#v", value, value); got != "[secret] [secret]" ||
		!strings.Contains(log.String(), "value=[secret]") {
		t.Errorf("printed %q and logged %q, want only the mask", got, &log)
	}
}
