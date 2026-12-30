// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package secretstest_test

import (
	"errors"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/secrets"
	"go.tbhb.dev/afakt/internal/modules/secrets/secretstest"
)

func TestWorkloadGrants(t *testing.T) {
	t.Parallel()

	const name = "work"

	grants := secretstest.NewWorkloadGrants()
	grants.Add("p1", name, "made-up")

	granted, err := grants.GrantWorkload(t.Context(), "p1", []string{name})
	if err != nil || len(granted) != 1 || granted[name].Text("token") != "made-up" {
		t.Errorf("GrantWorkload() = %v, %v", granted, err)
	}

	granted, err = grants.GrantWorkload(t.Context(), "p2", []string{name})
	if !errors.Is(err, secrets.ErrNotFound) || granted != nil {
		t.Errorf("another project's secret: %v, %v", granted, err)
	}

	grants.Fail(secrets.ErrNotAllowed)

	_, err = grants.GrantWorkload(t.Context(), "p1", []string{name})
	if !errors.Is(err, secrets.ErrNotAllowed) {
		t.Errorf("after Fail: %v", err)
	}
}
