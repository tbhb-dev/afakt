// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afaktserver_test

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/github"
	"go.tbhb.dev/afakt/internal/modules/github/afaktserver"
	"go.tbhb.dev/afakt/internal/platform/config"
	"go.tbhb.dev/afakt/internal/platform/events/nats"
)

const (
	key     = "a-key-of-the-tests-with-32-bytes"
	payload = `{"number":42,"repository":{"id":1296269},"pull_request":{"head":` +
		`{"sha":"6dcb09b5b57875f334f61aebed695e2e4193db5e"}}}`
)

// The errortype analyzer needs this to know how syscall.Errno is used.
var _ error = syscall.Errno(0)

// logs keeps the log, and hands out the address of the line about the listener.
type logs struct {
	mu        sync.Mutex
	text      strings.Builder
	listening chan string
}

func (l *logs) Write(line []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()

	_, address, found := strings.Cut(string(line), `msg="listening for webhooks" address=`)
	if found {
		l.listening <- strings.TrimSpace(address)
	}

	_, _ = l.text.Write(line) // A Builder returns no error.

	return len(line), nil
}

func (l *logs) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()

	return l.text.String()
}

func secretFile(t *testing.T, contents string) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "webhook-secret")

	err := os.WriteFile(path, []byte(contents), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	return path
}

// deps has a module that listens on a free port of loopback, with the built-in NATS.
func deps(t *testing.T, folder string) (afaktserver.Deps, *logs) {
	t.Helper()

	bus, err := nats.Start(folder)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(bus.Stop)

	said := &logs{mu: sync.Mutex{}, text: strings.Builder{}, listening: make(chan string, 1)}
	cfg := github.DefaultConfig()
	cfg.WebhookAddress, cfg.WebhookPort = "127.0.0.1", 0
	cfg.WebhookSecretFile = secretFile(t, key+"\n")

	return afaktserver.Deps{
		Config: cfg, Log: slog.New(slog.NewTextHandler(said, nil)), Bus: bus,
		Permits: netip.Addr.IsLoopback,
	}, said
}

// run starts the module, and runs it until the test ends.
func run(t *testing.T, deps afaktserver.Deps) {
	t.Helper()

	module, err := afaktserver.New(deps)
	if err != nil {
		t.Fatal(err)

		return
	}

	err = module.Start(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.WithoutCancel(t.Context()))
	ended := make(chan error, 1)

	go func() { ended <- module.Run(ctx) }()

	t.Cleanup(func() {
		cancel()

		select {
		case err := <-ended:
			if err != nil {
				t.Error("Run:", err)
			}
		case <-time.After(10 * time.Second):
			t.Error("Run goes on")
		}
	})
}

// deliver sends a signed pull_request webhook, and returns the status.
func deliver(t *testing.T, address string) int {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		"http://"+address+"/webhooks/github", strings.NewReader(payload))
	if err != nil {
		t.Fatal(err)

		return 0
	}

	mac := hmac.New(sha256.New, []byte(key))
	_, _ = mac.Write([]byte(payload))
	req.Header.Set("X-Hub-Signature-256", "sha256="+hex.EncodeToString(mac.Sum(nil)))
	req.Header.Set("X-Github-Event", "pull_request")
	req.Header.Set("X-Github-Delivery", "72d3162e")

	transport := new(http.Transport)
	transport.DisableKeepAlives = true

	response, err := transport.RoundTrip(req)
	if err != nil {
		t.Fatal(err)

		return 0
	}

	_ = response.Body.Close()

	return response.StatusCode
}

func TestWebhookBecomesEvent(t *testing.T) {
	t.Parallel()

	built, said := deps(t, t.TempDir())
	run(t, built)

	address := <-said.listening

	// The second one repeats the delivery, which gets 202 too and adds no event.
	for range 2 {
		if status := deliver(t, address); status != http.StatusAccepted {
			t.Fatal("a signed webhook gets", status)
		}
	}

	client, err := built.Bus.JetStream()
	if err != nil {
		t.Fatal(err)

		return
	}

	stream, err := client.Stream(t.Context(), "AFAKT_EXTERNAL_EVENTS")
	if err != nil {
		t.Fatal(err)

		return
	}

	if count := stream.CachedInfo().State.Msgs; count != 1 {
		t.Fatal("events:", count)
	}

	message, err := stream.GetMsg(t.Context(), 1)
	if err != nil {
		t.Fatal(err)

		return
	}

	if message.Subject != "afakt.external.github.1296269.pull" ||
		!strings.Contains(string(message.Data), `"id":"github:72d3162e"`) {
		t.Errorf("%s: %s", message.Subject, message.Data)
	}
}

