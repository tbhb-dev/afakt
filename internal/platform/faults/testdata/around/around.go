// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package around makes connections without the faults package. The check has to refuse each one.
package around

import (
	"crypto/tls"
	"net"
	"net/http"
)

var (
	_ http.Client
	_ net.Dialer
	_ tls.Dialer
)
