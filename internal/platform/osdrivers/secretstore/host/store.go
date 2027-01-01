// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package host

import "go.tbhb.dev/afakt/internal/platform/osdrivers/secretstore/secret"

// Store wraps the host system's secret driver as a concrete type.
type Store struct{ secret.Driver }
