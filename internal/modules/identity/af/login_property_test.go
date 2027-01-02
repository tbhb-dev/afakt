// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package af_test

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"testing/iotest"

	"github.com/spf13/cobra"
	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/modules/identity"
	"go.tbhb.dev/afakt/internal/modules/identity/internal/adapters/afremote"
	"go.tbhb.dev/afakt/internal/modules/identity/internal/adapters/afstate"
	"go.tbhb.dev/afakt/internal/modules/identity/internal/cli/af/auth/login"
	"go.tbhb.dev/afakt/internal/platform/cli"
	"go.tbhb.dev/afakt/internal/platform/joinstring"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/folders"
	"go.tbhb.dev/afakt/internal/platform/spiffe"
	"go.tbhb.dev/afakt/internal/platform/spiffe/spiffetest"
)

const (
	propClientID = "9d00a6a6-2a67-516f-a002-8c11ecd4c4c0"
	propPrefix   = "afakt_af_"
	propDash     = "-"
	propYes      = "--yes"
	propProgram  = "af-next"
	propDeclined = "not-confirmed"
)

var errPropOther = errors.New("other")

type serverReply struct {
	mu                sync.Mutex
	mode, body        string
	bundle, certBytes []byte
}

func TestLoginErrorsHideSecrets(t *testing.T) {
	t.Parallel()

	const domain = "example.test"

	authority := spiffetest.NewAuthority(t, domain)

	bundle, err := authority.Trust(t)().Marshal()
	if err != nil {
		t.Fatal(err)
	}

	reply := &serverReply{mu: sync.Mutex{}, mode: "", body: "", bundle: bundle, certBytes: nil}
	server := startPropertyServer(t, authority, reply)
	untrusted := startPropertyServer(t, spiffetest.NewAuthority(t, domain), reply)
	folder := filepath.Join(t.TempDir(), "af")

	err = folders.PrepareDirectory(folder)
	if err != nil {
		t.Fatal(err)
	}

	rapid.Check(t, func(draw *rapid.T) {
		checkLoginSecrets(
			t,
			draw,
			authority,
			domain,
			bundle,
			server.URL,
			untrusted.URL,
			folder,
			reply,
		)
	})
}

func startPropertyServer(
	t *testing.T, authority *spiffetest.Authority, reply *serverReply,
) *httptest.Server {
	t.Helper()

	server := httptest.NewUnstartedServer(
		http.HandlerFunc(func(out http.ResponseWriter, req *http.Request) {
			reply.mu.Lock()
			mode, body, bundle, cert := reply.mode, reply.body, reply.bundle, reply.certBytes
			reply.mu.Unlock()
			writeServerReply(out, req.URL.Path, mode, body, bundle, cert)
		}),
	)
	server.EnableHTTP2 = true
	cert := authority.Server(t)
	server.TLS = spiffe.AFAPIConfig(authority.Trust(t), spiffetest.Source(cert))
	server.TLS.Certificates = []tls.Certificate{*cert}
	server.StartTLS()
	t.Cleanup(server.Close)

	return server
}

func writeServerReply(out http.ResponseWriter, path, mode, body string, bundle, cert []byte) {
	if path == "/v1/auth/whoami" {
		out.WriteHeader(http.StatusInternalServerError)
		_, _ = io.WriteString(out, body)

		return
	}

	switch mode {
	case "remote-401":
		out.WriteHeader(http.StatusUnauthorized)
		_, _ = io.WriteString(out, body)
	case "remote-409":
		out.WriteHeader(http.StatusConflict)
		_, _ = io.WriteString(out,
			`{"code":"TokenUsed","detail":"another sign-in has used the token `+body+`"}`)
	case "remote-bad-json":
		out.WriteHeader(http.StatusCreated)
		_, _ = io.WriteString(out, `{"certificate":"`+body)
	case "remote-whoami":
		data, err := json.Marshal(map[string]any{
			"certificate": string(cert), "trustBundle": jsontext.Value(bundle),
		})
		if err != nil {
			out.WriteHeader(http.StatusInternalServerError)

			return
		}

		out.WriteHeader(http.StatusCreated)
		_, _ = out.Write(data)
	default:
		out.WriteHeader(http.StatusInternalServerError)
		_, _ = io.WriteString(out, body)
	}
}

type secretSet struct {
	signIn, token, keyPEM, keyBody, rawAnswer string
	key                                       spiffe.Key
	certPEM                                   []byte
}

