// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package supervisor

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
)

// certificatePEM is the type of a certificate's block.
const certificatePEM = "CERTIFICATE"

// standInModels takes the place of the model proxy of the module models, so that a test here runs one module (M42). It
// ends the encryption of the connections to api.github.com alone, and has that host's handler answer them. It takes no
// model request. It dials the site that it serves them on.
type standInModels struct {
	fixtureDialer

	site      *httptest.Server
	authority []byte
}

// newStandInModels takes the hosts that get a credential, as the model proxy does.
func newStandInModels(hosts map[string]http.Handler) (*standInModels, error) {
	identity, err := newCertificate("api.github.com", x509.ExtKeyUsageServerAuth)
	if err != nil {
		return nil, err
	}

	handler, found := hosts["api.github.com"]
	if !found {
		handler = http.NotFoundHandler()
	}

	site := httptest.NewUnstartedServer(handler)
	site.TLS = new(tls.Config)
	site.TLS.MinVersion, site.TLS.Certificates = tls.VersionTLS13, []tls.Certificate{identity}
	site.StartTLS()

	return &standInModels{
		address: site.Listener.Addr().String(),
		site:    site,
		authority: pem.EncodeToMemory(
			&pem.Block{Type: certificatePEM, Headers: nil, Bytes: identity.Certificate[0]},
		),
	}, nil
}

// ModelHosts has none.
func (*standInModels) ModelHosts() []string { return nil }

// CertificatePEM is the certificate that the guest has to trust.
func (m *standInModels) CertificatePEM() []byte { return m.authority }

// Run serves until ctx ends.
func (m *standInModels) Run(ctx context.Context) error {
	<-ctx.Done()
	m.site.Close()

	return nil
}
