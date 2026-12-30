// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package server

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/inbound/httpapi"
	"go.tbhb.dev/afakt/internal/adapter/inbound/llmproxy"
	"go.tbhb.dev/afakt/internal/adapter/inbound/supervisorlink"
	"go.tbhb.dev/afakt/internal/adapter/outbound/llmlink"
	"go.tbhb.dev/afakt/internal/adapter/outbound/llmupstream"
	"go.tbhb.dev/afakt/internal/adapter/outbound/llmupstream/llmupstreamtest"
	"go.tbhb.dev/afakt/internal/adapter/outbound/secretstore/secretstoretest"
	"go.tbhb.dev/afakt/internal/adapter/outbound/serverfiles"
	"go.tbhb.dev/afakt/internal/adapter/outbound/store/sqlite"
	"go.tbhb.dev/afakt/internal/adapter/outbound/vendortool"
	"go.tbhb.dev/afakt/internal/app/llmprofiles"
	"go.tbhb.dev/afakt/internal/app/secrets"
	"go.tbhb.dev/afakt/internal/app/workers"
	"go.tbhb.dev/afakt/internal/config"
	"go.tbhb.dev/afakt/internal/domain/network"
	"go.tbhb.dev/afakt/internal/domain/secret"
	"go.tbhb.dev/afakt/internal/domain/worker"
	"go.tbhb.dev/afakt/internal/support/health"
)

const (
	providerName = "api.anthropic.com"
	modelMessage = "POST /v1/messages?beta=true HTTP/1.1\r\nHost: llm.afakt.internal\r\n" +
		"Content-Length: 2\r\nAuthorization: Bearer placeholder\r\nAnthropic-Beta: oauth-2025-04-20\r\n\r\n{}"
)

// saveMargin is far more than what doesn't wait for a save needs to end before it.
const saveMargin = 200 * time.Millisecond

// saveBesideLoad starts to save a second secret. It ends the save once the server also has
// a model request, whose answer comes before the end if it doesn't wait for the save.
func saveBesideLoad(send func(target, body string) (int, string), slow slowStore) {
	go send(createRoute, strings.Replace(signIn(), "claude", "other", 1))

	<-slow.started

	go func() {
		for status := ""; !strings.Contains(status, `"requests":2,`); {
			_, status = send("GET /api/v1/server", "")
		}

		<-time.After(saveMargin)
		close(slow.end)
	}()
}

// waitGone waits until the socket is gone, and expects this many saved values then.
func waitGone(t *testing.T, socket string, values secrets.ValueStore, count int) {
	t.Helper()

	for _, err := os.Lstat(socket); err == nil; _, err = os.Lstat(socket) {
		<-time.After(10 * time.Millisecond)
	}

	keys, err := values.List(t.Context(), "")
	if err != nil || len(keys) != count {
		t.Errorf("without the socket: values %v, %v, want %d", keys, err, count)
	}
}

// standIn is a model provider. Between the two pieces of an answer, it waits for the
// channel that it returns.
func standIn(t *testing.T) (chan<- struct{}, llmupstream.Options) {
	t.Helper()

	next := make(chan struct{})
	answer := func(writer http.ResponseWriter, request *http.Request) {
		got := request.Header.Values("Authorization")
		if !slices.Equal(got, []string{"Bearer " + routeValue}) {
			t.Errorf("the provider didn't get the secret alone: %q", got)
		}

		_, _ = io.WriteString(writer, "one ")
		_ = http.NewResponseController(writer).Flush()

		select {
		case <-next:
			_, _ = io.WriteString(writer, "two")
		case <-request.Context().Done():
		}
	}
	upstream := llmupstreamtest.ServeTLS(t, providerName, answer)

	return next, upstream
}

// supervisor returns what sends a workload's request over the socket and returns the
// answer, once its status and first bytes are the wanted ones.
func supervisor(t *testing.T, socket string) func(status int, start string) io.Reader {
	t.Helper()

	link := llmlink.New(func(ctx context.Context) (net.Conn, error) {
		return new(net.Dialer).DialContext(ctx, unixNetwork, socket)
	}, "workload", "claude-code:try", func(context.Context) {})

	return func(status int, start string) io.Reader {
		t.Helper()

		message := strings.NewReader(modelMessage)
		answer, body, err := link.Send(t.Context(), network.ModelName, message)
		requireOK(t, err)
		t.Cleanup(func() { _ = body.Close() })

		got := make([]byte, len(start))

		_, err = io.ReadFull(body, got)
		if err != nil || answer.Status != status || string(got) != start {
			t.Fatalf("got %d %q, %v, want %d %q", answer.Status, got, err, status, start)
		}

		return body
	}
}

