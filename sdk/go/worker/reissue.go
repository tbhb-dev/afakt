// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package worker

import (
	"fmt"
	"io"
	"log/slog"
)

const secretMask = "[secret]"

// LogValue returns what a log may have of the answer, without the token. Without it,
// slog's JSON handler would encode the token.
func (a ReissueAnswer) LogValue() slog.Value {
	return slog.GroupValue(
		slog.String("token", secretMask),
		slog.Int("expiresInSeconds", a.ExpiresInSeconds),
		slog.String("workloadAPIOrigin", a.WorkloadAPIOrigin),
	)
}

// The response of the client also holds the raw body, which has the token.

// String formats the response without its body.
func (r ReissueWorkloadInstanceTokenResponse) String() string {
	return fmt.Sprintf("{Status:%s Body:%s}", r.Status(), secretMask)
}

// GoString formats the response as Go syntax without its body.
func (r ReissueWorkloadInstanceTokenResponse) GoString() string {
	return fmt.Sprintf(
		"worker.ReissueWorkloadInstanceTokenResponse{Status:%q, Body:%s}",
		r.Status(), secretMask,
	)
}

// Format writes the response without its body for every verb of fmt.
func (r ReissueWorkloadInstanceTokenResponse) Format(state fmt.State, verb rune) {
	if verb == 'v' && state.Flag('#') {
		_, _ = io.WriteString(state, r.GoString())

		return
	}

	_, _ = io.WriteString(state, r.String())
}

// LogValue returns the response without its body.
func (r ReissueWorkloadInstanceTokenResponse) LogValue() slog.Value {
	return slog.GroupValue(slog.String("status", r.Status()), slog.String("body", secretMask))
}
