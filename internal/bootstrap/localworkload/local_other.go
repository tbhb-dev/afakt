// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build !darwin

package localworkload

import (
	"context"
	"errors"
	"io"
)

var errUnsupported = errors.New("local workloads require macOS")

// Workloads reports unsupported operations outside macOS.
type Workloads struct{}

// Create reports that local workloads are unavailable.
func (Workloads) Create(context.Context) (string, error) { return "", errUnsupported }

// Exec reports that local workloads are unavailable.
func (Workloads) Exec(context.Context, string, []string, io.Writer, io.Writer) (int, error) {
	return 0, errUnsupported
}

// Delete reports that local workloads are unavailable.
func (Workloads) Delete(context.Context, string) error { return errUnsupported }
