// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package guestcheck_test

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"io/fs"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/platform/spiffe/guestcheck"
)

const (
	domain     = "spiffe://prod.example.com"
	workloadID = domain + "/workload/workload_01made0up"
)

// issuer is a certificate with its key.
type issuer struct {
	certificate *x509.Certificate
	key         *ecdsa.PrivateKey
}

// issue makes a certificate that by signs, or that signs itself without one.
func issue(t testing.TB, template *x509.Certificate, by *issuer, ids ...string) *issuer {
	t.Helper()

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}

	for _, id := range ids {
		uri, err := url.Parse(id)
		if err != nil {
			t.Fatal(err)
		}

		template.URIs = append(template.URIs, uri)
	}

	template.BasicConstraintsValid = true

	parent, signer := template, key
	if by != nil {
		parent, signer = by.certificate, by.key
	}

	der, err := x509.CreateCertificate(rand.Reader, template, parent, &key.PublicKey, signer)
	if err != nil {
		t.Fatal(err)
	}

	certificate, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}

	return &issuer{certificate, key}
}

func authority(t testing.TB) *issuer {
	t.Helper()

	var template x509.Certificate

	template.Subject = pkix.Name{CommonName: "made-up authority"}
	template.IsCA, template.KeyUsage = true, x509.KeyUsageCertSign
	// Wide, so that each certificate below starts while it's valid.
	template.NotBefore, template.NotAfter = time.Unix(0, 0), time.Now().AddDate(200, 0, 0)

	return issue(t, &template, nil, domain)
}

// server is a certificate for a TLS server with these IDs, valid from start for an hour.
func server(t testing.TB, by *issuer, start time.Time, ids ...string) *issuer {
	t.Helper()

	var template x509.Certificate

	template.KeyUsage = x509.KeyUsageDigitalSignature
	template.ExtKeyUsage = []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}
	template.NotBefore, template.NotAfter = start, start.Add(time.Hour)

	return issue(t, &template, by, ids...)
}

func encode(certificates ...*issuer) []byte {
	out := []byte{}

	for _, one := range certificates {
		out = append(out, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Headers: nil, Bytes: one.certificate.Raw})...)
	}

	return out
}

func parse(t testing.TB, authorities []byte, id string) guestcheck.Host {
	t.Helper()

	host, err := guestcheck.Parse(authorities, []byte(id+"\n"))
	if err != nil {
		t.Fatal(err)
	}

	return host
}

// connection is the two ends of a connection over this computer's loopback. Unlike a pipe, it takes what an end sends
// after the other end has given up.
func connection(t *testing.T) (net.Conn, net.Conn) {
	t.Helper()

	var (
		config net.ListenConfig
		dialer net.Dialer
	)

	listener, err := config.Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil || listener == nil {
		t.Fatal(err)

		return nil, nil
	}

	defer func() { _ = listener.Close() }()

	guestEnd, err := dialer.DialContext(t.Context(), "tcp", listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}

	hostEnd, err := listener.Accept()
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _, _ = hostEnd.Close(), guestEnd.Close() })

	return hostEnd, guestEnd
}

// handshake is the guest's handshake with a host that shows this certificate. It returns the guest's error.
func handshake(t *testing.T, host guestcheck.Host, shown *issuer) error {
	t.Helper()

	hostEnd, guestEnd := connection(t)

	var config tls.Config

	config.MinVersion, config.NextProtos = tls.VersionTLS13, []string{"h2"}
	config.Certificates = []tls.Certificate{{Certificate: [][]byte{shown.certificate.Raw}, PrivateKey: shown.key}}
	// It asks for one, to see that the guest has none to show.
	config.ClientAuth = tls.RequestClientCert

	served := tls.Server(hostEnd, &config)
	done := make(chan int, 1)

	go func() {
		_ = served.HandshakeContext(t.Context())
		done <- len(served.ConnectionState().PeerCertificates)
	}()

	err := tls.Client(guestEnd, host.ClientConfig()).HandshakeContext(t.Context())

	if shows := <-done; shows != 0 {
		t.Errorf("the guest showed %d certificates", shows)
	}

	return err
}

