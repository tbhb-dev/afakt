// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package claudecode_test

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/outbound/secretprovider/claudecode"
	"go.tbhb.dev/afakt/internal/domain/port"
)

//nolint:paralleltest // Manual test runs an installed CLI.
func TestRefused(t *testing.T) {
	if os.Getenv("AFAKT_REAL_CLAUDE_TEST") != "1" {
		t.Skip("set AFAKT_REAL_CLAUDE_TEST=1 to run against installed claude")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Minute)
	defer cancel()
	token := "sk-ant-" + "oat01-" + strings.Repeat("a", 40)
	_, err := claudecode.New(claudecode.Claude(os.Getenv("HOME"))).
		Check(ctx, t.TempDir(), port.NewSecretValue([]byte(token)))
	got, ok := errors.AsType[*port.SecretError](err)
	if !ok || got.Code != port.SecretValueRefused || got.Granted {
		t.Fatalf("want %q, got %v", port.SecretValueRefused, err)
	}
	if strings.Contains(got.Error(), token) {
		t.Fatal("leaked token")
	}
}