func drawSecrets(
	t *testing.T, draw *rapid.T, authority *spiffetest.Authority,
	domain, address string, bundle []byte,
) secretSet {
	t.Helper()

	token := rapid.StringMatching(`[A-Za-z0-9_-]{25,48}`).Draw(draw, "token")
	rawAnswer := rapid.StringMatching(`[A-Za-z0-9_:/.-]{25,64}`).Draw(draw, "rawAnswer")

	rawKey, keyErr := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	der, derErr := x509.MarshalPKCS8PrivateKey(rawKey)
	signIn, encErr := (joinstring.JoinString{
		Address: address, TrustDomain: domain, TrustBundle: bundle,
		JoinToken: spiffe.NewSecret(token),
	}).Encode(propPrefix)
	party, idErr := spiffe.AFID(authority.Trust(t)().TrustDomain(), propClientID)

	err := errors.Join(keyErr, derErr, encErr, idErr)
	if err != nil {
		draw.Fatal(err)
	}

	keyPEM := string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Headers: nil, Bytes: der}))
	leaf := authority.IssueFor(t, rawKey.Public(), []string{party.String()})
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Headers: nil, Bytes: leaf.Raw})

	return secretSet{
		signIn: signIn, token: token, keyPEM: keyPEM,
		keyBody: strings.Split(strings.TrimSpace(keyPEM), "\n")[1], rawAnswer: rawAnswer,
		key: spiffe.NewKey(rawKey), certPEM: certPEM,
	}
}

func checkLoginSecrets(
	t *testing.T, draw *rapid.T, authority *spiffetest.Authority, domain string,
	bundle []byte, serverURL, untrustedURL, folder string, reply *serverReply,
) {
	t.Helper()

	scenario := rapid.SampledFrom([]string{
		"positional", "long-flag-string", "short-flag-string", "long-flag-token",
		"flag-value-string", "bad-syntax", "token-file-secret", "pipe-utf16",
		"pipe-invalid", "token-in-address", "pipe-unreadable", "interactive-required",
		propDeclined, "remote-401", "remote-409", "remote-500", "remote-bad-json",
		"remote-whoami", "remote-untrusted", "local-state-key", "local-sentinel",
	}).Draw(draw, "scenario")
	asJSON := rapid.Bool().Draw(draw, "asJSON")

	targetURL := serverURL
	if scenario == "remote-untrusted" {
		targetURL = untrustedURL
	}

	secrets := drawSecrets(t, draw, authority, domain, targetURL, bundle)

	reply.mu.Lock()
	reply.mode, reply.body, reply.certBytes =
		scenario, secrets.rawAnswer+" "+secrets.token+" "+secrets.signIn, secrets.certPEM
	reply.mu.Unlock()

	args, stdin, opts := buildScenario(draw, scenario, domain, bundle, folder, secrets)
	stdout, stderr, status := runLoginCommand(t, args, stdin, opts, asJSON)

	if status == 0 {
		draw.Fatalf("scenario %s unexpectedly succeeded", scenario)
	}

	if asJSON {
		var parsed map[string]any

		err := json.Unmarshal([]byte(stderr), &parsed)
		if err != nil {
			draw.Fatalf("scenario %s JSON stderr %q invalid: %v", scenario, stderr, err)
		}
	}

	assertNoSecretLeak(draw, scenario, asJSON, stdout+"\n"+stderr, secrets)
}

func assertNoSecretLeak(
	draw *rapid.T,
	scenario string,
	asJSON bool,
	text string,
	secrets secretSet,
) {
	for name, secret := range map[string]string{
		"sign-in string": secrets.signIn, "sign-in slice": secrets.signIn[9:33],
		"token": secrets.token, "private key": secrets.keyPEM,
		"key body": secrets.keyBody, "raw answer": secrets.rawAnswer,
	} {
		if strings.Contains(text, secret) {
			draw.Fatalf("scenario %s (json=%v) leaked %s in %q", scenario, asJSON, name, text)
		}
	}
}

func buildScenario(
	draw *rapid.T, scenario, domain string, bundle []byte, folder string, secrets secretSet,
) ([]string, io.Reader, login.Options) {
	leaked := secrets.signIn + " " + secrets.token + " " + secrets.keyBody + " " + secrets.rawAnswer
	args, stdin := scenarioInput(draw, scenario, domain, bundle, secrets, leaked)
	opts := login.Options{
		Process: cli.Process{
			Args: nil, Stdin: stdin, Stdout: nil, Stderr: nil, Version: "test",
			LookupEnv: func(string) (string, bool) { return "", false },
		},
		Output:          nil,
		Program:         propProgram,
		Admin:           "afakt-next",
		OutsideWorkload: func() error { return nil },
		DetectAgent:     func() bool { return false },
		Terminal:        func() (*os.File, *os.File, error) { return nil, nil, os.ErrNotExist },
		Ask:             func(context.Context, cli.OutputMode, string, string) (bool, error) { return false, nil },
		AFID:            func() (string, error) { return propClientID, nil },
		Hostname:        func() (string, error) { return "test-computer", nil },
		SignIn: func(ctx context.Context, _ bool, exchange login.Exchange) error {
			_, err := exchange(ctx, secrets.key, true)

			return err
		},
		Exchange: afremote.Exchange,
	}

	applyScenarioOverrides(draw, scenario, folder, secrets, leaked, &opts)

	return args, stdin, opts
}

