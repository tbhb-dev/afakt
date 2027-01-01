// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"crypto/tls"
	"crypto/x509"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"encoding/pem"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/identity"
	identityaf "go.tbhb.dev/afakt/internal/modules/identity/af"
	"go.tbhb.dev/afakt/internal/platform/atomicfile"
	"go.tbhb.dev/afakt/internal/platform/cli"
	"go.tbhb.dev/afakt/internal/platform/spiffe"
	"go.tbhb.dev/afakt/internal/platform/spiffe/spiffetest"
	sdk "go.tbhb.dev/afakt/sdk/go"
)

const (
	remoteDomain = "af.example.test"
	remoteClient = "test-computer"
)

func saveSignIn(
	t *testing.T, folder, address string, authority *spiffetest.Authority,
	changes ...spiffetest.Change,
) {
	t.Helper()

	key, public := spiffetest.NewKey(t)
	id, err := spiffe.AFID(authority.Domain, remoteClient)
	requireRemote(t, err)
	cert := authority.IssueFor(t, public, []string{id.String()}, changes...)

	block := new(pem.Block)
	block.Type, block.Bytes = "CERTIFICATE", cert.Raw
	bundle, err := authority.Bundle(t).Marshal()
	requireRemote(t, err)

	record, err := json.Marshal(identity.LocalSignIn{
		Address: address, TrustDomain: remoteDomain, TrustBundle: bundle,
		ClientID: remoteClient, Certificate: string(pem.EncodeToMemory(block)), KeyInFile: true,
	})
	requireRemote(t, err)

	secret, err := x509.MarshalPKCS8PrivateKey(key.Reveal())
	requireRemote(t, err)
	requireRemote(t, atomicfile.Replace(filepath.Join(folder, "af.key"), secret))
	requireRemote(t, atomicfile.Replace(filepath.Join(folder, "signin.json"), record))
}

func requireRemote(t *testing.T, err error) {
	t.Helper()

	if err != nil {
		t.Fatal(err)
	}
}

func serveRemote(
	t *testing.T,
	config *tls.Config,
	certificate *tls.Certificate,
	handler http.Handler,
	onConnect ...func(),
) string {
	t.Helper()

	config.Certificates = []tls.Certificate{*certificate}

	server := httptest.NewUnstartedServer(handler)
	if len(onConnect) != 0 {
		server.Config.ConnState = func(_ net.Conn, state http.ConnState) {
			if state == http.StateNew {
				onConnect[0]()
			}
		}
	}

	server.EnableHTTP2, server.TLS = true, config
	server.StartTLS()
	t.Cleanup(server.Close)

	return server.URL
}

func invokeRemote(t *testing.T, folder string, args ...string) (int, string, string) {
	t.Helper()

	var stdout, stderr strings.Builder

	process := cli.Process{
		Args: args, Stdin: neverRead{}, Stdout: &stdout, Stderr: &stderr,
		LookupEnv: func(string) (string, bool) { return "", false },
		Version:   e2eVersion, Program: remoteProgram,
	}
	status := runWithRemote(t.Context(), process, func() (sdk.Config, error) {
		return identityaf.LoadRemote(t.Context(), folder)
	})

	return status, stdout.String(), stderr.String()
}

func TestSignedInAgentResult(t *testing.T) {
	t.Parallel()

	authority := spiffetest.NewAuthority(t, remoteDomain)
	peer := authority.Server(t)
	config := spiffe.AFAPIConfig(authority.Trust(t), spiffetest.Source(peer))
	address := serveRemote(
		t,
		config,
		peer,
		http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
			if req.URL.Path != "/api/v1/agent-launches/"+e2eLaunchID+"/result" ||
				req.TLS == nil || len(req.TLS.PeerCertificates) != 1 {
				t.Error("request lacks its route or client certificate")
			}

			writeJSONResp(writer, http.StatusOK, jsontext.Value(
				`{"launchID":"`+e2eLaunchID+`","outcome":"Succeeded","exitCode":0,`+
					`"stdout":"remote answer\n","stderr":""}`,
			))
		}),
	)

	folder := t.TempDir()
	saveSignIn(t, folder, address, authority)

	code, out, stderr := invokeRemote(t, folder, agentWord, "result", e2eLaunchID)
	if code != 0 || out != "remote answer\n" || stderr != "" {
		t.Errorf("result: exit %d, out %q, err %q", code, out, stderr)
	}
}

