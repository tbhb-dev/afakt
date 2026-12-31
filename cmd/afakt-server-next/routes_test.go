// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/platform/osdrivers/callerstest"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/process"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/process/processtest"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/shortfolder/shortfoldertest"
	"go.tbhb.dev/afakt/internal/platform/testutil"
	"go.tbhb.dev/afakt/sdk/go/common"
	"go.tbhb.dev/afakt/sdk/go/models"
	"go.tbhb.dev/afakt/sdk/go/secrets"
	systemapi "go.tbhb.dev/afakt/sdk/go/system"
)

const (
	testGitHubPAT  = "ghp_afakt_fixture_for_socket_restart"
	testClaudeAuth = "sk-ant-" + "oat01-afaktfixtureforsocketrestartafaktfixturefor"
)

func writeTestKeyFile(t *testing.T, dir string) string {
	t.Helper()

	const keyBytes = 32

	raw := make([]byte, keyBytes)

	_, err := rand.Read(raw)
	if err != nil {
		t.Fatal(err)
	}

	keyFile := filepath.Join(dir, "secrets.key")
	key := base64.StdEncoding.EncodeToString(raw)

	err = os.WriteFile(keyFile, []byte(key+"\n"), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	return keyFile
}

func TestSecretAndProfileRoutesAcrossRestart(t *testing.T) {
	skipWhileCallersAreRefused(t)

	t.Setenv("TMPDIR", "/tmp") // Unix sockets need a short path even under Bazel.

	binary := testutil.Binary(t, os.Getenv("AFAKT_SERVER_NEXT_TEST_BIN"))

	dir := shortfoldertest.Data(t)

	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = root.Close() })

	keyFile := writeTestKeyFile(t, dir)
	transport := unixClient(filepath.Join(dir, apiSocketFile))
	t.Cleanup(transport.CloseIdleConnections)

	secretClient, err := secrets.NewClientWithResponses(testAPI, secrets.WithHTTPClient(transport))
	if err != nil || secretClient == nil {
		t.Fatal(err)

		return
	}

	modelClient, err := models.NewClientWithResponses(testAPI, models.WithHTTPClient(transport))
	if err != nil || modelClient == nil {
		t.Fatal(err)

		return
	}

	stop := startRouteProcess(t, root, binary, keyFile, "first.log", transport)
	github := createRouteSecret(t, secretClient, "github", "github-token", testGitHubPAT, false)
	claude := createRouteSecret(
		t,
		secretClient,
		"claude",
		"claude-code-oauth-token",
		testClaudeAuth,
		true,
	)
	profile := createRouteProfile(t, modelClient, claude)
	checkRouteSecrets(t, secretClient, github, claude)
	checkRouteProfile(t, modelClient, claude, profile)
	stop()

	stop = startRouteProcess(t, root, binary, keyFile, "restart.log", transport)
	checkRouteSecrets(t, secretClient, github, claude)
	checkRouteProfile(t, modelClient, claude, profile)
	stop()

	checkRouteFiles(t, root)
}

func TestSecretRoutesRefuseUnknownCaller(t *testing.T) {
	t.Setenv("TMPDIR", "/tmp")

	dir := shortfoldertest.Data(t)
	keyFile := writeTestKeyFile(t, dir)

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	reader, writer := io.Pipe()
	done := make(chan int, 1)

	go func() {
		defer func() { _ = writer.Close() }()

		args := []string{"--data-dir=" + dir, "--secrets-key-file=" + keyFile, testHealthFlag}
		done <- run(ctx, newTestProcess(args, io.Discard, writer, "test"), defaultModules())
	}()

	healthAddr := awaitHealthAddress(t, reader)

	for _, method := range []string{http.MethodGet, http.MethodPost} {
		status, body := doRequest(t, tcpClient(), method, "http://"+healthAddr+"/api/v1/secrets")
		if status != http.StatusForbidden {
			t.Errorf("health listener %s /api/v1/secrets = %d %q, want 403", method, status, body)
		}
	}

	// tbhb-dev/afakt#2500: on Windows, the link refuses every caller before it looks for
	// a route.
	if callerstest.Named {
		status, body := doRequest(
			t, unixClient(filepath.Join(dir, linkSocketFile)), http.MethodGet,
			testAPI+"/api/v1/secrets",
		)
		if status != http.StatusNotFound {
			t.Errorf("link.sock GET /api/v1/secrets = %d %q, want 404", status, body)
		}
	}

	cancel()

	if code := <-done; code != 0 {
		t.Fatalf("server exit = %d", code)
	}
}

func checkRouteFiles(t *testing.T, root *os.Root) {
	t.Helper()

	for _, name := range []string{
		"first.log", "restart.log", "server.db",
		filepath.Join(temporalDirName, "builtin-temporal.db"),
	} {
		data, err := root.ReadFile(name)
		if err != nil || len(data) == 0 {
			t.Fatalf("read %s: %d bytes, %v", name, len(data), err)
		}

		checkNoSecretValues(t, name, data)
	}
}

func startRouteProcess(
	t *testing.T, root *os.Root, binary, keyFile, logName string, transport *http.Client,
) func() {
	t.Helper()
	transport.CloseIdleConnections()

	cmd := launchRouteCommand(t, root, binary, keyFile, logName)
	finished := make(chan struct{})

	var exitErr error

	go func() {
		exitErr = cmd.Wait()

		close(finished)
	}()

	t.Cleanup(func() {
		select {
		case <-finished:
		default:
			_ = cmd.Process.Kill()

			<-finished
		}
	})

	awaitRouteProcess(t, transport, cmd.Process.Pid, finished)

	return func() {
		t.Helper()
		stopRouteProcess(t, cmd, finished, &exitErr)
	}
}