// finish lets the provider end these answers, and reads the rest of each.
func finish(t *testing.T, next chan<- struct{}, answers ...io.Reader) {
	t.Helper()

	for range answers {
		next <- struct{}{}
	}

	for _, answer := range answers {
		rest, err := io.ReadAll(answer)
		if err != nil || string(rest) != "two" {
			t.Errorf("the rest is %q, %v", rest, err)
		}
	}
}

// createProfile makes claude-code:try in the database that the server opens later.
func createProfile(t *testing.T, folder string, values secrets.ValueStore) {
	t.Helper()

	saveProfile(t.Context(), t, folder, values)
}

func saveProfile(
	ctx context.Context, t *testing.T, folder string, values secrets.ValueStore,
) string {
	t.Helper()

	store, _, err := sqlite.Folder{State: folder, Log: nil}.Open(ctx)
	requireOK(t, err)

	deployment, err := store.DeploymentID(ctx)
	requireOK(t, err)

	service := secrets.New(store, values, store, &fakeLock{nil}, slog.Default(), deployment)

	var record secret.Secret

	record.ProjectID, record.Name = defaultProject, "model"
	record.Type, record.Expiry = secret.ClaudeCodeOAuthToken, secret.ExpiryUnknown
	record, err = service.Create(ctx, "tester", record, secret.TextData("token", routeValue))
	requireOK(t, err)

	view, err := llmprofiles.New(store, store, service).Create(ctx, defaultProject,
		"claude-code", "try", record.ID)
	requireOK(t, errors.Join(err, store.Close()))

	return view.Record.Profile.ID
}

// The whole way, from a supervisor's request to the provider, and a stop during a save.
func TestModelRequests(t *testing.T) {
	t.Parallel()

	var logs bytes.Buffer

	state, values := stateFolder(t), newSlowStore(secretstoretest.NewFake(0))
	link, kept := filepath.Join(state, "link.sock"), filepath.Join(state, "kept")
	createProfile(t, state, values.Fake)

	next, upstream := standIn(t)
	ask := supervisor(t, link)
	send, stop := startSignIns(t, &logs, state, values, func(string) {}, upstream)

	var together [16]io.Reader
	for index := range together {
		together[index] = ask(http.StatusOK, "one ")
	}

	_, busy := send("GET /api/v1/server", "")
	if !strings.Contains(busy, `"requests":16,`) {
		t.Errorf("the status during 16 answers: %s", busy)
	}

	finish(t, next, together[:]...)

	cut, stopped := ask(http.StatusOK, "one "), make(chan error, 1)

	requireOK(t, os.Link(link, kept))

	go send(createRoute, signIn())

	<-values.started

	go func() { stopped <- stop() }()

	// The answer breaks off and the socket goes away while the save still waits.
	_, cutErr := io.ReadAll(cut)

	waitGone(t, link, values, 1)
	close(values.end)

	<-stopped //nolint:errcheck // TestStopWaitsForSave checks it.

	// The next server finds the socket file as a killed one leaves it.
	requireOK(t, os.Rename(kept, link))

	slow := newSlowStore(values.Fake)
	send, stop = startSignIns(t, &logs, state, slow, func(string) {}, upstream)

	saveBesideLoad(send, slow)

	// Both use one secrets service, so the first load waits for the save.
	finish(t, next, ask(http.StatusOK, "one "))

	keys, _ := slow.List(t.Context(), "")

	_, list := send("GET /api/v1/secrets", "")

	requireOK(t, stop())

	if cutErr == nil || len(keys) != 3 || !strings.Contains(list, `"name":"claude"`) ||
		!strings.Contains(logs.String(), "outcome=cancelled") ||
		strings.Contains(logs.String(), routeValue) {
		t.Errorf("the cut: %v, then values %v, list %s, log %s", cutErr, keys, list, &logs)
	}
}

const reportBody = `{"id":"worker_01kc000000e008000000000001","name":"studio","version":"dev",
	"run":3,"sequence":1,"labels":{"os":"linux","architecture":"amd64","hypervisor":""},
	"capacity":{"cpus":4,"memory":"8GiB","workloads":2},
	"allocatable":{"cpus":2,"memory":"4GiB","workloads":1},"workloadOverhead":{"memory":"1MiB"},
	"conditions":[{"type":"Ready","status":"true","reason":""}]}`

