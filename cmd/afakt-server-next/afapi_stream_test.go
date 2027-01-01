// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"net"
	"net/http"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/identity"
	"go.tbhb.dev/afakt/internal/platform/spiffe"
)

const (
	afTestOutputPath  = "/api/v1/workloads/test/instances/test/output/Stdout"
	afTestOutputRoute = "GET " + afTestOutputPath
	certificateExpiry = "certificate expiry"
)

func TestAFOutputEndsWithSignInOrCertificate(t *testing.T) {
	skipWhileCallersAreRefused(t)
	t.Parallel()

	started := make(chan (<-chan struct{}), 1)
	server := newTestServer(t)
	server.afOutput = writeAFOutput(started)

	server.start("--secrets-key-file="+server.key, afOriginFlag,
		afLoopbackFlag, afFreePortFlag)
	origin := "https://" + server.await(afAPIListener)

	for _, end := range []string{"socket deletion", "different key", certificateExpiry} {
		checkAFOutputEnd(t, server, origin, end, started)
	}
}

func writeAFOutput(started chan<- (<-chan struct{})) http.HandlerFunc {
	return func(writer http.ResponseWriter, _ *http.Request) {
		done := make(chan struct{})
		defer close(done)

		started <- done

		// Keep writing until the client's receive window fills. The write has to
		// stop even when the client isn't reading and the handler isn't waiting on
		// its context.
		chunk := make([]byte, remoteAPIBody)
		for {
			_, err := writer.Write(chunk)
			if err != nil {
				return
			}
		}
	}
}

func checkAFOutputEnd(
	t *testing.T, server *testServer, origin, end string, started <-chan (<-chan struct{}),
) {
	t.Helper()

	bundle, certificate := server.loginAF(origin, newKey(t))
	if certificate == nil {
		t.Fatal("login did not return a certificate")

		return
	}

	client := server.client(bundle, certificate)

	defer server.clock.set(0)

	if end == certificateExpiry {
		// Keep a connection whose handshake took place before moving the server clock.
		got := server.askAF(client, http.MethodGet, origin+afWhoamiPath, nil)
		if got.status != http.StatusOK {
			t.Fatalf("prove the connection before moving the clock: %s", got)
		}

		server.clock.set(identity.AFCertificateLifetime - 4*time.Second)
	}

	stop := openAFOutput(t, client, origin, started)
	wait := time.Second

	switch end {
	case "socket deletion":
		server.says(http.MethodDelete, afSessions+"/"+studioAF, http.StatusNoContent)
	case "different key":
		server.loginAF(origin, newKey(t))
	case certificateExpiry:
		wait += afCertificateEnd(certificate).Sub(server.clock.Now())
	}

	select {
	case <-stop:
	case <-time.After(wait):
		t.Fatalf("the output was still writing %s after %s", wait, end)
	}
}

func afCertificateEnd(certificate *tls.Certificate) time.Time {
	leaf, err := x509.ParseCertificate(certificate.Certificate[0])
	if err != nil || leaf == nil {
		panic(err)
	}

	return leaf.NotAfter
}

func openAFOutput(
	t *testing.T, client *http.Client, origin string, started <-chan (<-chan struct{}),
) <-chan struct{} {
	t.Helper()

	request, err := http.NewRequestWithContext(
		t.Context(),
		http.MethodGet,
		origin+afTestOutputPath,
		nil,
	)
	if err != nil || request == nil {
		t.Fatal(err)

		return nil
	}

	response, err := client.Do(request)
	if err != nil || response == nil {
		t.Fatal(err)

		return nil
	}

	t.Cleanup(func() { _ = response.Body.Close() })

	if response.StatusCode != http.StatusOK {
		t.Fatalf("open output: %s", response.Status)
	}

	return <-started
}

func TestAFAPIConnectionLimitsAreIndependent(t *testing.T) {
	skipWhileCallersAreRefused(t)
	t.Parallel()

	server := newTestServer(t)
	server.start(append(server.workerAPIArgs(), afOriginFlag,
		afLoopbackFlag, afFreePortFlag)...)
	address := server.await(afAPIListener)
	member := server.joined("connection-limits")

	for range remoteAPIUnproven {
		idle, err := new(net.Dialer).DialContext(t.Context(), "tcp", address)
		if err != nil {
			t.Fatal(err)
		}

		defer func() { _ = idle.Close() }()
	}

	// One more unproven af connection waits. A fresh connection to each other
	// listener still reaches its own proof check.
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()

	dialer := new(tls.Dialer)
	dialer.Config = spiffe.ClientConfig(func() spiffe.Bundle { return member.token.bundle }, nil)

	connection, err := dialer.DialContext(ctx, "tcp", address)
	if err == nil {
		_ = connection.Close()

		t.Error("the af API admitted a connection beyond its limit")
	}

	workerClient := server.client(member.token.bundle, member.certificate)
	workerClient.Timeout = time.Second

	got := server.askAF(workerClient, http.MethodGet, server.address+whoamiPath, nil)
	if got.status != http.StatusOK {
		t.Errorf("worker API while the af API is full: %s", got)
	}

	workloadClient := server.client(member.token.bundle, nil)
	workloadClient.Timeout = time.Second

	got = server.askAF(workloadClient, http.MethodPost, server.workloads+tokenPath, nil)
	if got.status != http.StatusUnauthorized {
		t.Errorf("workload API while the af API is full: %s", got)
	}
}
