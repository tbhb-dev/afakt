// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package supervisor

// Points 2, 4, 5, and 6 of "What must never happen" for a running supervisor renewing its tokens.

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/vmprovider"
	"go.tbhb.dev/afakt/internal/platform/serverlink/serverlinktest"
)

func startGitHubFixture(t *testing.T) (*httptest.Server, *x509.CertPool, *atomic.Int64) {
	t.Helper()

	var hits atomic.Int64

	github := httptest.NewUnstartedServer(
		http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			if request.Header.Get("Authorization") != "Bearer "+testToken {
				writer.WriteHeader(http.StatusForbidden)

				return
			}

			hits.Add(1)

			_, _ = io.WriteString(writer, "ok\n")
		}),
	)

	tlsConfig := new(tls.Config)
	tlsConfig.MinVersion = tls.VersionTLS12
	tlsConfig.Certificates = []tls.Certificate{
		certificate(t, fixtureGitHubHost, x509.ExtKeyUsageServerAuth),
	}
	github.TLS = tlsConfig
	github.StartTLS()
	t.Cleanup(github.Close)

	roots := x509.NewCertPool()
	roots.AddCert(github.Certificate())

	return github, roots, &hits
}

func assertEndedWithoutGrace(
	t *testing.T,
	inst *liveInstance,
	provider vmprovider.Provider,
	workloadID string,
	wantErr error,
	wantReason string,
) workloads.Folder {
	t.Helper()

	if !inst.vmDestroyed.Load() || inst.vmSaved.Load() {
		t.Fatalf(
			"vmDestroyed=%v vmSaved=%v, want true/false",
			inst.vmDestroyed.Load(),
			inst.vmSaved.Load(),
		)
	}

	if !errors.Is(inst.session.Err(), wantErr) {
		t.Fatalf("session err = %v, want %v", inst.session.Err(), wantErr)
	}

	select {
	case <-inst.session.proxy.done:
	default:
		t.Fatalf("proxy still running after %s", wantReason)
	}

	folder := findFolder(t, provider, workloadID)
	if folder.Cause == nil || folder.Cause.Reason != wantReason || folder.Cause.Grace != 0 {
		t.Fatalf("cause = %+v, want %s with zero grace", folder.Cause, wantReason)
	}

	return folder
}

// Point 2: once the server ends an instance, the next renewal kills the proxy so no
// request with a credential leaves it, destroys the VM without grace, and records why.
func TestEndedInstanceStopsCredentialsAndVM(t *testing.T) {
	t.Parallel()

	clock := serverlinktest.NewClock()
	server := newLiveServer(t, clock)
	provider := newLiveProvider(t, t.TempDir())
	github, roots, hits := startGitHubFixture(t)

	creds := []workloads.Credential{{
		Name: "githubPersonalAccessToken", Kind: workloads.GitHubTokenKind,
		Token: workloads.NewCredentialToken(testToken),
		Placeholder: &workloads.IssuedPlaceholder{
			EnvNames: []string{"GH_TOKEN"}, Value: "placeholder",
		},
	}}

	const workloadID = "01kd2y8m3zf5s9q7v4x6n0t1c2"

	inst := startLiveWith(t, server, provider, workloadID, liveOptions{
		outside: fixtureDialer{address: github.Listener.Addr().String()},
		roots:   roots, creds: creds,
	})
	inst.checkLLMWhile(clock, workloadID)

	created := <-inst.fixture.guest.created
	status, body := inst.fixture.request(t.Context(), created.CACertificate, fixtureGitHubHost)

	if status != http.StatusOK || body != "ok\n" || hits.Load() != 1 {
		t.Fatalf("before end: status=%d body=%q hits=%d", status, body, hits.Load())
	}

	server.endWorkload(workloadID)
	waitStopped(t, inst.stopped, clock, 2*time.Second)

	assertEndedWithoutGrace(
		t, inst, provider, workloadID, ErrInstanceEnded, workloads.InstanceEndedReason,
	)

	// No credentialed request can leave the proxy after the end.
	tryEndedGuestRequest(t, inst, created.CACertificate)

	if hits.Load() != 1 {
		t.Fatalf("github hits after end = %d, want 1", hits.Load())
	}
}

