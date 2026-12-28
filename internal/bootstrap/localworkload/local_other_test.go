// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build !darwin && !linux

package localworkload_test

import (
	"errors"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/bootstrap/localworkload"
	"go.tbhb.dev/afakt/internal/domain/port"
)

func TestPullUnsupported(t *testing.T) {
	t.Parallel()

	if localworkload.ServerPuller() != nil {
		t.Error("ServerPuller() should be nil outside macOS and Linux")
	}

	_, err := localworkload.PullImage(t.Context(), port.NewSecretValue(nil), "", "latest")
	if !errors.Is(err, port.ErrImagePull) ||
		!strings.Contains(err.Error(), "local workloads require macOS or Linux") {
		t.Errorf("pull: %v", err)
	}
}