func checkReport(t *testing.T, link, body string, status int, want string) {
	t.Helper()

	// For a success, send the same report twice. One gets its answer at
	// once, whichever reached the wait first. Cancel the open copy.
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()

	type result struct {
		status int
		body   string
		err    error
	}

	client := clientTransport(t, unixNetwork, link)
	answers := make(chan result, 2)
	count := 1

	if status == http.StatusOK {
		count++
	}

	for range count {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost,
			"http://localhost/v1/worker-reports", strings.NewReader(body))
		requireOK(t, err)

		go func() {
			resp, err := client.RoundTrip(req)
			if err != nil {
				answers <- result{0, "", err}

				return
			}

			data, err := io.ReadAll(resp.Body)
			answers <- result{resp.StatusCode, string(data), errors.Join(err, resp.Body.Close())}
		}()
	}

	reply := <-answers
	requireOK(t, reply.err)

	got, answer := reply.status, reply.body
	if got != status || !strings.Contains(answer, want) {
		t.Errorf("report: %d %s, want %d %s", got, answer, status, want)
	}
}

const noWorkers = "SELECT 1 WHERE NOT EXISTS (SELECT 1 FROM workers)"

// A server that can't listen also closes link.sock before it waits for a save.
func TestFailureDuringSave(t *testing.T) {
	t.Parallel()

	var listen net.ListenConfig

	var request secrets.NewSecret

	state, values := stateFolder(t), newSlowStore(secretstoretest.NewFake(0))
	ctx, log, link := t.Context(), slog.Default(), filepath.Join(state, "link.sock")
	store, _, err := sqlite.Folder{State: state, Log: nil}.Open(ctx)
	requireOK(t, err)

	cfg := listenerConfig("127.0.0.1", filepath.Join(state, "taken"))
	cfg.Folders.Store, cfg.Folders.Link = state, link
	cfg.TemporalAddress, cfg.TemporalNamespace = "", "" // The only embedded Temporal here.

	taken, err := listen.Listen(ctx, unixNetwork, cfg.Server.Socket)
	if taken == nil {
		t.Fatal(err)

		return
	}

	service := secrets.New(store, values, store, &fakeLock{nil}, log, deploymentOf(t, store))
	//nolint:exhaustive // As in secretProviders.
	claude := map[secret.Type]secrets.Provider{secret.ClaudeCodeOAuthToken: fakeClaude(nil)}
	homes, err := vendortool.PrepareSignIns(ctx, log, cfg.Folders.Store)
	refusal := secrets.Refusal(cfg.PostgresURL != "", err)
	creator := secrets.NewCreator(service, claude, homes, refusal)
	gateway := newGateway(log, llmprofiles.New(store, store, service), provider(), nil)

	request.Record.Name, request.Record.Type = "claude", secret.ClaudeCodeOAuthToken
	request.Record.ProjectID, request.Actor, request.SkipCheck = defaultProject, "tester", true
	request.Data = secret.TextData("token", routeValue)
	saved, done, files := make(chan error, 1), make(chan error, 1), serverfiles.New(nil)

	go func() { _, err := creator.Create(ctx, request); saved <- err }()

	<-values.started

	api, err := newAPI(cfg, files)
	requireOK(t, err)

	go func() { done <- runServer(ctx, log, cfg, new(secrets.WebhookKey), creator, gateway, files, api, nil) }()

	// The server looks for a program behind its path once link.sock is open.
	_, err = taken.Accept()
	requireOK(t, err)
	waitGone(t, link, values, 0)

	err = values.endSave(t, time.After(saveMargin), done)
	if err == nil || !strings.Contains(err.Error(), "a program answers") {
		t.Errorf("a taken socket: %v", err)
	}

	waitGone(t, link, values, 1)

	requireOK(t, errors.Join(<-saved, store.Close()))
}

// A lost model socket fails readiness and fresh proxies while an open connection
// still works. Returning the file or restarting the server restores readiness.
func TestModelSocketReadiness(t *testing.T) {
	t.Parallel()

	var logs bytes.Buffer

	state, values := stateFolder(t), secretstoretest.NewFake(0)
	link, away := filepath.Join(state, "link.sock"), filepath.Join(state, "link.away")
	createProfile(t, state, values)

	next, upstream := standIn(t)
	ask := supervisor(t, link)
	send, stop := startSignIns(t, &logs, state, values, nil, upstream)

	finish(t, next, ask(http.StatusOK, "one "))
	checkProbe(t, send, "/readyz", http.StatusOK,
		`{"database":true,"model_socket":true,"socket":true,"temporal":true}`)

	requireOK(t, os.Rename(link, away))
	checkProbe(t, send, "/readyz", http.StatusServiceUnavailable, `"model_socket":false`)
	checkProbe(t, send, "/api/v1/health", http.StatusOK, `"model_socket":false`)
	checkProbe(t, send, "/healthz", http.StatusOK, `"status":"ok"`)
	finish(t, next, ask(http.StatusOK, "one "))

	fresh := harness(t, link, "claude-code:try")
	refused := fresh(modelMessage)

	err := refused.Body.Close()
	if err != nil || refused.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("fresh proxy without socket: %d, %v", refused.StatusCode, err)
	}

	requireOK(t, os.Rename(away, link))
	checkProbe(t, send, "/readyz", http.StatusOK, `"model_socket":true`)

	requireOK(t, os.Remove(link))
	checkProbe(t, send, "/readyz", http.StatusServiceUnavailable, `"model_socket":false`)
	requireOK(t, stop())

	send, stop = startSignIns(t, &logs, state, values, nil, upstream)
	checkProbe(t, send, "/readyz", http.StatusOK, `"model_socket":true`)
	expectFreshAnswer(t, next, fresh)
	requireOK(t, stop())

	for _, want := range []string{
		"fault=model-socket-missing subject=link.sock state=unresolved",
		"fault=model-socket-missing subject=link.sock state=ended",
	} {
		if !strings.Contains(logs.String(), want) {
			t.Errorf("log missing %q:\n%s", want, &logs)
		}
	}
}