// Point 4: when the server stays away until the supervisor's token runs out, the proxy
// and machine end once, with the reason recorded where the worker reads it.
func TestExpiredTokenEndsProxyAndMachineOnce(t *testing.T) {
	t.Parallel()

	clock := serverlinktest.NewClock()
	server := newLiveServer(t, clock)
	provider := newLiveProvider(t, t.TempDir())

	const workloadID = "01kd2y8m3zf5s9q7v4x6n0t1c4"

	inst := startLiveInstance(t, server, provider, workloadID)
	inst.checkLLMWhile(clock, workloadID)

	server.stop()
	waitStopped(t, inst.stopped, clock, time.Minute)

	folder := assertEndedWithoutGrace(
		t, inst, provider, workloadID, errTokenExpired, workloads.TokenExpiredReason,
	)

	if got := strings.Count(inst.supLog.String(), errTokenExpired.Error()); got != 1 {
		t.Fatalf("expiry logged %d times, want 1: %q", got, inst.supLog.String())
	}

	if result, ok := folder.Result(); !ok || result.Reason != workloads.TokenExpiredReason {
		t.Fatalf("result = %+v (ok=%v), want reason %s", result, ok, workloads.TokenExpiredReason)
	}
}

// Point 5: a stop over the real control socket during an open renewal does not wait for
// the renewal request to finish or time out.
func TestStopNeverWaitsForOpenRenewal(t *testing.T) {
	t.Parallel()

	clock := serverlinktest.NewClock()
	server := newLiveServer(t, clock)
	provider := newLiveProvider(t, t.TempDir())
	t.Cleanup(func() { close(server.release) })

	base := startLiveInstance(t, server, provider, "01kd2y8m3zf5s9q7v4x6n0t1c5")
	base.checkLLMWhile(clock, "01kd2y8m3zf5s9q7v4x6n0t1c5")

	baseStart := time.Now()

	err := base.stopByControl()
	if err != nil {
		t.Fatalf("baseline stop: %v", err)
	}

	baseline := time.Since(baseStart)

	open := startLiveInstance(t, server, provider, "01kd2y8m3zf5s9q7v4x6n0t1c6")
	open.checkLLMWhile(clock, "01kd2y8m3zf5s9q7v4x6n0t1c6")

	server.holdTokens.Store(true)
	eventually(t, 30*time.Second, func() bool {
		select {
		case <-server.held:
			return true
		default:
			return false
		}
	}, clock)

	openStart := time.Now()

	err = open.stopByControl()
	if err != nil {
		t.Fatalf("stop during open renewal: %v", err)
	}

	during := time.Since(openStart)
	if during > baseline+2*time.Second || during > 3*time.Second {
		t.Fatalf("stop during open renewal took %s (baseline %s)", during, baseline)
	}
}

