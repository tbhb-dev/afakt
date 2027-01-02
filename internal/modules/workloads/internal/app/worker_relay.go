// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"context"
	"io"
	"sync/atomic"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/handover"
)

// Relay sends to the server of the worker's present session, for the work that
// outlives a session: without one, every message fails with [ErrNoServer]. Its zero
// value has none.
type Relay struct{ present atomic.Pointer[destination] }

// destination is the server of one session.
type destination struct{ WorkerServer }

var _ WorkerServer = (*Relay)(nil)

// Report sends a report.
func (r *Relay) Report(ctx context.Context, report workloads.Report) (workloads.Answer, error) {
	server, err := r.server()
	if err != nil {
		return workloads.Answer{}, err
	}

	return server.Report(ctx, report)
}

// Preparation asks what an instance needs.
func (r *Relay) Preparation(
	ctx context.Context, claim workloads.Claim,
) (workloads.Preparation, error) {
	server, err := r.server()
	if err != nil {
		return workloads.Preparation{}, err
	}

	return server.Preparation(ctx, claim)
}

// Claim takes a reserved instance.
func (r *Relay) Claim(ctx context.Context, claim workloads.Claim) (workloads.ClaimAnswer, error) {
	server, err := r.server()
	if err != nil {
		return workloads.ClaimAnswer{}, err
	}

	return server.Claim(ctx, claim)
}

// Input reads the input of a claimed instance.
func (r *Relay) Input(ctx context.Context, claim workloads.Claim) ([]byte, error) {
	server, err := r.server()
	if err != nil {
		return nil, err
	}

	return server.Input(ctx, claim)
}

// Refuse says why the worker doesn't take an instance.
func (r *Relay) Refuse(ctx context.Context, refusal workloads.Refusal) error {
	server, err := r.server()
	if err != nil {
		return err
	}

	return server.Refuse(ctx, refusal)
}

// Reissue asks for what the supervisor of a claimed instance needs.
func (r *Relay) Reissue(ctx context.Context, claim workloads.Claim) (handover.Access, error) {
	server, err := r.server()
	if err != nil {
		return handover.Access{}, err
	}

	return server.Reissue(ctx, claim)
}

// Outcome says how a main process ended.
func (r *Relay) Outcome(ctx context.Context, report workloads.OutcomeReport) error {
	server, err := r.server()
	if err != nil {
		return err
	}

	return server.Outcome(ctx, report)
}

// End says that a virtual machine is gone.
func (r *Relay) End(ctx context.Context, report workloads.EndReport) error {
	server, err := r.server()
	if err != nil {
		return err
	}

	return server.End(ctx, report)
}

// StorePatch sends the patch of an instance's workspace.
func (r *Relay) StorePatch(
	ctx context.Context, upload workloads.PatchUpload, body io.Reader,
) error {
	server, err := r.server()
	if err != nil {
		return err
	}

	return server.StorePatch(ctx, upload, body)
}

// AppendOutput sends one part of an output stream.
func (r *Relay) AppendOutput(
	ctx context.Context, part workloads.OutputPart, body io.Reader,
) (workloads.OutputAnswer, error) {
	server, err := r.server()
	if err != nil {
		return workloads.OutputAnswer{}, err
	}

	return server.AppendOutput(ctx, part, body)
}

// Image asks how far the server is with the private image of a reserved instance.
func (r *Relay) Image(
	ctx context.Context, claim workloads.Claim, arch string,
) (workloads.ImagePull, error) {
	server, err := r.server()
	if err != nil {
		return workloads.ImagePull{}, err
	}

	return server.Image(ctx, claim, arch)
}

// ImageFile opens one file of the private image of a reserved instance.
func (r *Relay) ImageFile(
	ctx context.Context, claim workloads.Claim, digest string,
) (io.ReadCloser, error) {
	server, err := r.server()
	if err != nil {
		return nil, err
	}

	return server.ImageFile(ctx, claim, digest)
}

// to sends from now on to server, or to nobody for nil.
func (r *Relay) to(server WorkerServer) {
	if server == nil {
		r.present.Store(nil)

		return
	}

	r.present.Store(&destination{WorkerServer: server})
}

func (r *Relay) server() (*destination, error) {
	present := r.present.Load()
	if present == nil {
		return nil, ErrNoServer
	}

	return present, nil
}