func scenarioInput(
	draw *rapid.T, scenario, domain string, bundle []byte, secrets secretSet, leaked string,
) ([]string, io.Reader) {
	argCases := map[string][]string{
		"positional":        {secrets.signIn},
		"long-flag-string":  {"--" + secrets.signIn},
		"short-flag-string": {propDash + secrets.signIn},
		"long-flag-token":   {"--" + secrets.token},
		"flag-value-string": {propYes + "=" + secrets.signIn},
		"bad-syntax":        {"--=" + secrets.signIn},
		"token-file-secret": {"--token-file", secrets.signIn, propYes},
	}
	if args, ok := argCases[scenario]; ok {
		return args, strings.NewReader("")
	}

	switch scenario {
	case "pipe-utf16":
		return []string{propDash, propYes}, strings.NewReader("\xff\xfe" + secrets.signIn[:31])
	case "pipe-invalid":
		return []string{propDash, propYes}, strings.NewReader(leaked)
	case "token-in-address":
		bad, err := (joinstring.JoinString{
			Address: "https://" + secrets.token + ".example.test:8444", TrustDomain: domain,
			TrustBundle: bundle, JoinToken: spiffe.NewSecret(secrets.token),
		}).Encode(propPrefix)
		if err != nil {
			draw.Fatal(err)
		}

		return []string{propDash, propYes}, strings.NewReader(bad)
	case "pipe-unreadable":
		return []string{
			propDash,
			propYes,
		}, iotest.ErrReader(
			fmt.Errorf("%w: %s", errPropOther, leaked),
		)
	case "interactive-required", propDeclined:
		return []string{propDash}, strings.NewReader(secrets.signIn)
	default:
		return []string{propDash, propYes}, strings.NewReader(secrets.signIn)
	}
}

func applyScenarioOverrides(
	draw *rapid.T, scenario, folder string, secrets secretSet, leaked string, opts *login.Options,
) {
	switch scenario {
	case propDeclined:
		opts.Terminal = func() (*os.File, *os.File, error) {
			handle, err := os.Open(os.DevNull)

			return handle, handle, err
		}
	case "local-state-key":
		err := os.WriteFile(filepath.Join(folder, "af.key"), []byte(secrets.keyPEM+leaked), 0o600)
		if err != nil {
			draw.Fatal(err)
		}

		opts.SignIn = func(ctx context.Context, _ bool, exchange login.Exchange) error {
			return afstate.New(folder, nil).SignIn(ctx, true, exchange)
		}
	case "local-sentinel":
		cause := rapid.SampledFrom([]error{
			identity.ErrInWorkload, identity.ErrKeychainLocked, identity.ErrKeychainDenied,
			identity.ErrNoLocalKeyStore, identity.ErrKeyInSystemStore, identity.ErrNotSignedIn,
			identity.ErrBrokenSignIn, identity.ErrAFUncertain, errPropOther,
		}).Draw(draw, "sentinel")
		opts.SignIn = func(context.Context, bool, login.Exchange) error {
			return fmt.Errorf("%w: %s", cause, leaked)
		}
	}
}

func runLoginCommand(
	t *testing.T, args []string, stdin io.Reader, opts login.Options, asJSON bool,
) (string, string, int) {
	t.Helper()

	var stdout, stderr bytes.Buffer

	root := new(cobra.Command)
	root.Use, root.SilenceUsage, root.SilenceErrors = propProgram, true, true
	root.SetOut(&stdout)
	root.SetErr(&stderr)

	opts.Process.Stdin, opts.Process.Stdout, opts.Process.Stderr = stdin, &stdout, &stderr
	opts.Output = cli.RegisterOutputFlags(root, "AFAKT_NEXT_")
	root.AddCommand(login.NewCmdLogin(opts, login.Run))

	fullArgs := append([]string{"login"}, args...)
	mode := cli.OutputMode{Format: cli.ModePlain, Agent: false}

	if asJSON {
		fullArgs = append(fullArgs, "--json")
		mode.Format = cli.ModeJSON
	}

	root.SetArgs(fullArgs)
	err := root.ExecuteContext(t.Context())
	status := cli.Exit(err, &stderr, mode)

	return stdout.String(), stderr.String(), status
}
