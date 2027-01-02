// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afaktserver_test

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"log/slog"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/secrets/secretstest"
	workloadsmodule "go.tbhb.dev/afakt/internal/modules/workloads"
)

func TestHoldContent(t *testing.T) {
	t.Parallel()

	ctx, text := t.Context(), "prompt text kept by another module"
	module, _ := run(t, slog.New(slog.DiscardHandler), secretstest.NewWorkloadGrants(),
		t.TempDir(), noSignatures(), nil)
	sum := sha256.Sum256([]byte(text))

	stored, err := module.StoreInput(ctx, int64(len(text)),
		"sha256:"+hex.EncodeToString(sum[:]), strings.NewReader(text))
	if err != nil {
		t.Fatal(err)
	}

	err = errors.Join(module.HoldContent(ctx, stored.ID, "agent-message:1"),
		module.ReleaseContent(ctx, stored.ID, "agent-message:1"))
	if err != nil {
		t.Fatalf("hold and release: %v", err)
	}

	err = module.HoldContent(ctx, "workload_content_01kc000000e008000000000009", "owner")
	if !errors.Is(err, workloadsmodule.ErrContentNotAvailable) {
		t.Fatalf("missing hold: got %v, want ErrContentNotAvailable", err)
	}
}
