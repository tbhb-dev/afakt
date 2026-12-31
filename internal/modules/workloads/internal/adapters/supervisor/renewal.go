// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package supervisor

// The supervisor's renewal of its own token and of its proxy's tokens for one instance.

import (
	"cmp"
	"context"
	"errors"
	"io"
	"sync"
	"sync/atomic"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/vmprovider"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/handover"
	"go.tbhb.dev/afakt/internal/platform/serverlink"
	"go.tbhb.dev/afakt/internal/platform/spiffe"
)

var errTokenExpired = errors.New("the supervisor's token ran out or was refused")

// noWorker stands in until the supervisor can ask its worker over the control socket.
// Once the token runs out or is refused, it logs once and ends the instance.
type noWorker struct {
	log     io.Writer
	once    sync.Once
	expired atomic.Bool
}

var _ Worker = (*noWorker)(nil)

func (w *noWorker) Reissue(context.Context, string) (Grant, error) {
	w.once.Do(func() {
		w.expired.Store(true)
		logLine(w.log, "renew the workload's identity:", errTokenExpired)
	})

	return Grant{
		Token:  serverlink.Token{Value: spiffe.Secret{}, Left: 0},
		Bundle: spiffe.Bundle{},
		Origin: "",
	}, ErrInstanceEnded
}

func (*noWorker) Connected() <-chan struct{} { return nil }

// runningIdentity is a supervisor's running [Identity] together with why it ended.
type runningIdentity struct {
	identity *Identity
	worker   *noWorker
	done     chan struct{}
}

func runIdentity(
	ctx context.Context, sup Supervisor, instance vmprovider.Boot,
) (*runningIdentity, error) {
	grant, err := grantOf(instance.Access)
	if err != nil {
		return nil, err
	}

	worker := &noWorker{log: sup.Stderr, once: sync.Once{}, expired: atomic.Bool{}}

	connect := sup.Connect
	if connect == nil {
		connect = serverlink.StartHTTP2
	}

	identity, err := NewIdentity(IdentityConfig{
		Start:   grant,
		Models:  instance.Receipt.LLMProfile != "",
		Worker:  worker,
		Dial:    sup.dialer(),
		Connect: connect,
		Log:     sup.Stderr,
		Clock:   cmp.Or[serverlink.Clock](sup.Clock, serverlink.SystemClock{}),
	})
	if err != nil {
		return nil, err
	}

	running := &runningIdentity{identity: identity, worker: worker, done: make(chan struct{})}

	go func() {
		defer close(running.done)

		_ = identity.Run(ctx)
	}()

	return running, nil
}

func (r *runningIdentity) ended() <-chan struct{} { return r.identity.ended }

func (r *runningIdentity) wait() { <-r.done }

func (r *runningIdentity) reason() (string, error) {
	if r.worker.expired.Load() {
		return workloads.TokenExpiredReason, errTokenExpired
	}

	return workloads.InstanceEndedReason, ErrInstanceEnded
}

// identityOver ends the proxy at once so its credentials are gone, records the reason
// where the worker looks for it, and returns the error that ends the VM without grace.
func (f *follower) identityOver() error {
	reason, err := f.session.identity.reason()
	f.session.proxy.kill()
	f.session.cancel()
	<-f.session.proxy.done

	recordEndCause(f.session.cause, reason, f.log)

	return err
}

func (f *follower) handleMessage(
	ctx context.Context,
	received *inbox,
	identityEnded <-chan struct{},
	said workloads.ProxyMessage,
	open bool,
) (bool, error) {
	if !open {
		return true, f.identityOr(identityEnded, f.lost(ctx, received.err))
	}

	if said.Kind == workloads.ProxyDisconnected {
		return true, f.disconnected(said.Problem)
	}

	err := f.take(said)

	return err != nil, err
}

func (f *follower) identityOr(identityEnded <-chan struct{}, fallback error) error {
	select {
	case <-identityEnded:
		return f.identityOver()
	default:
		return fallback
	}
}

func (f *follower) drainExpired() {
	f.closeOutput()
	logLine(f.log, "main output is incomplete: it didn't end within", f.limit, "of the exit")
	f.report()
}

func recordEndCause(record func(string) error, reason string, log io.Writer) {
	if record == nil {
		return
	}

	err := record(reason)
	if err != nil {
		logLine(log, "record the reason of the end:", err)
	}
}

// grantOf turns the worker's document from the handover pipe into the identity's
// starting grant. No error quotes the token or address.
func grantOf(access handover.Access) (Grant, error) {
	var none Grant

	domain, err := spiffe.ParseTrustDomain(access.TrustDomain)
	if err != nil {
		return none, errGrant
	}

	bundle, err := spiffe.ParseBundle(domain, access.TrustBundle)
	if err != nil {
		return none, errGrant
	}

	grant := Grant{
		Token: serverlink.Token{
			Value: spiffe.NewSecret(access.Token.Reveal()),
			Left:  access.ExpiresIn,
		},
		Bundle: bundle,
		Origin: access.Origin,
	}

	err = grant.check()
	if err != nil {
		return none, err
	}

	return grant, nil
}