// Requirement 01mb5g7km2fm9s1apprgt9hsjj, other-certificate.
// Safety: a guest talks to no host but its own.
func TestOnlyTheHostOfTheWorkload(t *testing.T) {
	t.Parallel()

	ours, other := authority(t), authority(t)
	host := parse(t, encode(ours), workloadID)
	now := time.Now()

	err := handshake(t, host, server(t, ours, now, workloadID))
	if err != nil {
		t.Fatal("the host of this workload:", err)
	}

	for name, shown := range map[string]*issuer{
		"another workload":             server(t, ours, now, domain+"/workload/workload_02made0up"),
		"another authority":            server(t, other, now, workloadID),
		"the server":                   server(t, ours, now, domain+"/server"),
		"a worker":                     server(t, ours, now, domain+"/worker/worker_01made0up"),
		"two IDs":                      server(t, ours, now, workloadID, domain+"/server"),
		"a longer path":                server(t, ours, now, workloadID+"/launch/1"),
		"another trust domain":         server(t, ours, now, "spiffe://elsewhere/workload/workload_01made0up"),
		"no ID":                        server(t, ours, now),
		"the authority's own":          ours,
		"one that signs itself":        server(t, nil, now, workloadID),
		"an authority with the ID":     certificateAuthority(t, ours, now, workloadID),
		"signed by a workload":         server(t, server(t, ours, now, workloadID), now, workloadID),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			if handshake(t, host, shown) == nil {
				t.Error("the guest accepted it")
			}
		})
	}
}

// certificateAuthority is a certificate that can sign others, with a workload's ID.
func certificateAuthority(t *testing.T, by *issuer, start time.Time, id string) *issuer {
	t.Helper()

	var template x509.Certificate

	template.IsCA, template.KeyUsage = true, x509.KeyUsageCertSign|x509.KeyUsageDigitalSignature
	template.NotBefore, template.NotAfter = start, start.Add(time.Hour)

	return issue(t, &template, by, id)
}

// Requirement 01mb5g7p7gfrqvchs6japjwd5y, clock-off.
// Safety: a wrong clock in the guest stops no boot. The test can't set this computer's clock, so each certificate is
// as far from it as the guest's clock would be from the certificate.
func TestAWrongClock(t *testing.T) {
	t.Parallel()

	ours := authority(t)
	host := parse(t, encode(ours), workloadID)
	now := time.Now()

	for name, start := range map[string]time.Time{
		"three hours behind":       now.Add(3 * time.Hour),
		"in 1970":                  now.Add(now.Sub(time.Unix(0, 0))),
		"after the certificate":    now.Add(-48 * time.Hour),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			err := handshake(t, host, server(t, ours, start, workloadID))
			if err != nil {
				t.Error(err)
			}
		})
	}
}

func TestParse(t *testing.T) {
	t.Parallel()

	ours := authority(t)
	good, id := encode(ours), workloadID+"\n"
	leaf := encode(server(t, ours, time.Now(), workloadID))
	block, _ := pem.Decode(good)
	headed := pem.EncodeToMemory(&pem.Block{Type: block.Type, Headers: map[string]string{"A": "b"}, Bytes: block.Bytes})
	privateKey := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Headers: nil, Bytes: []byte("made up")})
	join := func(parts ...[]byte) []byte { return bytes.Join(parts, nil) }
	large := bytes.Repeat(good, 4<<10/len(good)+1)

	_, err := guestcheck.Parse(join(good, encode(authority(t))), []byte(id))
	if err != nil {
		t.Error("two authorities:", err)
	}

	for name, files := range map[string]struct {
		authorities []byte
		id          string
	}{
		"no authority":           {nil, id},
		"not PEM":                {[]byte("x"), id},
		"DER":                    {ours.certificate.Raw, id},
		"text before":            {join([]byte("x\n"), good), id},
		"text after":             {join(good, []byte("x\n")), id},
		"a broken block before":  {join(good[:40], []byte("\n"), good), id},
		"headers":                {headed, id},
		"a key":                  {join(good, privateKey), id},
		"a certificate of a key": {leaf, id},
		"one that isn't":         {join(good, leaf), id},
		"too large":              {large, id},
		"no ID":                  {good, ""},
		"no newline":             {good, workloadID},
		"two lines":              {good, id + id},
		"an empty line":          {good, id + "\n"},
		"a space":                {good, workloadID + " \n"},
		"a carriage return":      {good, workloadID + "\r\n"},
		"no scheme":              {good, "prod.example.com/workload/a\n"},
		"another scheme":         {good, "https://prod.example.com/workload/a\n"},
		"no domain":              {good, "spiffe:///workload/a\n"},
		"only the domain":        {good, domain + "\n"},
		"the server":             {good, domain + "/server\n"},
		"a worker":               {good, domain + "/worker/a\n"},
		"no name":                {good, domain + "/workload\n"},
		"an empty name":          {good, domain + "/workload/\n"},
		"two parts":              {good, domain + "/workload/a/b\n"},
		"a part before":          {good, domain + "/a/workload/b\n"},
		"a large ID":             {good, domain + "/workload/" + strings.Repeat("a", 4<<10) + "\n"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			_, err := guestcheck.Parse(files.authorities, []byte(files.id))
			if err == nil {
				t.Error("it counts as good")
			}
		})
	}
}

