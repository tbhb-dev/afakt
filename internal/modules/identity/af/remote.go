// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package af connects the identity module to the af command.
package af

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"

	"go.tbhb.dev/afakt/internal/modules/identity/internal/adapters/afstate"
	"go.tbhb.dev/afakt/internal/platform/cli"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/folders"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/secretstore/host"
	"go.tbhb.dev/afakt/internal/platform/spiffe"
	sdk "go.tbhb.dev/afakt/sdk/go"
)

// Remote returns a reader of the saved sign-in for commands that call the server.
func Remote(ctx context.Context, lookup folders.Lookup) func() (sdk.Config, error) {
	return func() (sdk.Config, error) {
		folder, err := afstate.Folder(lookup)
		if err != nil {
			return sdk.Config{}, err
		}

		return LoadRemote(ctx, folder)
	}
}

// LoadRemote reads the sign-in in folder and prepares the TLS client.
func LoadRemote(ctx context.Context, folder string) (sdk.Config, error) {
	var config sdk.Config

	saved, key, err := afstate.New(folder, host.New()).Load(ctx)
	if err != nil {
		return config, err
	}

	// Load has checked the bundle and certificate, including that the key fits.
	domain, _ := spiffe.ParseTrustDomain(saved.TrustDomain)
	bundle, _ := spiffe.ParseBundle(domain, saved.TrustBundle)
	block, _ := pem.Decode([]byte(saved.Certificate))

	if block == nil {
		return config, cli.NewCodeError("broken-sign-in", "The saved sign-in is broken.")
	}

	leaf, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return config, cli.NewCodeError("broken-sign-in", "The saved sign-in is broken.")
	}

	certificate := new(tls.Certificate)
	certificate.Certificate = [][]byte{leaf.Raw}
	certificate.PrivateKey = key.Reveal()
	certificate.Leaf = leaf

	config.Address = saved.Address
	config.TLS = spiffe.ClientConfig(func() spiffe.Bundle { return bundle },
		func() (*tls.Certificate, error) { return certificate, nil })

	return config, nil
}
