// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"crypto/tls"
	"crypto/x509"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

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
	authority *spiffetest.Authority,
	certificate *tls.Certificate,
	handler http.Handler,
) string {
	t.Helper()

	config := spiffe.AFAPIConfig(authority.Trust(t), spiffetest.Source(certificate))
	config.Certificates = []tls.Certificate{*certificate}

	server := httptest.NewUnstartedServer(handler)
	server.EnableHTTP2, server.TLS = true, config
	server.StartTLS()
	t.Cleanup(server.Close)

	return server.URL
}

func invokeRemote(t *testing.T, folder string, args ...string) (int, string, string) {
	t.Helper()

	var stdout, stderr strings.Builder

	process := cli.Process{
		Args: args, Stdin: strings.NewReader(""), Stdout: &stdout, Stderr: &stderr,
		LookupEnv: func(string) (string, bool) { return "", false },
		Version:   e2eVersion, Program: "af-next",
	}
	status := runWithRemote(t.Context(), process, func() (sdk.Config, error) {
		return identityaf.LoadRemote(t.Context(), folder)
	})

	return status, stdout.String(), stderr.String()
}

func TestSignedInAgentResult(t *testing.T) {
	t.Parallel()

	authority := spiffetest.NewAuthority(t, remoteDomain)
	address := serveRemote(
		t,
		authority,
		authority.Server(t),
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

	code, out, stderr := invokeRemote(t, folder, "agent", "result", e2eLaunchID)
	if code != 0 || out != "remote answer\n" || stderr != "" {
		t.Errorf("result: exit %d, out %q, err %q", code, out, stderr)
	}
}

func missingRemote(t *testing.T) func() (sdk.Config, error) {
	t.Helper()

	folder := t.TempDir()

	return func() (sdk.Config, error) { return identityaf.LoadRemote(t.Context(), folder) }
}