// Safety: a file that was cut off doesn't count as a good one.
func TestHalfAFile(t *testing.T) {
	t.Parallel()

	good, id := encode(authority(t)), []byte(workloadID+"\n")

	for length := range len(good) {
		_, err := guestcheck.Parse(good[:length], id)
		if err == nil {
			t.Errorf("%d of %d bytes of the authorities", length, len(good))
		}
	}

	for length := range len(id) {
		_, err := guestcheck.Parse(good, id[:length])
		if err == nil {
			t.Errorf("%d of %d bytes of the ID", length, len(id))
		}
	}
}

func TestRead(t *testing.T) {
	t.Parallel()

	ours := authority(t)
	files := map[string][]byte{
		guestcheck.AuthoritiesFile: encode(ours), guestcheck.WorkloadIDFile: []byte(workloadID + "\n"),
	}

	for _, missing := range []string{"", guestcheck.AuthoritiesFile, guestcheck.WorkloadIDFile} {
		folder := t.TempDir()

		for name, data := range files {
			if name == missing {
				continue
			}

			err := os.WriteFile(filepath.Join(folder, name), data, 0o600)
			if err != nil {
				t.Fatal(err)
			}
		}

		host, err := guestcheck.Read(folder)
		if missing != "" {
			if !errors.Is(err, fs.ErrNotExist) || !strings.Contains(err.Error(), missing) {
				t.Errorf("without %s: %v", missing, err)
			}

			continue
		}

		if err != nil {
			t.Fatal(err)
		}

		err = handshake(t, host, server(t, ours, time.Now(), workloadID))
		if err != nil {
			t.Error(err)
		}

		// The files stay for a guest program that starts again.
		_, err = guestcheck.Read(folder)
		if err != nil {
			t.Error("a second read:", err)
		}
	}
}

// Whatever Parse accepts as the authorities is certificates of authorities, and nothing else.
func FuzzAuthorities(f *testing.F) {
	good := encode(authority(f))

	f.Add(good)
	f.Add(append(bytes.Clone(good), good...))
	f.Add(good[:len(good)/2])
	f.Add([]byte("-----BEGIN CERTIFICATE-----\n"))

	f.Fuzz(func(t *testing.T, authorities []byte) {
		_, err := guestcheck.Parse(authorities, []byte(workloadID+"\n"))
		if err != nil {
			return
		}

		var rebuilt []byte

		for rest := authorities; len(rest) != 0; {
			var block *pem.Block

			block, rest = pem.Decode(rest)
			if block == nil {
				t.Fatalf("authorities of %q", authorities)

				return
			}

			certificate, err := x509.ParseCertificate(block.Bytes)
			if err != nil || !certificate.IsCA {
				t.Fatalf("not an authority in %q", authorities)
			}

			rebuilt = append(rebuilt, pem.EncodeToMemory(block)...)
		}

		if len(rebuilt) == 0 || len(rebuilt) > 4<<10 || !bytes.Equal(rebuilt, authorities) {
			t.Fatalf("more than certificates in a page: %q", authorities)
		}
	})
}

// Whatever Parse accepts as the ID is one line with the ID of one workload.
func FuzzWorkloadID(f *testing.F) {
	good := encode(authority(f))

	for _, id := range []string{workloadID + "\n", workloadID, domain + "/workload/a/b\n", domain + "/server\n"} {
		f.Add([]byte(id))
	}

	f.Fuzz(func(t *testing.T, workload []byte) {
		_, err := guestcheck.Parse(good, workload)
		if err != nil {
			return
		}

		line, ended := strings.CutSuffix(string(workload), "\n")

		uri, err := url.Parse(line)
		if err != nil {
			t.Fatalf("an ID of %q", workload)

			return
		}

		if len(workload) > 4<<10 || !ended || strings.ContainsAny(line, " \r\n?#%@") || uri.Scheme != "spiffe" ||
			uri.Host == "" || strings.Count(uri.Path, "/") != 2 || !strings.HasPrefix(uri.Path, "/workload/") {
			t.Fatalf("an ID of %q", workload)
		}
	})
}
