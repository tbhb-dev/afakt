// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package supervisor

// The renewal of a proxy that has the server for model requests alone. The supervisor's own token stays here: the
// proxy gets the token for models and nothing else.

import (
	"context"
	"errors"
	"fmt"
	"math"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/workloadapi"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/handover"
	"go.tbhb.dev/afakt/internal/platform/serverlink"
	"go.tbhb.dev/afakt/sdk/go/workload"
)

// ModelRenewal is the [Renewal] that gets the proxy its tokens for models. One call of Access runs at a time.
type ModelRenewal struct {
	client       *workloadapi.Client
	asked        Grant // Where the server is and how to check it. Its token stays empty.
	modelAccount bool
	clock        serverlink.Clock
	tries        waits
}

// NewModelRenewal returns the renewal for what a worker gave and for a workload with or without a model account.
func NewModelRenewal(access handover.Access, modelAccount bool) (*ModelRenewal, error) {
	client, err := workloadapi.New(access, nil)
	if err != nil {
		return nil, fmt.Errorf("reach the workload API: %w", err)
	}

	var asked Grant

	asked.Origin, asked.Bundle = access.Origin, client.Bundle()

	// The proxy takes no address with more than a host and a port.
	err = serverlink.Access{Origin: asked.Origin, Bundle: asked.Bundle, LLM: nil, API: nil}.Check()
	if err != nil {
		return nil, fmt.Errorf("reach the workload API: %w", err)
	}

	return &ModelRenewal{
		client: client, asked: asked, modelAccount: modelAccount,
		clock: serverlink.SystemClock{}, tries: waits{next: 0, until: 0},
	}, nil
}

// Access gets a set with a new token for models, or one without a token for a workload without a model account. After
// a failure, it first waits. After a refusal that no later try gets past, it returns only once ctx has ended.
func (r *ModelRenewal) Access(ctx context.Context) (serverlink.Access, error) {
	var none serverlink.Access

	set := serverlink.Access{Origin: r.asked.Origin, Bundle: r.asked.Bundle, LLM: nil, API: nil}
	if !r.modelAccount {
		return set, nil
	}

	// A look at the clock after each short wait also sees the time that the computer slept.
	for r.clock.Now() < r.tries.until {
		select {
		case <-ctx.Done():
			return none, fmt.Errorf("wait to ask for a token for models: %w", ctx.Err())
		case <-r.clock.After(askEvery):
		}
	}

	status, body, err := r.client.ModelToken(ctx)
	if err == nil || errors.Is(err, workloadapi.ErrRefused) {
		got := readAnswer(status, body, r.asked, workload.AudienceLlm)
		set.LLM, set.Bundle, err = &got.token, got.bundle, got.err
	}

	if err != nil {
		r.tries.failed(r.clock.Now())

		if errors.Is(err, errRefused) || errors.Is(err, ErrInstanceEnded) {
			r.tries.until = math.MaxInt64 // The caller logs why, this once.
		}

		return none, err
	}

	r.tries.startOver()

	return set, nil
}

// Newer never receives anything: nothing gets a set by itself yet.
func (*ModelRenewal) Newer() <-chan serverlink.Access { return nil }
