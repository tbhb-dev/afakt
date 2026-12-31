// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

// A worker's place at its server: it starts without one, joins and leaves while its
// program runs, and has a session while it has one. A server that removes the worker
// ends its virtual machines and keeps their disks.

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"go.tbhb.dev/afakt/internal/modules/secrets"
	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
)

// Attachment is what the reports of one session need.
type Attachment struct {
	// WorkerID is the ID that the server gave the worker.
	WorkerID string
	// Renewed is [Session.Renewed], or nil where no certificate is renewed.
	Renewed func() <-chan struct{}
	// Reached says whether the server took the last report.
	Reached func(bool)
}

// About is what a worker of this version says about its computer at a join, on a
// platform that a release names such as darwin_arm64.
func About(version, platform string, hypervisor Hypervisor) Applicant {
	system, architecture := platformOf(platform)

	return Applicant{
		Name: "", Version: version, OS: system, Architecture: architecture,
		Hypervisor: hypervisor.Name(),
	}
}

// Dial makes the worker API's client that sends with a session's certificate.
type Dial func(session *Session) (WorkerServer, error)

// Station keeps the worker's place at its server.
type Station struct {
	member  Membership
	joiner  *Joiner
	about   Applicant // What a join says about the worker, apart from its name.
	dial    Dial
	relay   *Relay
	folders Folders
	log     *slog.Logger

	// turn has one join, leave, removal or start of a session at a time.
	turn sync.Mutex
	// gone is the ID that the server removed, until the worker has forgotten that
	// server. turn guards it.
	gone string
	// ready says that the server has taken a report of the present session.
	ready atomic.Bool

	mu      sync.Mutex
	changed chan struct{} // Closed, and replaced, after a join and a leave.
	present *attached     // Nil without a session.
}

// attached is the session that runs.
type attached struct {
	session *Session
	cancel  context.CancelCauseFunc
	done    chan struct{} // Closed once nothing reports for the session.
}

// NewStation returns the station of a worker. It sends to the server of its session
// through relay, and ends the machines of folders when the server removes the worker.
func NewStation(
	member Membership, about Applicant, dial Dial, relay *Relay, folders Folders,
	log *slog.Logger,
) *Station {
	return &Station{
		member: member, joiner: NewJoiner(member), about: about, dial: dial, relay: relay,
		folders: folders, log: log, turn: sync.Mutex{}, gone: "", ready: atomic.Bool{},
		mu: sync.Mutex{}, changed: make(chan struct{}), present: nil,
	}
}

// Ready says whether the server has taken a report of this program's present
// session.
func (s *Station) Ready() bool { return s.ready.Load() }

// Server returns the server that the worker has joined, and false without one.
func (s *Station) Server(context.Context) (workloads.WorkerServer, bool, error) {
	record, err := s.member.Records.Read()

	var none workloads.WorkerServer

	switch {
	case errors.Is(err, ErrNoServer):
		return none, false, nil
	case err != nil:
		return none, false, err
	default:
		return serverOfRecord(record), true, nil
	}
}

func serverOfRecord(record ServerRecord) workloads.WorkerServer {
	return workloads.WorkerServer{
		Address: record.Address, TrustDomain: record.TrustDomain, WorkerID: record.WorkerID,
	}
}

// Join joins the server of join under name. The session starts on its own.
func (s *Station) Join(
	ctx context.Context, join workloads.JoinString, name string,
) (workloads.WorkerServer, error) {
	var none workloads.WorkerServer

	text, err := join.Encode()
	if err != nil {
		return none, err
	}

	s.turn.Lock()
	defer s.turn.Unlock()

	who := s.about
	who.Name = name

	joined, err := s.joiner.Join(ctx, workloads.NewCredentialToken(text), who)
	if err != nil {
		return none, s.refusedJoin(err)
	}

	if joined.Missing != nil {
		s.log.WarnContext(ctx, "the worker has joined, and the server didn't confirm it yet",
			"error", joined.Missing)
	}

	s.log.InfoContext(ctx, "the worker has joined", "server", joined.Address,
		"trust_domain", joined.TrustDomain, "id", joined.WorkerID)
	s.signal()

	return workloads.WorkerServer{
		Address: joined.Address, TrustDomain: joined.TrustDomain, WorkerID: joined.WorkerID,
	}, nil
}