func missingRemote(t *testing.T) func() (sdk.Config, error) {
	t.Helper()

	folder := t.TempDir()

	return func() (sdk.Config, error) { return identityaf.LoadRemote(t.Context(), folder) }
}

// Server calls never read an interactive sign-in or confirmation.
type neverRead struct{}

func (neverRead) Read([]byte) (int, error) { panic("server command tried to read stdin") }

func TestRemoteSignInRequired(t *testing.T) {
	t.Parallel()

	authority := spiffetest.NewAuthority(t, remoteDomain)
	peer := authority.Server(t)
	config := spiffe.AFAPIConfig(authority.Trust(t), spiffetest.Source(peer))

	var connected atomic.Int32

	address := serveRemote(
		t,
		config,
		peer,
		http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
			http.Error(writer, "this certificate was revoked", http.StatusUnauthorized)
		}),
		func() { connected.Add(1) },
	)

	for _, test := range []struct {
		name, code string
		expires    time.Time
		dials      int32
	}{
		{name: "missing", code: "not-signed-in", expires: time.Time{}, dials: 0},
		{name: "expired", code: "sign-in-expired", expires: time.Now().Add(-time.Minute), dials: 0},
		{name: "revoked", code: "not-signed-in", expires: time.Now().Add(time.Hour), dials: 1},
	} {
		folder := t.TempDir()
		if !test.expires.IsZero() {
			saveSignIn(t, folder, address, authority, spiffetest.Ends(test.expires))
		}

		status, out, stderr := invokeRemote(t, folder, testJSONFlag, "workload", "list")
		if status != 4 || out != "" || !strings.Contains(stderr, `"code":"`+test.code+`"`) ||
			!strings.Contains(stderr, `"hint":"af auth login"`) ||
			!strings.Contains(stderr, "afakt auth token create") ||
			!strings.Contains(stderr, `"exit_code":4`) {
			t.Errorf("%s: status %d, out %q, error %q", test.name, status, out, stderr)
		}

		if count := connected.Swap(0); count != test.dials {
			t.Errorf("%s: TLS connections %d, want %d", test.name, count, test.dials)
		}
	}
}

func TestRemoteUntrustedServer(t *testing.T) {
	t.Parallel()

	authority := spiffetest.NewAuthority(t, remoteDomain)
	other := spiffetest.NewAuthority(t, remoteDomain)
	wrongID := authority.AF(t, "not-the-server")

	for name, peer := range map[string]*tls.Certificate{
		"wrong identity": wrongID, "wrong authority": other.Server(t),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			config := spiffe.AFAPIConfig(authority.Trust(t), spiffetest.Source(peer))
			check := config.VerifyConnection
			config.VerifyConnection = func(state tls.ConnectionState) error {
				if len(state.PeerCertificates) != 0 {
					t.Error("an untrusted peer received the client certificate")
				}

				return check(state)
			}

			address := serveRemote(
				t,
				config,
				peer,
				http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
					t.Error("an untrusted peer received a request")
				}),
			)
			folder := t.TempDir()
			saveSignIn(t, folder, address, authority)

			code, out, stderr := invokeRemote(t, folder, "workload", "list")
			if code != 1 || out != "" || !strings.Contains(stderr, "error: server-untrusted:") ||
				!strings.Contains(stderr, "af auth login") {
				t.Errorf("status %d, out %q, error %q", code, out, stderr)
			}
		})
	}
}

