// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workloadproxy

import (
	"fmt"
	"io"
	"log/slog"
)

// The set for the workload proxy has tokens. JSON has their values, because that's how they get there, and fmt and
// slog don't.

const mask = "[secret]"

// Format writes the mask for every verb of fmt.
func (AccessToken) Format(state fmt.State, _ rune) { _, _ = io.WriteString(state, mask) }

// LogValue returns the mask.
func (AccessToken) LogValue() slog.Value { return slog.StringValue(mask) }

// LogValue names the set's server, and leaves out its tokens, which a handler of JSON would write.
func (a Access) LogValue() slog.Value { return slog.StringValue("access to " + a.Origin) }