func checkProbe(
	t *testing.T, send func(target, body string) (int, string),
	route string, wantStatus int, wantBody string,
) {
	t.Helper()

	status, body := send("GET "+route, "")
	if status != wantStatus || !strings.Contains(body, wantBody) {
		t.Fatalf("%s: got %d %q, want %d containing %q",
			route, status, body, wantStatus, wantBody)
	}
}

func expectFreshAnswer(t *testing.T, next chan<- struct{}, fresh func(string) *http.Response) {
	t.Helper()

	restarted := fresh(modelMessage)
	defer func() { _ = restarted.Body.Close() }()

	head := make([]byte, len("one "))

	_, err := io.ReadFull(restarted.Body, head)
	if err != nil || restarted.StatusCode != http.StatusOK || string(head) != "one " {
		t.Fatalf("fresh proxy after restart: %d %q, %v", restarted.StatusCode, head, err)
	}

	finish(t, next, restarted.Body)
}

func checkNoGateway(t *testing.T, socket string) {
	t.Helper()

	answer := harness(t, socket, "claude-code:try")(modelMessage)
	body, err := io.ReadAll(answer.Body)
	requireOK(t, errors.Join(err, answer.Body.Close()))

	const want = `{"type":"error","error":{"type":"api_error","message":"afakt LLM gateway: ` +
		`gateway-unavailable: this server takes no model requests"}}` + "\n"

	if answer.StatusCode != http.StatusServiceUnavailable || string(body) != want ||
		answer.Header.Get("Content-Type") != "application/json" ||
		answer.Header.Get("Afakt-Llm-Gateway-Error") != "gateway-unavailable" {
		t.Errorf("without a gateway: %d %v %q", answer.StatusCode, answer.Header, body)
	}
}

// The server hands its link the settings that decide whether there is a link.sock at all, and
// its count of requests, which takes no report once the server drains. The link's own tests
// cover what it does with them.
func TestNoModels(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		api   string // Beside link.sock.
		binds int    // How many of the config's.
	}{
		"no Unix": {"", 1}, "API's socket": {"LINK.sock", 2},
	} {
		var requests httpapi.Requests

		folder := socketFolder(t)
		cfg := listenerConfig("127.0.0.1", "")
		cfg.Folders.Link = filepath.Join(folder, "link.sock")
		cfg.Server.UnauthenticatedBinds = cfg.Server.UnauthenticatedBinds[:test.binds]

		if test.api != "" {
			cfg.Server.Socket = filepath.Join(folder, test.api)
		}

		log, checks := slog.New(slog.DiscardHandler), health.Checks{}
		opts := modelOptions(cfg, &requests, serverfiles.New(log), checks, nil)
		stop := supervisorlink.Start(t.Context(), log, opts, nil)
		_, err := os.Lstat(cfg.Folders.Link)
		admitted := opts.AdmitReport()

		requests.Drain(func() {})

		if !os.IsNotExist(err) || !admitted || opts.AdmitReport() {
			t.Errorf("%s: link.sock %v, admitted %t, after a drain %t",
				name, err, admitted, opts.AdmitReport())
		}

		stop()
	}
}

// The server's connections to providers take the strictest policy of egress.
func TestRefusedAddress(t *testing.T) {
	t.Parallel()

	for address, want := range map[string]string{
		"127.0.0.1:443":      "refused the address of 127.0.0.1: loopback address",
		"10.0.0.1:443":       "refused the address of 10.0.0.1: private address",
		"afakt.internal:443": network.ErrDenied.Error(),
	} {
		conn, err := provider().Dial(t.Context(), "tcp", address)
		if conn != nil || err == nil || !strings.HasPrefix(err.Error(), want) {
			t.Errorf("%s: %v, want %q", address, err, want)
		}
	}
}

