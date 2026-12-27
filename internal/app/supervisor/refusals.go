// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package supervisor

import (
	"context"
	"errors"
	"log/slog"
	"sync"

	"go.tbhb.dev/afakt/internal/domain/network"
)

// maxRefused is the most different targets that the log lists for one rule.
const maxRefused = 1000

const (
	internalRule = "internal name"
	refusedMsg   = "refused a connection of the guest"
	fullMsg      = "the refusal list of this rule is full"
)

type refusedTarget struct {
	name string
	port uint16
}

// refusals writes the first refusal of each target under each rule, up to
// maxRefused targets for each rule. The number of rules is fixed in the code,
// so the limit for each rule also limits memory and log size.
type refusals struct {
	log   *slog.Logger
	mutex sync.Mutex
	seen  map[string]map[refusedTarget]struct{}
	full  map[string]bool
}

func newRefusals(log *slog.Logger) *refusals {
	return &refusals{ //nolint:exhaustruct_v5 // The mutex starts unlocked, and no list is full.
		log:  log,
		seen: make(map[string]map[refusedTarget]struct{}),
		full: make(map[string]bool),
	}
}

// record logs err if it reports a refused address or internal name, and
// returns whether it handled err. It holds mutex while logging so that a
// concurrent caller can't return before the first line or the full line is out.
func (r *refusals) record(ctx context.Context, name string, port uint16, err error) bool {
	if !errors.Is(err, network.ErrDenied) {
		return false
	}

	rule := internalRule

	if denied, ok := errors.AsType[*network.DeniedError](err); ok {
		rule = denied.Kind
	}

	target := refusedTarget{name: name, port: port}

	r.mutex.Lock()
	defer r.mutex.Unlock()

	if r.full[rule] {
		return true
	}

	targets := r.seen[rule]
	if targets == nil {
		targets = make(map[refusedTarget]struct{})
		r.seen[rule] = targets
	}

	if _, ok := targets[target]; ok {
		return true
	}

	if len(targets) >= maxRefused {
		r.full[rule] = true
		r.log.WarnContext(ctx, fullMsg, "rule", rule)

		return true
	}

	targets[target] = struct{}{}

	r.log.WarnContext(ctx, refusedMsg,
		"name", name, "port", port, "protocol", "tcp", "rule", rule, "reason", err)

	return true
}
