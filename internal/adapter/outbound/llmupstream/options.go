// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package llmupstream

import (
	"context"
	"crypto/x509"
	"errors"
	"fmt"
	"net"
	"strconv"

	"go.tbhb.dev/afakt/internal/domain/network"
	"go.tbhb.dev/afakt/internal/domain/port"
)

// Options are the parts of a [Client] that a caller picks: how it connects, and which
// certificates it trusts.
type Options struct {
	Dial Dial
	// Roots are the certificates that a provider's may chain to. nil means the system's.
	Roots *x509.CertPool
}

// Strict returns Options that connect through dial, which refuses the addresses that the
// caller's policy does not allow, and trust the system's roots. It reports a refusal
// ([*network.DeniedError]) as [*port.ModelAddressError], and passes any other error on.
func Strict(dial func(ctx context.Context, name string, number uint16) (interface {
	net.Conn
	CloseWrite() error
}, error),
) Options {
	return Options{Roots: nil, Dial: func(ctx context.Context, _, address string) (net.Conn, error) {
		// Without both parts, the service is empty, and no number.
		host, service, _ := net.SplitHostPort(address)

		number, err := strconv.ParseUint(service, 10, 16)
		if err != nil {
			return nil, fmt.Errorf("dial %q: %w", address, err)
		}

		conn, err := dial(ctx, host, uint16(number))
		if denied, ok := errors.AsType[*network.DeniedError](err); ok {
			return nil, &port.ModelAddressError{Name: host, Kind: denied.Kind}
		}

		if err != nil {
			return nil, err //nolint:wrapcheck // Has the address.
		}

		return conn, nil
	}}
}