// A list never loads a secret, so only the gateway's own load can make it say ready.
func TestGatewaySharesProfiles(t *testing.T) {
	t.Parallel()

	const listRoute = "GET /api/v1/llm-profiles"

	var logs bytes.Buffer

	state, values := stateFolder(t), secretstoretest.NewFake(0)
	createProfile(t, state, values)

	next, upstream := standIn(t)
	send, stop := startSignIns(t, &logs, state, values, nil, upstream)
	_, before := send(listRoute, "")

	link := filepath.Join(state, "link.sock")
	finish(t, next, supervisor(t, link)(http.StatusOK, "one "))
	// A server that holds the database's lock saves what workers report, on the same socket.
	checkReport(t, link, reportBody, http.StatusOK, "{}")

	_, after := send(listRoute, "")

	requireOK(t, stop())

	if !strings.Contains(before, `"state":"not-loaded"`) ||
		!strings.Contains(after, `"state":"ready"`) {
		t.Errorf("before a model request: %s, after it: %s", before, after)
	}
}

// harness returns what sends a message as a program in a workload with the LLM profile
// does. The workload's model proxy uses the server's socket.
func harness(t *testing.T, socket, profile string) func(message string) *http.Response {
	t.Helper()

	authority, err := llmproxy.NewCA()
	if authority == nil {
		t.Fatal(err)

		return nil
	}

	proxy, err := llmproxy.New(authority, llmlink.New(func(ctx context.Context) (net.Conn, error) {
		return new(net.Dialer).DialContext(ctx, unixNetwork, socket)
	}, "workload", profile, func(context.Context) {}))
	requireOK(t, err)

	done := make(chan struct{})

	go func() {
		defer close(done)

		proxy.Run(t.Context())
	}()

	t.Cleanup(func() { <-done })

	config := new(tls.Config)
	config.ServerName, config.RootCAs = network.ModelName, x509.NewCertPool()
	config.RootCAs.AppendCertsFromPEM(authority.CertificatePEM())

	return func(message string) *http.Response {
		t.Helper()

		tunnel, err := proxy.Dial(t.Context(), network.ModelName, 443)
		requireOK(t, err)

		conn := tls.Client(tunnel, config)
		_, err = io.WriteString(conn, message)
		requireOK(t, err)

		return readAnswer(t, conn, message)
	}
}

const (
	agyAPIHost  = "daily-cloudcode-pa.googleapis.com"
	agyInfoHost = "www.googleapis.com"
	agyRefresh  = "made-up-refresh-token"
	agySignIn   = `{"token":{"access_token":"` + routeValue +
		`","refresh_token":"` + agyRefresh + `","expiry":"2099-01-01T00:00:00Z"},"unified":true}`
	agyHead    = " HTTP/1.1\r\nHost: " + network.ModelName + "\r\nAuthorization: Bearer placeholder\r\n"
	agyRequest = "POST /v1internal:streamGenerateContent?alt=sse" + agyHead +
		"Content-Length: 2\r\n\r\n{}"
)

type fakeAgyRefresher struct {
	next    string
	calls   atomic.Int64
	started chan struct{}
	once    sync.Once
	release chan struct{}
}

func (*fakeAgyRefresher) Complete(secret.Data) (secret.Result, error) {
	return secret.Result{}, secret.ErrSecretStoreUnavailable
}

func (*fakeAgyRefresher) Check(
	context.Context, string, secret.Data,
) (secret.Account, error) {
	return secret.Account{Name: "", Expires: time.Time{}}, nil
}

func (f *fakeAgyRefresher) Refresh(
	ctx context.Context, _ string, _ secret.Data,
) (secret.Result, error) {
	f.calls.Add(1)
	f.once.Do(func() { close(f.started) })

	select {
	case <-f.release:
	case <-ctx.Done():
		return secret.Result{}, fmt.Errorf("wait for renewal release: %w", ctx.Err())
	}

	var result secret.Result

	result.Data = secret.TextData("signIn", f.next)

	return result, nil
}

func unifiedAgyJSON(access, refresh string, expiry time.Time) string {
	return fmt.Sprintf(
		`{"token":{"access_token":%q,"token_type":"Bearer","refresh_token":%q,"expiry":%q},`+
			`"auth_method":"consumer","unified":true}`,
		access, refresh, expiry.UTC().Format(time.RFC3339),
	)
}

