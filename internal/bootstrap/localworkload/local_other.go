// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build !darwin && !linux

package localworkload

import (
	"context"
	"fmt"

	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/driver/programs/host"
)

// ServerPuller returns nil outside macOS and Linux, so the server doesn't register the route.
func ServerPuller() port.ImagePuller { return nil }

// PullImage reports that local workloads are unavailable.
func PullImage(context.Context, port.SecretValue, string, string) (string, error) {
	return "", &port.ImageError{
		Kind:   port.ErrImagePull,
		Reason: fmt.Sprint(host.Driver{}.CheckWorkloads()),
	}
}
