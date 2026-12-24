// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package guestconn

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

// errTLS marks a case that TLS itself must refuse, before any later check.
var errTLS = errors.New("refused by TLS")

// errortype has to know how the type is used.
var _ error = (*tls.CertificateVerificationError)(nil)

// refused reports whether err is the refusal that want names.
func refused(err, want error) bool {
	if errors.Is(want, errTLS) {
		return err != nil && !errors.Is(err, ErrNegotiation) &&
			strings.Contains(err.Error(), "TLS: ")
	}

	return errors.Is(err, want)
}

func tls12(c *tls.Config)     { c.MinVersion, c.MaxVersion = tls.VersionTLS12, tls.VersionTLS12 }
func classical(c *tls.Config) { c.CurvePreferences = []tls.CurveID{tls.X25519} }
func noALPN(c *tls.Config)    { c.NextProtos = nil }
func unchanged(*tls.Config)   {}

// must stops a helper that can't build its fixture. It panics, because
// nilaway doesn't see that t.Fatal ends a test.
func must[T any](value T, err error) T { //nolint:ireturn // The caller's own type.
	if err != nil {
		panic(err)
	}

	return value
}

// pair returns both ends of a loopback connection.
func pair(t *testing.T) (net.Conn, net.Conn) {
	t.Helper()

	listener := must(new(net.ListenConfig).Listen(t.Context(), "tcp", "127.0.0.1:0"))

	client := must(new(net.Dialer).DialContext(t.Context(), "tcp", listener.Addr().String()))
	server := must(listener.Accept())

	t.Cleanup(func() { _, _, _ = listener.Close(), client.Close(), server.Close() })

	return client, server
}

func check(t *testing.T, err error) {
	t.Helper()

	if err != nil {
		t.Fatal(err)
	}
}

func credentials(t *testing.T) (*Host, Guest) {
	t.Helper()

	host, guest, err := New()
	if err != nil {
		panic(err)
	}

	return host, guest
}

func accept(ctx context.Context, host *Host, conn net.Conn) <-chan error {
	done := make(chan error, 1)

	go func() {
		_, err := host.Accept(ctx, conn)
		done <- err
	}()

	return done
}

func keyPair(guest Guest) tls.Certificate {
	return must(tls.X509KeyPair(guest.ClientCertificate, guest.ClientKey))
}

// guestConfig is the guest's TLS settings written out by hand.
func guestConfig(guest Guest) *tls.Config {
	var config tls.Config

	config.MinVersion = tls.VersionTLS13
	config.NextProtos = []string{"h2"}
	config.RootCAs = x509.NewCertPool()
	config.RootCAs.AddCert(must(x509.ParseCertificate(guest.HostCertificate)))
	config.ServerName = "guestconn.afakt.internal"
	config.Certificates = []tls.Certificate{keyPair(guest)}

	return &config
}

// TestHostRefusesSettings weakens one TLS setting of an honest guest.
func TestHostRefusesSettings(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		weaken func(*tls.Config)
		want   error
	}{
		"honest":         {unchanged, nil},
		"TLS 1.2":        {tls12, errTLS},
		"classical only": {classical, ErrNegotiation},
		"no ALPN":        {noALPN, ErrNegotiation},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			host, guest := credentials(t)
			client, server := pair(t)
			done := accept(t.Context(), host, server)
			config := guestConfig(guest)
			test.weaken(config)
			_ = tls.Client(client, config).HandshakeContext(t.Context())

			err := <-done
			if !refused(err, test.want) {
				t.Fatalf("host: %v, want %v", err, test.want)
			}
		})
	}
}

// certify makes a client certificate for key that signer signs, and that names
// parent as its issuer. Without a parent, it's self-signed.
func certify(parent *x509.Certificate, key, signer *ecdsa.PrivateKey) *tls.Certificate {
	var template x509.Certificate

	template.Subject.CommonName = "guest.afakt.internal"
	template.KeyUsage = x509.KeyUsageDigitalSignature
	template.ExtKeyUsage = []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth}
	template.NotBefore = time.Now().Add(-time.Hour)
	template.NotAfter = time.Now().Add(time.Hour)

	if parent == nil {
		parent = &template
	}

	der := must(x509.CreateCertificate(rand.Reader, &template, parent, &key.PublicKey, signer))
	certificate := new(tls.Certificate)
	certificate.Certificate = [][]byte{der}
	certificate.PrivateKey = key

	return certificate
}

