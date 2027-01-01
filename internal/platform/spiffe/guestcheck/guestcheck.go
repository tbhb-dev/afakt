// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package guestcheck is how a workload's guest knows its host: "The guest's files" and "The guest's check" of
// RFC 0023. Two files that aren't secret say which authorities the guest trusts and which SPIFFE ID the host has to
// show. The guest has no key, and shows no certificate.
//
// The guest's program links this package, so it takes from go-spiffe only what checks certificates.
package guestcheck

import (
	"bytes"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/spiffe/go-spiffe/v2/bundle/x509bundle"
	"github.com/spiffe/go-spiffe/v2/spiffeid"
	"github.com/spiffe/go-spiffe/v2/spiffetls/tlsconfig"
	"github.com/spiffe/go-spiffe/v2/svid/x509svid"
)

// The boot files, in one folder.
const (
	AuthoritiesFile = "authorities.pem" // the certificates of the authorities, in PEM
	// WorkloadIDFile has the ID that the host has to show, on one line with its newline, so that a file that was cut
	// off doesn't pass.
	WorkloadIDFile = "workload-id"
)

// maxFile is the most that either file has: one page of the guest's folder in memory.
const maxFile = 4 << 10

var (
	errLarge       = errors.New("larger than 4 KiB")
	errAuthorities = errors.New("not certificates of authorities in PEM, and nothing else")
	errWorkload    = errors.New("not spiffe://DOMAIN/workload/ID")
	errHost        = errors.New("not the host of this workload")
)

// Host is what the guest knows of its host. Make one with [Read] or [Parse].
type Host struct {
	id          spiffeid.ID
	authorities *x509bundle.Bundle
}

// Read reads the two files in folder. They stay, so that a guest program that starts again finds them.
func Read(folder string) (Host, error) {
	authorities, errOfAuthorities := os.ReadFile(
		filepath.Clean(filepath.Join(folder, AuthoritiesFile)),
	)
	workloadID, errOfID := os.ReadFile(filepath.Clean(filepath.Join(folder, WorkloadIDFile)))

	err := errors.Join(errOfAuthorities, errOfID)
	if err != nil {
		return Host{}, fmt.Errorf("boot files: %w", err)
	}

	return Parse(authorities, workloadID)
}

// Parse checks the content of the two files.
func Parse(authorities, workloadID []byte) (Host, error) {
	wanted, err := parseID(workloadID)
	if err != nil {
		return Host{}, fmt.Errorf("boot files: %s: %w", WorkloadIDFile, err)
	}

	certificates, err := parseAuthorities(authorities)
	if err != nil {
		return Host{}, fmt.Errorf("boot files: %s: %w", AuthoritiesFile, err)
	}

	return Host{wanted, x509bundle.FromX509Authorities(wanted.TrustDomain(), certificates)}, nil
}

func parseID(data []byte) (spiffeid.ID, error) {
	if len(data) > maxFile {
		return spiffeid.ID{}, errLarge
	}

	line, ended := strings.CutSuffix(string(data), "\n")
	if !ended {
		return spiffeid.ID{}, errWorkload
	}

	// A second line, or any space, is no part of an ID.
	parsed, err := spiffeid.FromString(line)
	if err != nil {
		return spiffeid.ID{}, errors.Join(errWorkload, err)
	}

	name, found := strings.CutPrefix(parsed.Path(), "/workload/")
	if !found || strings.Contains(name, "/") {
		return spiffeid.ID{}, errWorkload
	}

	return parsed, nil
}

func parseAuthorities(data []byte) ([]*x509.Certificate, error) {
	if len(data) > maxFile {
		return nil, errLarge
	}

	var certificates []*x509.Certificate

	for len(data) != 0 {
		block, rest := pem.Decode(data)
		// Decode skips what it can't read, so the block has to be exactly what it took.
		if block == nil || block.Type != "CERTIFICATE" || len(block.Headers) != 0 ||
			!bytes.Equal(pem.EncodeToMemory(block), data[:len(data)-len(rest)]) {
			return nil, errAuthorities
		}

		certificate, err := x509.ParseCertificate(block.Bytes)
		if err != nil || !certificate.IsCA {
			return nil, errors.Join(errAuthorities, err)
		}

		certificates, data = append(certificates, certificate), rest
	}

	if len(certificates) == 0 {
		return nil, errAuthorities
	}

	return certificates, nil
}

// ClientConfig is the guest's end of the TLS handshake with its host. It accepts only a certificate that one of the
// authorities signed and that has exactly the workload's ID, and it shows none.
func (h Host) ClientConfig() *tls.Config {
	config := new(tls.Config)
	config.MinVersion, config.SessionTicketsDisabled = tls.VersionTLS13, true
	config.NextProtos = []string{"h2"}
	// The library turns off Go's check of a name, because the host has an ID instead. Its own check of the
	// certificate takes the guest's clock, so verify takes its place.
	tlsconfig.HookTLSClientConfig(config, h.authorities, tlsconfig.AuthorizeID(h.id))
	config.VerifyPeerCertificate = nil
	config.VerifyConnection = func(state tls.ConnectionState) error {
		return h.verify(state.PeerCertificates)
	}

	return config
}

func (h Host) verify(certificates []*x509.Certificate) error {
	if len(certificates) == 0 {
		return errHost
	}

	// The guest's clock is wrong until the host sets it, over this connection. So the time is the certificate's own
	// start, and an end doesn't count.
	shown, _, err := x509svid.Verify(
		certificates,
		h.authorities,
		x509svid.WithTime(certificates[0].NotBefore),
	)
	if err != nil {
		return errors.Join(errHost, err)
	}

	if shown != h.id {
		return fmt.Errorf("%w: it has the ID %s", errHost, shown)
	}

	return nil
}
