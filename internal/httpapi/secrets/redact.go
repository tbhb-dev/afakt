// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package secrets

import "log/slog"

// LogValue shows the request's body through its own LogValue. Without it, slog's
// JSON handler encodes the whole request with MarshalJSON, which writes the
// secret's value.
func (request CreateSecretRequestObject) LogValue() slog.Value {
	var attrs []slog.Attr

	if request.Params.DryRun != nil {
		attrs = append(attrs, slog.Bool("dryRun", *request.Params.DryRun))
	}

	if request.Body != nil {
		attrs = append(attrs, slog.Any("body", request.Body.LogValue()))
	}

	return slog.GroupValue(attrs...)
}
