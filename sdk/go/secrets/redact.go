// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package secrets

import "log/slog"

// LogValue returns the request with data replaced by its mask, so slog's JSON
// handler never encodes the secret value through MarshalJSON.
func (n NewSecret) LogValue() slog.Value {
	attrs := []slog.Attr{
		slog.String("name", n.Name),
		slog.String("type", n.Type),
	}

	if n.Data != nil {
		attrs = append(attrs, slog.Any("data", n.Data.LogValue()))
	}

	if n.SkipCheck != nil {
		attrs = append(attrs, slog.Bool("skipCheck", *n.SkipCheck))
	}

	return slog.GroupValue(attrs...)
}