func TestNewRefuses(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		change func(*afaktserver.Deps)
		want   string
	}{
		"an address that Permits refuses": {
			func(built *afaktserver.Deps) { built.Permits = func(netip.Addr) bool { return false } },
			`unauthenticated-bind: github.webhook_address "127.0.0.1"`,
		},
		"an address without Permits": {
			func(built *afaktserver.Deps) { built.Permits = nil },
			`unauthenticated-bind: github.webhook_address "127.0.0.1"`,
		},
		"a name": {
			func(built *afaktserver.Deps) { built.Config.WebhookAddress = "localhost" },
			`github.webhook_address "localhost"`,
		},
		"a secret file that can't be read": {
			func(built *afaktserver.Deps) {
				built.Config.WebhookSecretFile = filepath.Dir(built.Config.WebhookSecretFile)
			},
			"AFAKT_NEXT_WEBHOOKS_GITHUB_SECRET_FILE: ",
		},
		"a secret of 31 bytes": {
			func(built *afaktserver.Deps) {
				built.Config.WebhookSecretFile = secretFile(t, key[1:]+"\n")
			},
			"AFAKT_NEXT_WEBHOOKS_GITHUB_SECRET_FILE: the secret has fewer than 32 bytes",
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			built, _ := deps(t, t.TempDir())
			test.change(&built)

			module, err := afaktserver.New(built)
			if module != nil || err == nil || !strings.Contains(err.Error(), test.want) {
				t.Errorf("New: %v, %v, want an error with %q", module, err, test.want)
			}

			if strings.Contains(test.want, "bind") && !errors.Is(err, config.ErrBind) {
				t.Error("not ErrBind:", err)
			}
		})
	}
}

// Without an address, the module opens no listener, and Run still waits for its context.
func TestNoWebhookAddress(t *testing.T) {
	t.Parallel()

	built, said := deps(t, t.TempDir())
	built.Config.WebhookAddress, built.Permits = "", nil

	module, err := afaktserver.New(built)
	if err != nil {
		t.Fatal(err)

		return
	}

	err = module.Start(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(t.Context())
	ended := make(chan error, 1)

	go func() { ended <- module.Run(ctx) }()

	select {
	case err = <-ended:
		t.Fatal("Run ended before its context:", err)
	case <-time.After(100 * time.Millisecond):
	}

	cancel()

	err = <-ended
	if err != nil || strings.Contains(said.String(), "listening") {
		t.Error(err, said)
	}
}

// Start fails on a taken port, and names both keys.
func TestPortTaken(t *testing.T) {
	t.Parallel()

	taken, err := new(net.ListenConfig).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)

		return
	}

	t.Cleanup(func() { _ = taken.Close() })

	address, err := netip.ParseAddrPort(taken.Addr().String())
	if err != nil {
		t.Fatal(err)
	}

	built, _ := deps(t, t.TempDir())
	built.Config.WebhookPort = address.Port()

	module, err := afaktserver.New(built)
	if err != nil {
		t.Fatal(err)

		return
	}

	err = module.Start(t.Context())
	want := fmt.Sprintf("%s of github.webhook_address and github.webhook_port: ", taken.Addr())

	if !errors.Is(err, syscall.EADDRINUSE) || !strings.Contains(fmt.Sprint(err), want) {
		t.Error("want a taken port, with both keys:", err)
	}
}

// A stream that can't be set up leaves the module listening, and says why.
func TestNoStream(t *testing.T) {
	t.Parallel()

	// A file can't hold JetStream's folder.
	built, said := deps(t, secretFile(t, ""))
	run(t, built)

	if status := deliver(t, <-said.listening); status != http.StatusServiceUnavailable {
		t.Error("a signed webhook without a stream gets", status)
	}

	for _, want := range []string{
		"the stream for external events isn't set up: webhooks may not become events " +
			"until you repair the cause and restart the server",
		"fault=event-stream-unavailable subject=AFAKT_EXTERNAL_EVENTS state=unresolved",
		`source="start the server"`, "turn on JetStream in ",
	} {
		if !strings.Contains(said.String(), want) {
			t.Errorf("the log lacks %q: %s", want, said)
		}
	}
}

// Nothing that holds the module prints the secret.
func TestModuleKeepsSecretUnprinted(t *testing.T) {
	t.Parallel()

	built, _ := deps(t, t.TempDir())

	module, err := afaktserver.New(built)
	if err != nil {
		t.Fatal(err)

		return
	}

	around := struct{ module afaktserver.Module }{*module}

	printed := fmt.Sprintf("%v %+v %#v %v %+v %#v %v %+v %#v",
		module, module, module, *module, *module, *module, around, around, around)
	for _, form := range []string{
		key, fmt.Sprintf("%x", key), strings.Trim(fmt.Sprintf("%d", []byte(key)), "[]"),
	} {
		if strings.Contains(printed, form) {
			t.Error("the module prints the secret:", printed)
		}
	}
}