func createUnifiedAgy(
	t *testing.T, state string, values secrets.ValueStore, value string,
) (string, string) {
	t.Helper()

	store, _, err := sqlite.Folder{State: state, Log: nil}.Open(t.Context())
	requireOK(t, err)

	deployment := deploymentOf(t, store)
	svc := secrets.New(store, values, store, &fakeLock{nil}, slog.Default(), deployment)

	var rec secret.Secret

	rec.ProjectID, rec.Type = defaultProject, secret.AgyLogin
	rec.Name, rec.Expiry = "agy", secret.ExpiryUnknown
	created, err := svc.Create(t.Context(), "tester", rec, secret.TextData("signIn", value))
	requireOK(t, err)

	_, err = llmprofiles.New(store, store, svc).Create(
		t.Context(), defaultProject, "agy", "try", created.ID,
	)
	requireOK(t, errors.Join(err, store.Close()))

	return deployment, created.ID
}

func startAgyServer(
	t *testing.T, logs *bytes.Buffer, state string, values secrets.ValueStore,
	agy secrets.Provider, upstream llmupstream.Options,
) (func(target, body string) (int, string), func() error) {
	t.Helper()

	cfg := listenerConfig("127.0.0.1", filepath.Join(socketFolder(t), "s"))
	cfg.Folders.Store, cfg.Folders.Link = state, filepath.Join(state, "link.sock")

	addresses, done := make(chan string, 2), make(chan error, 1)
	log := slog.New(listenerLog{slog.NewTextHandler(logs, nil), addresses, apiListens})
	ctx, cancel := context.WithCancel(context.WithoutCancel(t.Context()))
	providers := secretProviders("")
	providers[secret.AgyLogin] = agy

	var noImages secrets.Pull

	go func() { done <- run(ctx, log, cfg, values, providers, upstream, noImages) }()

	for range 2 {
		select {
		case <-addresses:
		case err := <-done:
			t.Fatal(err)
		}
	}

	return caller(t, unixNetwork, cfg.Server.Socket), func() error {
		cancel()

		return <-done
	}
}

type agyReply struct {
	status     int
	full, body string
}

func agyProxy(t *testing.T, socket string) func(host, message string) agyReply {
	t.Helper()

	authority, err := llmproxy.NewCA(network.AgyOAuthHost)
	if authority == nil {
		t.Fatal(err)

		return nil
	}

	proxy, err := llmproxy.New(authority, llmlink.New(func(ctx context.Context) (net.Conn, error) {
		return new(net.Dialer).DialContext(ctx, unixNetwork, socket)
	}, "workload", "agy:try", func(context.Context) {}), network.AgyOAuthHost)
	requireOK(t, err)

	done := make(chan struct{})

	go func() {
		defer close(done)

		proxy.Run(t.Context())
	}()

	t.Cleanup(func() { <-done })

	roots := x509.NewCertPool()
	roots.AppendCertsFromPEM(authority.CertificatePEM())

	return func(host, message string) agyReply {
		t.Helper()

		var cfg tls.Config

		cfg.ServerName, cfg.RootCAs = host, roots

		tunnel, err := proxy.Dial(t.Context(), host, 443)
		requireOK(t, err)

		conn := tls.Client(tunnel, &cfg)
		_, err = io.WriteString(conn, message)
		requireOK(t, err)

		ans := readAnswer(t, conn, message)
		body, readErr := io.ReadAll(ans.Body)
		closeErr := ans.Body.Close()

		var whole strings.Builder

		ans.Body = io.NopCloser(bytes.NewReader(body))
		writeErr := ans.Write(&whole)
		requireOK(t, errors.Join(readErr, closeErr, writeErr))

		return agyReply{status: ans.StatusCode, full: whole.String(), body: string(body)}
	}
}

