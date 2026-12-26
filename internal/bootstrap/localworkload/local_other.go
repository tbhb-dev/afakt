// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build !darwin

package localworkload

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"os"

	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/support/faults"
)

var errUnsupported = errors.New("local workloads require macOS")

// Workloads reports unsupported operations outside macOS.
type Workloads struct {
	Worker    string            //exhaustruct:optional // Named workers cannot start here.
	Telemetry *faults.Telemetry //exhaustruct:optional // Nothing here makes a call to record.
}

// Create reports that local workloads are unavailable.
func (Workloads) Create(
	context.Context,
	workload.LocalOptions,
	[]string,
	io.Writer,
) (string, error) {
	return "", errUnsupported
}

// Run reports that local workloads are unavailable.
func (Workloads) Run(
	context.Context, workload.LocalRun, io.Reader, io.Writer, io.Writer,
) (int, error) {
	return 0, errUnsupported
}

// RunMain reports that local workloads are unavailable.
func (Workloads) RunMain(
	context.Context, workload.LocalOptions, []string, io.Writer, io.Writer,
) (string, int, error) {
	return "", unknownStatus, errors.Join(workload.ErrNotStarted, errUnsupported)
}

// Exec reports that local workloads are unavailable.
func (Workloads) Exec(
	context.Context,
	string,
	[]string,
	io.Reader,
	io.Writer,
	io.Writer,
) (int, error) {
	return 0, errUnsupported
}

// List reports that local workloads are unavailable.
func (Workloads) List(context.Context) ([]workload.Local, error) { return nil, errUnsupported }

// View reports that local workloads are unavailable.
func (Workloads) View(context.Context, string) (workload.LocalView, error) {
	return workload.LocalView{}, errUnsupported //nolint:exhaustruct // There's none to describe.
}

// Delete reports that local workloads are unavailable.
func (Workloads) Delete(context.Context, string) error { return errUnsupported }

// Shell reports that local workloads are unavailable.
func (Workloads) Shell(
	context.Context,
	string,
	string,
	*os.File,
	io.Writer,
	io.Writer,
) (int, error) {
	return 0, errUnsupported
}

// WaitWorker reports that named workers are unavailable.
func (Workloads) WaitWorker(context.Context, *slog.Logger) error { return errUnsupported }

// ServerPuller returns nil outside macOS, so the server doesn't register the route.
func ServerPuller() port.ImagePuller { return nil }

// PullImage reports that local workloads are unavailable.
func PullImage(context.Context, port.SecretValue, string, string) (string, error) {
	return "", &port.ImageError{Kind: port.ErrImagePull, Reason: errUnsupported.Error()}
}
