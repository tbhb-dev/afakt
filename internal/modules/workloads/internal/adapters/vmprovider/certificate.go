// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"go.tbhb.dev/afakt/internal/modules/faults"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/workloadapi"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/handover"
)

// certificateLimit is how long the server has for the certificate of a boot, as for the credentials.
const certificateLimit = 10 * time.Second

// hostCertificate is the server's answer about what the host shows on the link of one boot.
type hostCertificate struct {
	identity Identity
	err      error
}

// askCertificate asks the server for the certificate of this boot's host, while the caller gets on with the machine.
// The channel gets the one answer.
func askCertificate(
	ctx context.Context, access handover.Access, workloadID string,
) <-chan hostCertificate {
	answer := make(chan hostCertificate, 1)

	go func() {
		ctx, cancel := context.WithTimeout(ctx, certificateLimit)
		defer cancel()

		var got hostCertificate

		client, err := workloadapi.New(access, faults.LogReporter{Log: slog.Default()})
		if err == nil {
			defer client.Close()

			got.identity.Certificate, got.identity.Key, err = client.Certificate(ctx, workloadID)
		}

		if err != nil {
			got.err = fmt.Errorf("get the workload's certificate: %w", err)
		}

		answer <- got
	}()

	return answer
}