// Point 6: no issued supervisor token, proxy token, or brokered credential appears in
// any log, error, record, or file of the worker, supervisor, or proxy.
func TestNoTokenInLogsErrorsRecordsOrFiles(t *testing.T) {
	t.Parallel()

	clock := serverlinktest.NewClock()
	server := newLiveServer(t, clock)
	stateDir := t.TempDir()
	provider := newLiveProvider(t, stateDir)

	creds := []workloads.Credential{{
		Name: "githubPersonalAccessToken", Kind: workloads.GitHubTokenKind,
		Token: workloads.NewCredentialToken(testToken),
		Placeholder: &workloads.IssuedPlaceholder{
			EnvNames: []string{"GH_TOKEN"}, Value: "placeholder",
		},
	}}

	ended := startLiveWith(t, server, provider, "01kd2y8m3zf5s9q7v4x6n0t1d1", liveOptions{
		outside: nil, roots: nil, creds: creds,
	})
	ended.checkLLMWhile(clock, "01kd2y8m3zf5s9q7v4x6n0t1d1")
	clock.Advance(4 * time.Minute)
	ended.checkLLMWhile(clock, "01kd2y8m3zf5s9q7v4x6n0t1d1")

	server.endWorkload("01kd2y8m3zf5s9q7v4x6n0t1d1")
	waitStopped(t, ended.stopped, clock, 2*time.Second)

	expired := startLiveInstance(t, server, provider, "01kd2y8m3zf5s9q7v4x6n0t1d2")
	expired.checkLLMWhile(clock, "01kd2y8m3zf5s9q7v4x6n0t1d2")
	server.stop()
	waitStopped(t, expired.stopped, clock, time.Minute)

	secrets := append(server.everyToken(), testToken)
	if len(secrets) < 4 {
		t.Fatalf("expected issued tokens to search for, got %d", len(secrets))
	}

	assertNoSecretInSources(t, server, ended, expired, secrets)
	assertNoSecretInStateDir(t, stateDir, secrets)
}

func assertNoSecretInSources(
	t *testing.T, server *liveServer, ended, expired *liveInstance, secrets []string,
) {
	t.Helper()

	sources := map[string]string{
		"server log":    server.serverLog.String(),
		"ended sup log": ended.supLog.String(),
		"ended proxy":   ended.proxyLog.String(),
		"ended err":     fmt.Sprint(ended.session.Err()),
		"expired sup":   expired.supLog.String(),
		"expired proxy": expired.proxyLog.String(),
		"expired err":   fmt.Sprint(expired.session.Err()),
	}

	for name, text := range sources {
		assertNoSecret(t, name, text, secrets)
	}
}

func assertNoSecretInStateDir(t *testing.T, stateDir string, secrets []string) {
	t.Helper()

	root := os.DirFS(stateDir)

	err := fs.WalkDir(root, ".", func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil || entry.IsDir() {
			return walkErr
		}

		data, readErr := fs.ReadFile(root, path)
		if readErr != nil {
			return fmt.Errorf("read %s: %w", path, readErr)
		}

		assertNoSecret(t, path, string(data), secrets)

		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func waitStopped(
	t *testing.T, stopped <-chan struct{}, clock *serverlinktest.Clock, step time.Duration,
) {
	t.Helper()

	for late := time.Now().Add(patience); time.Now().Before(late); time.Sleep(5 * time.Millisecond) {
		select {
		case <-stopped:
			return
		default:
			clock.Advance(step)
		}
	}

	t.Fatal("instance did not stop in time")
}

func tryEndedGuestRequest(t *testing.T, inst *liveInstance, authority string) {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), 500*time.Millisecond)
	defer cancel()

	program, peer := net.Pipe()
	defer func() { _ = program.Close() }()
	defer func() { _ = peer.Close() }()

	select {
	case inst.fixture.guest.connections <- &testConnection{host: fixtureGitHubHost, guest: peer}:
	case <-ctx.Done():
		return
	}

	roots := x509.NewCertPool()
	roots.AppendCertsFromPEM([]byte(authority))

	tlsConfig := new(tls.Config)
	tlsConfig.RootCAs = roots
	tlsConfig.ServerName = fixtureGitHubHost
	tlsConfig.MinVersion = tls.VersionTLS13

	conn := tls.Client(program, tlsConfig)

	err := conn.HandshakeContext(ctx)
	if err == nil {
		t.Error("guest TLS handshake succeeded after proxy was killed")
	}
}

func assertNoSecret(t *testing.T, where, text string, secrets []string) {
	t.Helper()

	for _, secret := range secrets {
		if secret != "" && strings.Contains(text, secret) {
			t.Errorf("secret leaked in %s", where)
		}
	}
}