// TestAgyUnifiedMarkedTokenAndRenewal proves that POST /token returns only the
// placeholder, two concurrent model requests trigger one renewal that saves the
// new version, and neither marker leaves the server in replies or logs.
func TestAgyUnifiedMarkedTokenAndRenewal(t *testing.T) {
	t.Parallel()

	const (
		oldAccess  = "marker-agy-access-v1"
		oldRefresh = "marker-agy-refresh-v1"
		newAccess  = "marker-agy-access-v2"
		newRefresh = "marker-agy-refresh-v2"
		wantToken  = `{"access_token":"placeholder","expires_in":3600,"token_type":"Bearer"}`
		tokenReq   = "POST /token HTTP/1.1\r\nHost: " + network.AgyOAuthHost + "\r\n" +
			"Content-Type: application/x-www-form-urlencoded\r\nContent-Length: 43\r\n\r\n" +
			"grant_type=refresh_token&refresh_token=fake"
	)

	var (
		logs          bytes.Buffer
		upstreamCalls atomic.Int64
	)

	oldFile := unifiedAgyJSON(oldAccess, oldRefresh, time.Now().Add(2*time.Minute))
	newFile := unifiedAgyJSON(newAccess, newRefresh, time.Now().Add(time.Hour))
	state, values := stateFolder(t), secretstoretest.NewFake(0)
	deployment, secretID := createUnifiedAgy(t, state, values, oldFile)
	refresher := &fakeAgyRefresher{
		next: newFile, calls: atomic.Int64{}, started: make(chan struct{}),
		once: sync.Once{}, release: make(chan struct{}),
	}
	upstream := llmupstreamtest.ServeTLS(
		t,
		agyAPIHost,
		func(writer http.ResponseWriter, req *http.Request) {
			upstreamCalls.Add(1)

			got := req.Header.Values("Authorization")
			if !slices.Equal(got, []string{"Bearer " + newAccess}) {
				t.Errorf("upstream Authorization = %q, want the renewed token alone", got)
			}

			_, _ = io.WriteString(writer, "ok")
		},
	)

	send, stop := startAgyServer(t, &logs, state, values, refresher, upstream)
	ask := agyProxy(t, filepath.Join(state, "link.sock"))

	tok := ask(network.AgyOAuthHost, tokenReq)
	if tok.status != http.StatusOK || tok.body != wantToken || upstreamCalls.Load() != 0 {
		t.Fatalf("token: %d %q upstream=%d", tok.status, tok.body, upstreamCalls.Load())
	}

	answers := sendTwoModelRequests(ask, agyRequest, send, refresher)

	requireOK(t, stop())

	checkAgyRenewalState(t, state, values, deployment, secretID, newFile, refresher.calls.Load(),
		upstreamCalls.Load())
	checkAgyReplies(t, tok, answers, logs.String(),
		oldAccess, oldRefresh, newAccess, newRefresh)
}

func sendTwoModelRequests(
	ask func(host, message string) agyReply, modelReq string,
	send func(target, body string) (int, string), refresher *fakeAgyRefresher,
) [2]agyReply {
	var (
		answers [2]agyReply
		wait    sync.WaitGroup
	)

	for i := range answers {
		wait.Go(func() { answers[i] = ask(network.ModelName, modelReq) })
	}

	<-refresher.started

	for status := ""; !strings.Contains(status, `"requests":2,`); {
		_, status = send("GET /api/v1/server", "")
	}

	<-time.After(50 * time.Millisecond)
	close(refresher.release)
	wait.Wait()

	return answers
}

func checkAgyReplies(
	t *testing.T, tok agyReply, answers [2]agyReply, logged string, markers ...string,
) {
	t.Helper()

	combined := tok.full + answers[0].full + answers[1].full + logged
	for i, ans := range answers {
		if ans.status != http.StatusOK || ans.body != "ok" {
			t.Errorf("answer %d = %d %q", i, ans.status, ans.body)
		}
	}

	for _, marker := range markers {
		if strings.Contains(combined, marker) {
			t.Errorf("marker %q appeared in guest reply or log", marker)
		}
	}
}

func checkAgyRenewalState(
	t *testing.T, state string, values secrets.ValueStore,
	deployment, secretID, wantFile string, refreshes, upstream int64,
) {
	t.Helper()

	if refreshes != 1 || upstream != 2 {
		t.Errorf("refreshes=%d upstream=%d, want 1 and 2", refreshes, upstream)
	}

	item, err := values.Get(t.Context(), secret.Key(deployment, secretID, 2))
	saved, unread := secret.DecodeData(item)

	if errors.Join(err, unread) != nil || saved.Text("signIn") != wantFile {
		t.Errorf("saved version 2 = %q, %v, %v", item, err, unread)
	}

	store, _, err := sqlite.Folder{State: state, Log: nil}.Open(t.Context())
	requireOK(t, err)

	rec, readErr := store.ReadSecret(t.Context(), secretID)
	requireOK(t, errors.Join(readErr, store.Close()))

	if rec.Version != 2 {
		t.Errorf("secret version = %d, want 2", rec.Version)
	}
}

// readAnswer returns the answer to message, which sets whether it has a body.
func readAnswer(t *testing.T, conn io.Reader, message string) *http.Response {
	t.Helper()

	var asked http.Request

	asked.Method, _, _ = strings.Cut(message, " ")

	answer, err := http.ReadResponse(bufio.NewReader(conn), &asked)
	if answer == nil {
		t.Fatal(err)

		return new(http.Response)
	}

	return answer
}

type reportSave func(context.Context, worker.Report) error

func (save reportSave) SaveWorkerReport(ctx context.Context, report worker.Report) error {
	return save(ctx, report)
}

