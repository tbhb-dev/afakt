// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package execution_test

import (
	"errors"
	"slices"
	"testing"

	"go.tbhb.dev/afakt/internal/domain/execution"
)

func TestTransition(t *testing.T) {
	t.Parallel()

	phases := []execution.Phase{
		"queued",
		"placing",
		"provisioning",
		"running",
		"idle",
		"stopping",
		"ended",
		"unknown",
		"",
	}

	for _, kind := range []string{"exec", "session"} {
		edges := []string{
			"queued placing",
			"queued stopping",
			"placing stopping",
			"provisioning stopping",
			"placing provisioning",
			"provisioning running",
			"running stopping",
			"stopping ended",
		}
		if kind == "session" {
			edges = append(edges, "running idle", "idle running", "idle stopping")
		}

		for _, from := range phases {
			for _, target := range phases {
				checkEdge(t, kind, from, target, edges)
			}
		}
	}
}

func checkEdge(t *testing.T, kind string, from, target execution.Phase, edges []string) {
	t.Helper()

	var launch execution.AgentLaunch

	launch.Phase = from
	launch.Spec.Kind = kind
	got, err := launch.Transition(target)

	edge := string(from) + " " + string(target)
	if slices.Contains(edges, edge) {
		if err != nil || got.Phase != target {
			t.Errorf("%s %q: got %q, %v", kind, edge, got.Phase, err)
		}
	} else if !errors.Is(err, execution.ErrTransition) || got.Phase != from {
		t.Errorf("%s %q: expected rejection, got %q, %v", kind, edge, got.Phase, err)
	}
}