func TestBrokenRemoteSignInKeepsCredentialsPrivate(t *testing.T) {
	t.Parallel()

	const cert, key = "TEST-CERTIFICATE-BYTES", "TEST-PRIVATE-KEY-BYTES"

	folder := t.TempDir()
	requireRemote(t, atomicfile.Replace(filepath.Join(folder, "signin.json"), []byte(cert+" "+key)))

	code, out, stderr := invokeRemote(t, folder, "workload", "list")
	if code != 1 || out != "" || !strings.Contains(stderr, "error: broken-sign-in:") ||
		strings.Contains(stderr, cert) || strings.Contains(stderr, key) {
		t.Errorf("status %d, out %q, error %q", code, out, stderr)
	}
}

func TestRemoteOutputExpires(t *testing.T) {
	t.Parallel()

	authority := spiffetest.NewAuthority(t, remoteDomain)
	peer := authority.Server(t)
	config := spiffe.AFAPIConfig(authority.Trust(t), spiffetest.Source(peer))

	const output = "still running\n"

	address := serveRemote(
		t,
		config,
		peer,
		http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
			if req.URL.Path == "/api/v1/workloads/"+e2eWorkloadID {
				writeJSONResp(writer, http.StatusOK, map[string]any{
					"id": e2eWorkloadID, "firstInstanceID": e2eInstanceID,
				})

				return
			}

			writer.Header().Set("Content-Type", "application/octet-stream")
			writer.Header().Set("Afakt-Output-State", "Open")
			writer.Header().Set("Afakt-Output-End", "14")
			_, _ = io.WriteString(writer, output)

			err := http.NewResponseController(writer).Flush()
			if err != nil {
				t.Errorf("flush: %v", err)
			}

			<-req.Context().Done()
		}),
	)

	folder := t.TempDir()
	saveSignIn(t, folder, address, authority, spiffetest.Ends(time.Now().Add(5*time.Second)))

	code, out, stderr := invokeRemote(t, folder, "workload", "logs", "--follow", e2eWorkloadID)
	if code != 4 || out != output || !strings.Contains(stderr, "sign-in-expired") ||
		!strings.Contains(stderr, address) || !strings.Contains(stderr, "continues on the server") {
		t.Errorf("status %d, out %q, error %q", code, out, stderr)
	}
}

func TestSignedInCommands(t *testing.T) {
	t.Parallel()

	authority := spiffetest.NewAuthority(t, remoteDomain)
	peer := authority.Server(t)
	config := spiffe.AFAPIConfig(authority.Trust(t), spiffetest.Source(peer))
	address := serveRemote(t, config, peer, signedInCommandHandler(t))

	folder := t.TempDir()
	saveSignIn(t, folder, address, authority)

	for _, step := range []struct {
		name, out, stderr string
		args              []string
	}{
		{
			name: "agent run", out: e2eLaunchID, stderr: "",
			args: []string{
				agentWord, "run", "--harness", "claude",
				"--llm-profile", "claude-code:primary", testImageFlag, e2eDigest, "-p", "hello",
			},
		},
		{
			name: "workload create", out: e2eWorkloadID, stderr: "",
			args: []string{
				workloadWord, createWord, testImageFlag, e2eImage,
				"--llm-profile", "claude-code:primary", "--", testAgentCommand,
			},
		},
		{
			name: "workload list", out: e2eWorkloadID, stderr: "",
			args: []string{workloadWord, "list", "--plain"},
		},
		{
			name: "workload view", out: `"llmProfile":"claude-code:primary"`, stderr: "",
			args: []string{workloadWord, "view", testJSONFlag, e2eWorkloadID},
		},
		{
			name: "workload logs", out: "hello world\n", stderr: "note\n",
			args: []string{workloadWord, "logs", e2eWorkloadID},
		},
		{
			name: "workload stop", out: e2eWorkloadID + " (Ended)\n", stderr: "",
			args: []string{workloadWord, "stop", e2eWorkloadID},
		},
	} {
		code, out, stderr := invokeRemote(t, folder, step.args...)
		t.Logf("%s: exit %d, stdout %q, stderr %q", step.name, code, out, stderr)

		if code != 0 || !strings.Contains(out, step.out) || stderr != step.stderr {
			t.Errorf("want status 0, stdout containing %q, stderr %q", step.out, step.stderr)
		}
	}

	checkSignedInResult(t, folder)
}