// The server doesn't end while it still saves a worker's report, however long the database
// takes. What cancels the save is the link's, and the store's.
func TestStopDuringReport(t *testing.T) {
	t.Parallel()

	cfg := listenerConfig("127.0.0.1", "")
	cfg.Folders.Store = stateFolder(t)
	cfg.Folders.Link = filepath.Join(cfg.Folders.Store, "link.sock")
	files := serverfiles.New(nil)
	api, err := newAPI(cfg, files)
	requireOK(t, err)

	saving, resume := make(chan struct{}), make(chan struct{})
	reports := workers.New(reportSave(func(context.Context, worker.Report) error {
		close(saving)

		<-resume

		return nil
	}))
	addresses, done := make(chan string, 1), make(chan error, 1)
	log := slog.New(listenerLog{slog.Default().Handler(), addresses, apiListens})
	ctx, stop := context.WithCancel(t.Context())

	defer stop()

	go func() {
		creator := secrets.NewCreator(nil, nil, nil, nil)
		done <- runServer(ctx, log, cfg, new(secrets.WebhookKey), creator, nil, files, api, reports)
	}()

	select {
	case <-addresses:
	case err := <-done:
		t.Fatal(err)
	}

	answered := postReport(t, cfg.Folders.Link)

	<-saving
	stop()

	select {
	case err := <-done:
		t.Fatalf("the server left a save behind: %v", err)
	case <-time.After(saveMargin):
		close(resume)
	}

	requireOK(t, <-done)
	<-answered
}

// A stop can close the real connection before there's an answer.
func postReport(t *testing.T, link string) <-chan struct{} {
	t.Helper()

	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost,
		"http://localhost/v1/worker-reports", strings.NewReader(reportBody))
	requireOK(t, err)
	client := clientTransport(t, unixNetwork, link)
	done := make(chan struct{})

	go func() {
		defer close(done)

		resp, err := client.RoundTrip(req)
		if err == nil {
			_ = resp.Body.Close()
		}
	}()

	return done
}

// lockedItems is a store that opens, and gives out no value. A read says that it's there,
// and waits for unlock, as for a person at a prompt.
type lockedItems struct {
	*secretstoretest.Fake

	reading, unlock chan struct{}
}

func (l lockedItems) Get(context.Context, string) ([]byte, error) {
	close(l.reading)
	<-l.unlock

	return nil, secret.ErrSecretStoreLocked
}

// checkLockedStart expects a server that starts while the read at start waits, and keeps
// running after that fails, with one report and a listener that answers 401.
func checkLockedStart(t *testing.T, cfg config.Config, values *secretstoretest.Fake) {
	t.Helper()

	var logs bytes.Buffer

	locked := lockedItems{values, make(chan struct{}), make(chan struct{})}
	_, hooks, send, stop := serve(t, cfg, slog.NewTextHandler(&logs, nil), locked)

	<-locked.reading

	signed := sign(webhookKey, pullRequest)
	waiting := deliver(t, hooks, "locked", pullRequest, signed)

	close(locked.unlock)

	failed := deliver(t, hooks, "locked", pullRequest, signed)
	status, _ := send("GET /api/v1/secrets", "")

	stop()

	if waiting != http.StatusUnauthorized || failed != http.StatusUnauthorized ||
		status != http.StatusOK || strings.Count(logs.String(), "has no secret") != 1 {
		t.Error("with a locked store:", waiting, failed, status, &logs)
	}
}

// checkRefusedSecrets expects no webhook secret that's too short, or has space at an end,
// and no answer that repeats it.
func checkRefusedSecrets(t *testing.T, send func(target, body string) (int, string)) {
	t.Helper()

	short := webhookKey[1:]
	for _, value := range []string{short, short + "\n", webhookKey + "\n", " " + webhookKey} {
		status, answer := send(createRoute, webhookSecret("hooks", value))
		if status != http.StatusUnprocessableEntity || strings.Contains(answer, short) {
			t.Errorf("%q: %d %s", value, status, answer)
		}
	}
}

// checkRefusedProfile expects no LLM profile with the secret of record.
func checkRefusedProfile(
	t *testing.T, send func(target, body string) (int, string), record string,
) {
	t.Helper()

	var created struct{ ID string }

	requireOK(t, json.Unmarshal([]byte(record), &created))

	status, answer := send("POST /api/v1/llm-profiles",
		`{"provider":"anthropic-api","name":"hooks","secretID":"`+created.ID+`"}`)
	if status < http.StatusBadRequest {
		t.Error("an LLM profile took the secret:", status, answer)
	}
}

// webhookSecret is the request that stores value as a webhook's secret.
func webhookSecret(name, value string) string {
	return `{"name":"` + name + `","type":"github-webhook-secret","data":{"secret":` +
		strconv.Quote(value) + `}}`
}

// Without the listener, nothing reads the webhook's secret. These empty parts would crash.
func TestNoWebhookListener(t *testing.T) {
	t.Parallel()

	_, stop := readWebhookSecret(
		t.Context(), listenerConfig("127.0.0.1", ""), new(secrets.Service), new(secrets.Creator))
	stop()
}