func unverified(err error) bool {
	_, ok := errors.AsType[*tls.CertificateVerificationError](err)

	return ok
}

// present does the guest's handshake with certificate, or with none. Left to
// itself, a TLS client sends only a certificate from an issuer that the server
// names, so this overrides its choice.
func present(
	t *testing.T, conn net.Conn, guest Guest, certificate *tls.Certificate,
) *tls.Conn {
	t.Helper()

	config := guestConfig(guest)
	config.Certificates = nil

	if certificate != nil {
		config.GetClientCertificate = func(*tls.CertificateRequestInfo) (*tls.Certificate, error) {
			return certificate, nil
		}
	}

	secured := tls.Client(conn, config)
	check(t, secured.HandshakeContext(t.Context()))

	return secured
}

func TestHostTakesOnlyItsGuest(t *testing.T) {
	t.Parallel()

	host, guest := credentials(t)
	_, other := credentials(t)
	own, others := keyPair(guest), keyPair(other)

	key, ok := own.PrivateKey.(*ecdsa.PrivateKey)
	if !ok {
		t.Fatalf("key: %T", own.PrivateKey)
	}

	fresh := must(ecdsa.GenerateKey(elliptic.P256(), rand.Reader))
	taken := func(err error) bool { return err == nil }
	missing := func(err error) bool {
		return err != nil && strings.Contains(err.Error(), "didn't provide a certificate")
	}

	for name, test := range map[string]struct {
		certificate *tls.Certificate // nil is none
		want        func(error) bool
	}{
		"the right one":                {&own, taken},
		"none":                         {nil, missing},
		"another workload's":           {&others, unverified},
		"the same key, certified anew": {certify(nil, key, key), unverified},
		"a key that the guest's certificate certified": {
			certify(own.Leaf, fresh, key), unverified,
		},
		"the host's own": {&host.certificate, unverified},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			client, server := pair(t)
			done := accept(t.Context(), host, server)
			secured := present(t, client, guest, test.certificate)

			err := <-done
			if !test.want(err) {
				t.Fatalf("host: %v", err)
			}

			if name == "none" {
				_, err = secured.Read(make([]byte, 1))
				if err == nil || err.Error() != "remote error: tls: certificate required" {
					t.Errorf("guest: %v", err)
				}
			}
		})
	}
}

func TestGuestRefusesHost(t *testing.T) {
	t.Parallel()

	// A host written out by hand, with the real host's key.
	host, guest := credentials(t)
	other, _ := credentials(t)

	impostor := func(c *tls.Config) { c.Certificates = []tls.Certificate{other.certificate} }

	cases := map[string]struct {
		weaken func(*tls.Config)
		want   error
	}{
		"honest":            {unchanged, nil},
		"TLS 1.2":           {tls12, errTLS},
		"wrong certificate": {impostor, errTLS},
	}
	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			var config tls.Config

			config.MinVersion = tls.VersionTLS13
			config.Certificates = []tls.Certificate{host.certificate}
			config.NextProtos = []string{"h2"}
			test.weaken(&config)

			client, server := pair(t)

			go func() { _ = tls.Server(server, &config).HandshakeContext(t.Context()) }()

			_, err := guest.Connect(t.Context(), client)
			if !refused(err, test.want) {
				t.Fatalf("guest: %v, want %v", err, test.want)
			}
		})
	}
}