func signedInCommandHandler(t *testing.T) http.HandlerFunc {
	t.Helper()

	agents, workloads := agentHandler(), new(standInServer)

	return func(writer http.ResponseWriter, req *http.Request) {
		if req.TLS == nil || len(req.TLS.PeerCertificates) != 1 {
			t.Error("expected the certificate of the saved sign-in")
		}

		if strings.HasPrefix(req.URL.Path, "/api/v1/agent-launch") {
			agents(writer, req)

			return
		}

		workloads.ServeHTTP(writer, req)
	}
}

func checkSignedInResult(t *testing.T, folder string) {
	t.Helper()

	pending, stdout, errOut := invokeRemote(t, folder, agentWord, "result", e2eLaunchID)
	if pending != 1 || stdout != "" ||
		!strings.Contains(errOut, "af-next agent result "+e2eLaunchID) ||
		strings.Contains(errOut, "--socket") {
		t.Errorf("pending result: status %d, stdout %q, stderr %q", pending, stdout, errOut)
	}

	finished, stdout, errOut := invokeRemote(t, folder, agentWord, "result", e2eLaunchID)
	t.Logf("agent result: exit %d, stdout %q, stderr %q", finished, stdout, errOut)

	if finished != 0 || stdout != "answer\n" || errOut != "" {
		t.Errorf(
			"finished result: status %d, stdout %q, stderr %q",
			finished,
			stdout,
			errOut,
		)
	}
}

func TestLocalCommandsSkipSignIn(t *testing.T) {
	t.Parallel()

	for _, args := range [][]string{{"--help"}, {agentWord, "result", "--help"}, {"version"}} {
		var out, errOut strings.Builder

		status := runWithRemote(t.Context(), cli.Process{
			Args: args, Stdin: neverRead{}, Stdout: &out, Stderr: &errOut,
			LookupEnv: func(string) (string, bool) { return "", false },
			Version:   e2eVersion, Program: remoteProgram,
		}, func() (sdk.Config, error) {
			panic("a local command tried to load the saved sign-in")
		})
		if status != 0 || out.Len() == 0 || errOut.Len() != 0 {
			t.Errorf(
				"%v: status %d, stdout %q, stderr %q",
				args,
				status,
				out.String(),
				errOut.String(),
			)
		}
	}
}

func TestSignedInSecretHint(t *testing.T) {
	t.Parallel()

	authority := spiffetest.NewAuthority(t, remoteDomain)
	peer := authority.Server(t)
	config := spiffe.AFAPIConfig(authority.Trust(t), spiffetest.Source(peer))
	address := serveRemote(
		t,
		config,
		peer,
		http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
			writeJSONResp(writer, http.StatusOK, jsontext.Value(
				`{"launchID":"`+e2eLaunchID+`","outcome":"Failed","reason":"ImageTokenMissing",`+
					`"message":"Store an image token with afakt-next secret create github-packages-token NAME."}`,
			))
		}),
	)

	folder := t.TempDir()
	saveSignIn(t, folder, address, authority)

	code, out, stderr := invokeRemote(t, folder, testJSONFlag, agentWord, "result", e2eLaunchID)
	if code != 1 || !strings.Contains(out, "on the server's computer") ||
		!strings.Contains(stderr, `"hint":"afakt-next secret create github-packages-token NAME"`) {
		t.Errorf("secret hint: exit %d, out %q, err %q", code, out, stderr)
	}
}
