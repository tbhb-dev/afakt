// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build unix

package host

import (
	"crypto/x509"
	"errors"
	"fmt"
)

var errNoRoots = errors.New("the list of certificate authorities is empty")

// loadRoots reads the authorities that the proxy trusts, while it can still read them. The program has a list built
// in, which then takes the place of the host's.
func loadRoots() error {
	pool, err := x509.SystemCertPool()
	if err != nil {
		return fmt.Errorf("load the certificate authorities: %w", err)
	}

	if pool.Equal(x509.NewCertPool()) {
		return errNoRoots
	}

	return nil
}