// Leave makes the worker forget its server, and with newKey its lasting key too.
// The worker takes no new work then, and its virtual machines run on until they end.
func (s *Station) Leave(ctx context.Context, newKey bool) error {
	s.turn.Lock()
	defer s.turn.Unlock()

	s.mu.Lock()
	present := s.present
	s.mu.Unlock()

	// Nothing leaves for the server anymore, and the reports have stopped, before the
	// worker forgets it.
	if present != nil {
		present.session.End(ctx, ErrNoServer)
		present.cancel(ErrNoServer)
		<-present.done
	}

	err := s.joiner.Leave(ctx, newKey)
	if err != nil {
		return keyRefusal(err)
	}

	s.log.InfoContext(ctx, "the worker has left its server")
	s.signal()

	return nil
}

// Serve has a session while the worker has a server, until ctx ends. Report runs for
// each one, until the context that it gets ends with the session.
func (s *Station) Serve(ctx context.Context, report func(context.Context, Attachment)) {
	said := ""

	for ctx.Err() == nil {
		s.mu.Lock()
		changed := s.changed
		s.mu.Unlock()

		var server WorkerServer

		session, err := s.open(ctx)
		if err == nil {
			server, err = s.dial(session)
		}

		if err == nil {
			said = ""

			s.serve(ctx, session, server, report)

			continue
		}

		said = s.wait(ctx, err, said, changed)
	}
}

// wait logs why the worker has no session, if that's new, and returns it. It waits
// for a join or a leave. With a server, it waits only until the next try.
func (s *Station) wait(
	ctx context.Context, why error, said string, changed <-chan struct{},
) string {
	var again <-chan time.Time

	switch {
	case errors.Is(why, ErrNoServer):
		if said != why.Error() {
			s.log.InfoContext(ctx, "the worker has no server, and waits for afakt worker join")
		}
	default:
		if said != why.Error() {
			s.log.WarnContext(ctx, "the worker can't use its server, and tries again",
				"error", why)
		}

		again = time.After(interval)
	}

	select {
	case <-ctx.Done():
	case <-changed:
	case <-again:
	}

	return why.Error()
}

// open returns a session of the worker's server. It fails with [ErrNoServer]
// without a server. A server that has removed the worker is forgotten first.
func (s *Station) open(ctx context.Context) (*Session, error) {
	s.turn.Lock()
	defer s.turn.Unlock()

	if s.gone != "" {
		err := s.forget(ctx, s.gone)
		if err != nil {
			return nil, fmt.Errorf("the removed worker couldn't end each virtual "+
				"machine: %w", err)
		}

		s.gone = ""
	}

	return NewSession(s.member, s.log)
}

// serve reports with one session until it ends.
func (s *Station) serve(
	ctx context.Context, session *Session, server WorkerServer,
	report func(context.Context, Attachment),
) {
	own, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)

	present := &attached{session: session, cancel: cancel, done: make(chan struct{})}

	s.mu.Lock()
	s.present = present
	s.mu.Unlock()

	ended := make(chan struct{})

	go func() {
		defer close(ended)

		err := session.Run(own)
		if err != nil {
			cancel(err)
		}
	}()

	s.relay.to(server)
	report(own, Attachment{
		WorkerID: session.WorkerID(), Renewed: session.Renewed, Reached: s.ready.Store,
	})
	s.ready.Store(false)
	s.relay.to(nil)
	cancel(nil)
	close(present.done)

	<-ended

	s.mu.Lock()
	s.present = nil
	s.mu.Unlock()

	if errors.Is(session.Final(), workloads.ErrRemoved) {
		s.removed(ctx, session.WorkerID())
	}
}