func TestStalledPeer(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		host, guest := credentials(t)
		start := time.Now()
		// One guest says nothing, and so does one host.
		silent, silentServer := net.Pipe()
		silentDone := accept(t.Context(), host, silentServer)
		waiting, _ := net.Pipe()
		waitingDone := make(chan error, 1)

		go func() {
			_, err := guest.Connect(t.Context(), waiting)
			waitingDone <- err
		}()

		client, server := net.Pipe()
		honest := accept(t.Context(), host, server)
		must(guest.Connect(t.Context(), client))
		check(t, <-honest)

		if waited := time.Since(start); waited != 0 {
			t.Errorf("the honest guest waited %v", waited)
		}

		for _, done := range []<-chan error{silentDone, waitingDone} {
			err, took := <-done, time.Since(start)
			if took != 4*time.Second || !errors.Is(err, context.DeadlineExceeded) {
				t.Errorf("stalled peer ended after %v: %v", took, err)
			}
		}

		_, err := silent.Read(make([]byte, 1))
		if !errors.Is(err, io.EOF) {
			t.Errorf("stalled connection wasn't closed: %v", err)
		}
	})
}

func TestBrokenBootFiles(t *testing.T) {
	t.Parallel()

	half := func(data []byte) []byte { return data[:len(data)/2] }
	// A whole PEM block around half a key, so that the key's parser runs.
	cut := func(key PrivateKey) PrivateKey {
		block, _ := pem.Decode(key)
		block.Bytes = half(block.Bytes)

		return pem.EncodeToMemory(block)
	}

	for name, damage := range map[string]func(*Guest){
		"host certificate": func(g *Guest) { g.HostCertificate = half(g.HostCertificate) },
		"two host certificates": func(g *Guest) {
			g.HostCertificate = append(g.HostCertificate, g.HostCertificate...)
		},
		"client certificate": func(g *Guest) { g.ClientCertificate = half(g.ClientCertificate) },
		"client key":         func(g *Guest) { g.ClientKey = cut(g.ClientKey) },
		"half a client key":  func(g *Guest) { g.ClientKey = half(g.ClientKey) },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			_, guest := credentials(t)
			block, _ := pem.Decode(guest.ClientKey)
			damage(&guest)

			client, server := pair(t)

			_, err := guest.Connect(t.Context(), client)
			if err == nil {
				t.Fatal("connected with broken boot files")
			}

			// Neither the DER nor the base64 of any part of the key.
			encoded := base64.StdEncoding.EncodeToString(block.Bytes)
			for _, secret := range []string{string(block.Bytes[40:60]), encoded[40:60]} {
				if strings.Contains(err.Error(), secret) {
					t.Errorf("the error holds the key: %v", err)
				}
			}

			_, err = server.Read(make([]byte, 1))
			if !errors.Is(err, io.EOF) {
				t.Errorf("connection wasn't closed: %v", err)
			}
		})
	}
}

func TestPrivateKeyIsMasked(t *testing.T) {
	t.Parallel()

	_, guest := credentials(t)
	verb := func(format string) func(any) string {
		return func(value any) string { return fmt.Sprintf(format, value) }
	}
	logged := func(handler func(io.Writer) slog.Handler) func(any) string {
		return func(value any) string {
			var out strings.Builder

			slog.New(handler(&out)).Info("boot", "value", value)

			return out.String()
		}
	}
	text := func(w io.Writer) slog.Handler { return slog.NewTextHandler(w, nil) }
	structured := func(w io.Writer) slog.Handler { return slog.NewJSONHandler(w, nil) }

	for name, show := range map[string]func(any) string{
		"%v": verb("%v"), "%+v": verb("%+v"), "%#v": verb("%#v"), "%s": verb("%s"),
		"%q": verb("%q"), "%x": verb("%x"), "%d": verb("%d"),
		"slog text": logged(text), "slog JSON": logged(structured),
		"JSON": func(value any) string { return string(must(json.Marshal(value))) },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			// The middle of the key as it shows without a mask. Its start is
			// the same as the certificate's.
			bare := show([]byte(guest.ClientKey))
			secret := bare[len(bare)/2 : len(bare)/2+24]

			for what, value := range map[string]any{"key": guest.ClientKey, "guest": guest} {
				out := show(value)
				if !strings.Contains(out, "[guest private key]") || strings.Contains(out, secret) {
					t.Errorf("%s shows as %s", what, out)
				}
			}
		})
	}
}
