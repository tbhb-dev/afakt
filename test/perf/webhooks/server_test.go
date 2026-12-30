// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package webhooks_test

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/github"
	"go.tbhb.dev/afakt/internal/modules/github/afaktserver"
	"go.tbhb.dev/afakt/internal/platform/events/nats"
)

// secretVariable makes the test's binary run the module, with the secret in the file that
// the variable names, instead of the tests.
const secretVariable = "AFAKT_PERF_SECRET_FILE" //nolint:gosec // The name of a variable.

const loopback = "127.0.0.1"

func TestMain(m *testing.M) {
	secret := os.Getenv(secretVariable)
	if secret == "" {
		os.Exit(m.Run())
	}

	err := serve(secret)
	if err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err)

		os.Exit(1)
	}

	os.Exit(0)
}

// addresses hands out the address of the log line about the listener.
type addresses chan string

func (a addresses) Write(line []byte) (int, error) {
	_, address, found := strings.Cut(string(line), `msg="listening for webhooks" address=`)
	if found {
		a <- strings.TrimSpace(address)
	}

	return len(line), nil
}

// serve runs the module with the built-in NATS, and a stand-in for the server's API, until
// a line arrives on stdin. It then ends Run, and says how long that took.
func serve(secret string) error {
	ctx := context.Background()

	folder, err := os.MkdirTemp("", "afakt-perf-*")
	if err != nil {
		return err
	}

	defer func() { _ = os.RemoveAll(folder) }()

	bus, err := nats.Start(folder)
	if err != nil {
		return err
	}

	defer bus.Stop()

	listening := make(addresses, 1)

	module, err := started(ctx, bus, secret, listening)
	if err != nil {
		return err
	}

	api, err := standIn(ctx)
	if err != nil {
		return err
	}

	running, stop := context.WithCancel(ctx)
	defer stop()

	ended := make(chan error, 1)

	go func() { ended <- module.Run(running) }()

	fmt.Println(api)
	fmt.Println(<-listening)

	_, _ = bufio.NewReader(os.Stdin).ReadString('\n')

	began := time.Now()

	stop()

	err = <-ended

	fmt.Println(time.Since(began))
	fmt.Println(events(ctx, bus))

	return err
}

// started builds the module and starts it, on a free port of loopback.
func started(
	ctx context.Context, bus nats.Bus, secret string, listening addresses,
) (*afaktserver.Module, error) {
	cfg := github.DefaultConfig()
	cfg.WebhookAddress, cfg.WebhookPort, cfg.WebhookSecretFile = loopback, 0, secret

	module, err := afaktserver.New(afaktserver.Deps{
		Config: cfg, Log: slog.New(slog.NewTextHandler(listening, nil)), Bus: bus,
		Permits: netip.Addr.IsLoopback,
	})
	if err != nil {
		return nil, err
	}

	return module, module.Start(ctx)
}

// standIn serves what stands for the server's API, and returns its address.
func standIn(ctx context.Context) (string, error) {
	listener, err := new(net.ListenConfig).Listen(ctx, "tcp", loopback+":0")
	if err != nil {
		return "", err
	}

	api := new(http.Server)
	api.ReadHeaderTimeout = time.Second
	api.Handler = http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(writer, `{"status":"ok"}`)
	})

	go func() { _ = api.Serve(listener) }()

	return listener.Addr().String(), nil
}

// events is how many events the stream for external events has.
func events(ctx context.Context, bus nats.Bus) string {
	client, err := bus.JetStream()
	if err != nil {
		return err.Error()
	}

	stream, err := client.Stream(ctx, "AFAKT_EXTERNAL_EVENTS")
	if err != nil {
		return err.Error()
	}

	return strconv.FormatUint(stream.CachedInfo().State.Msgs, 10)
}

// server is the process that runs the module.
type server struct {
	api, webhooks string
	pid           int
	said          *bufio.Scanner
	stdin         io.WriteCloser
}

// line is the next line of the process.
func (s server) line(t *testing.T) string {
	t.Helper()

	if !s.said.Scan() {
		t.Fatal("the server says nothing more:", s.said.Err())
	}

	return s.said.Text()
}

// stop ends Run, and returns how long that took, and how many events the stream has.
func (s server) stop(t *testing.T) (time.Duration, int) {
	t.Helper()

	_, err := io.WriteString(s.stdin, "stop\n")
	if err != nil {
		t.Fatal(err)
	}

	took, err := time.ParseDuration(s.line(t))
	count, countErr := strconv.Atoi(s.line(t))

	err = errors.Join(err, countErr)
	if err != nil {
		t.Fatal(err)
	}

	return took, count
}

// start runs the module in a process of its own.
func start(t *testing.T, secret string) server {
	t.Helper()

	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	t.Cleanup(cancel)

	child := exec.CommandContext(ctx, self) //nolint:gosec // The test's own binary.

	child.Env = append(os.Environ(), secretVariable+"="+secret)
	child.Stderr = os.Stderr

	stdin, err := child.StdinPipe()
	stdout, outErr := child.StdoutPipe()

	err = errors.Join(err, outErr)
	if err == nil {
		err = child.Start()
	}

	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		_ = stdin.Close()

		err := child.Wait()
		if err != nil {
			t.Error("the server:", err)
		}
	})

	found := server{
		api: "", webhooks: "", pid: child.Process.Pid, said: bufio.NewScanner(stdout), stdin: stdin,
	}
	found.api = found.line(t)
	found.webhooks = found.line(t)

	return found
}