func launchRouteCommand(
	t *testing.T, root *os.Root, binary, keyFile, logName string,
) *exec.Cmd {
	t.Helper()

	log, err := root.Create(logName)
	if err != nil {
		t.Fatal(err)
	}

	// Not exec.Command, which the linter refuses for a path in a variable.
	cmd := new(exec.Cmd)
	cmd.Path = binary
	cmd.Args = []string{
		binary, "--data-dir=" + root.Name(), "--secrets-key-file=" + keyFile, testHealthFlag,
	}
	cmd.Env = []string{"HOME=" + root.Name(), configEnv + "=" + os.DevNull}
	cmd.Stdout, cmd.Stderr = log, log
	process.Interruptible(cmd)

	err = errors.Join(cmd.Start(), log.Close())
	if err != nil {
		t.Fatalf("start server: %v", err)
	}

	return cmd
}

func stopRouteProcess(
	t *testing.T, cmd *exec.Cmd, finished <-chan struct{}, exitErr *error,
) {
	t.Helper()

	processtest.Stop(t, cmd.Process)

	select {
	case <-finished:
		if *exitErr != nil {
			t.Fatalf("server exit: %v", *exitErr)
		}
	case <-time.After(processLimit):
		t.Fatalf("server failed to stop within %v", processLimit)
	}
}

func awaitRouteProcess(
	t *testing.T, transport *http.Client, pid int, finished <-chan struct{},
) {
	t.Helper()

	system, err := systemapi.NewClientWithResponses(testAPI, systemapi.WithHTTPClient(transport))
	if err != nil || system == nil {
		t.Fatal(err)

		return
	}

	ctx, cancel := context.WithTimeout(t.Context(), processLimit)
	defer cancel()

	awaitHealthy(ctx, t, system, finished)

	status, err := system.GetStatusWithResponse(ctx)
	if err != nil || status == nil || status.JSON200 == nil {
		t.Fatalf("read server status: %v", err)

		return
	}

	checkNoSecretValues(t, "system status response", status.Body)

	if status.JSON200.Pid != pid || status.JSON200.Requests != 0 {
		t.Fatalf("server status = %+v, want pid %d and no running requests", status.JSON200, pid)
	}
}

func createRouteSecret(
	t *testing.T, client *secrets.ClientWithResponses, name, kind, value string, skipCheck bool,
) secrets.Secret {
	t.Helper()

	var zero secrets.Secret

	data, err := json.Marshal(map[string]string{"token": value})
	if err != nil {
		t.Fatal(err)
	}

	hidden := common.HiddenJSON(data)

	response, err := client.CreateSecretWithResponse(t.Context(), new(secrets.CreateSecretParams),
		secrets.NewSecret{Data: &hidden, Name: name, SkipCheck: &skipCheck, Type: kind})
	if err != nil || response == nil {
		t.Fatalf("create %s: %v", name, err)

		return zero
	}

	checkNoSecretValues(t, "create secret response", response.Body)

	if response.JSON201 == nil || response.JSON201.Id == "" ||
		response.JSON201.Name != name || response.JSON201.Type != kind {
		t.Fatalf("create %s: HTTP %d, record %+v", name, response.StatusCode(), response.JSON201)

		return zero
	}

	return *response.JSON201
}

func createRouteProfile(
	t *testing.T, client *models.ClientWithResponses, claude secrets.Secret,
) models.LLMProfile {
	t.Helper()

	var zero models.LLMProfile

	response, err := client.CreateLLMProfileWithResponse(
		t.Context(),
		models.CreateLLMProfileRequest{
			Provider: "claude-code", Name: "route-test", SecretID: claude.Id,
		},
	)
	if err != nil || response == nil {
		t.Fatal(err)

		return zero
	}

	checkNoSecretValues(t, "create profile response", response.Body)

	if response.JSON201 == nil || response.JSON201.Ref != "claude-code:route-test" ||
		response.JSON201.SecretID != claude.Id {
		t.Fatalf("create profile: HTTP %d, record %+v", response.StatusCode(), response.JSON201)

		return zero
	}

	return *response.JSON201
}

func checkRouteSecrets(
	t *testing.T, secretClient *secrets.ClientWithResponses, github, claude secrets.Secret,
) {
	t.Helper()

	for _, want := range []secrets.Secret{github, claude} {
		response, err := secretClient.GetSecretWithResponse(t.Context(), want.Id)
		if err != nil || response == nil {
			t.Fatal(err)

			return
		}

		checkNoSecretValues(t, "read secret response", response.Body)

		got := response.JSON200
		if got == nil || got.Id != want.Id || got.Type != want.Type || got.Name != want.Name {
			t.Fatalf("read %s: HTTP %d, record %+v", want.Name, response.StatusCode(), got)
		}
	}
}

func checkRouteProfile(
	t *testing.T,
	modelClient *models.ClientWithResponses,
	claude secrets.Secret,
	profile models.LLMProfile,
) {
	t.Helper()

	response, err := modelClient.GetLLMProfileWithResponse(t.Context(), profile.Ref)
	if err != nil || response == nil {
		t.Fatal(err)

		return
	}

	checkNoSecretValues(t, "read profile response", response.Body)

	got := response.JSON200
	if got == nil || got.Id != profile.Id || got.Ref != profile.Ref ||
		got.SecretID != claude.Id || got.State != models.LLMProfileStateReady {
		t.Fatalf("read profile: HTTP %d, record %+v", response.StatusCode(), got)
	}
}

func checkNoSecretValues(t *testing.T, source string, data []byte) {
	t.Helper()

	for _, value := range []string{testGitHubPAT, testClaudeAuth} {
		if bytes.Contains(data, []byte(value)) {
			t.Fatalf("%s contains a secret value", source)
		}
	}
}