// removed notes that the server has removed the worker. [Station.open] then ends its
// virtual machines, keeps their disks, and forgets the server, but keeps the lasting
// key. Until every machine has its order to end, it keeps the server, and tries again.
func (s *Station) removed(ctx context.Context, workerID string) {
	s.log.WarnContext(ctx, "somebody removed this worker on the server: it stops its "+
		"virtual machines, keeps their disks, and then waits for afakt worker join",
		"id", workerID)

	s.turn.Lock()
	defer s.turn.Unlock()

	s.gone = workerID
}

// forget ends the virtual machines of the removed worker with this ID, and forgets
// its server. The caller holds turn.
func (s *Station) forget(ctx context.Context, workerID string) error {
	// A leave and another join may have come first.
	record, err := s.member.Records.Read()
	if errors.Is(err, ErrNoServer) || err == nil && record.WorkerID != workerID {
		return nil
	}

	if err != nil {
		return err
	}

	err = s.forsake(ctx)
	if err != nil {
		return err
	}

	return s.member.Records.Remove()
}

// forsake stores for each instance that the worker has that its machine has to
// end, and that the server takes nothing about it anymore. The work on the folders
// then stops the machines.
func (s *Station) forsake(ctx context.Context) error {
	found := s.folders.Scan(ctx)
	for _, unread := range found.Unread {
		s.log.WarnContext(ctx, "a removed worker can't read a workload folder", "error", unread)
	}

	var failed []error

	for _, instance := range found.Instances {
		if instance.Gone && instance.Answer != "" {
			continue
		}

		// The first reason that's stored stays.
		err := s.folders.Cause(ctx, instance, workloads.Cause{
			Reason: workloads.StoppedReason, At: time.Now(),
			Grace: workloads.DefaultTerminationGrace,
		})
		if err == nil {
			err = s.folders.Answered(ctx, instance, domain.RemovedAnswer)
		}

		failed = append(failed, err)
	}

	return errors.Join(failed...)
}

// refusedJoin is why a join failed, as the worker's own API says it.
func (s *Station) refusedJoin(err error) error {
	var cause error

	switch {
	case errors.Is(err, ErrHasServer):
		record, failed := s.member.Records.Read()
		if failed != nil {
			return errors.Join(err, failed)
		}

		return &workloads.WorkerHasServerError{Server: serverOfRecord(record)}
	case errors.Is(err, ErrTokenUsed):
		used, _ := errors.AsType[*TokenUsedError](err)
		if used == nil {
			return err
		}

		return &workloads.WorkerTokenUsedError{TokenID: used.TokenID}
	case errors.Is(err, ErrWrongServer):
		cause = workloads.ErrWorkerWrongServer
	case errors.Is(err, ErrTokenEnded):
		cause = workloads.ErrWorkerTokenEnded
	case errors.Is(err, ErrServerAway):
		cause = workloads.ErrWorkerServerAway
	default:
		return keyRefusal(err)
	}

	return fmt.Errorf("%w: %w", cause, err)
}

// signal tells [Station.Serve] to look at the records again.
func (s *Station) signal() {
	s.mu.Lock()
	defer s.mu.Unlock()

	close(s.changed)
	s.changed = make(chan struct{})
}

// keyRefusal is why the lasting key didn't work, as the worker's own API says it.
// Any other error stays as it is.
func keyRefusal(err error) error {
	switch {
	case errors.Is(err, secrets.ErrNoSecretStore):
		return fmt.Errorf("%w: %w", workloads.ErrWorkerNoKeyStore, err)
	case errors.Is(err, ErrKeyUnavailable):
		return fmt.Errorf("%w: %w", workloads.ErrWorkerKeychain, err)
	default:
		return err
	}
}
