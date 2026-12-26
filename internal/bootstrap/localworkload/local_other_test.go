// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build !darwin && !linux

package localworkload_test

import (
	"errors"
	"io"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/bootstrap/localworkload"
	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

func TestUnsupported(t *testing.T) {
	t.Parallel()

	var (
		local localworkload.Workloads
		opts  workload.LocalOptions
		run   workload.LocalRun
	)

	run.Options = opts
	_, createErr := local.Create(t.Context(), opts, nil, io.Discard)
	_, runErr := local.Run(t.Context(), run, nil, io.Discard, io.Discard)
	_, execErr := local.Exec(t.Context(), "example", []string{"uname"}, nil, io.Discard, io.Discard)
	_, shellErr := local.Shell(t.Context(), "example", "", nil, io.Discard, io.Discard)
	deleteErr := local.Delete(t.Context(), "example")
	waitErr := localworkload.WaitWorker(t.Context(), t.Logf, "example")
	_, pullErr := localworkload.PullImage(t.Context(), port.NewSecretValue(nil), "", "latest")

	if localworkload.ServerPuller() != nil {
		t.Error("ServerPuller() should be nil outside macOS and Linux")
	}

	if !errors.Is(pullErr, port.ErrImagePull) {
		t.Errorf("pull: %v", pullErr)
	}

	for _, err := range []error{createErr, runErr, execErr, shellErr, deleteErr, waitErr, pullErr} {
		if err == nil || !strings.Contains(err.Error(), "local workloads require macOS or Linux") {
			t.Fatalf("unexpected error: %v", err)
		}
	}
}
