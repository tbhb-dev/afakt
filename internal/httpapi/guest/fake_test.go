// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package guest_test

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/guestclient"
	"go.tbhb.dev/afakt/internal/httpapi/guest"
	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/platform/spiffe/guestcheck"
)

func key(t *testing.T) *ecdsa.PrivateKey {
	t.Helper()

	made, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil || made == nil {
		t.Fatal(err)

		return new(ecdsa.PrivateKey)
	}

	return made
}

// boot makes the certificates of one boot, as each end gets them: an authority of its own, which signs the host's
// certificate with the workload's ID.
func boot(t *testing.T) (guestclient.Identity, guestcheck.Host) {
	t.Helper()

	const workload = "spiffe://boot.test/workload/workload_01made0up"

	var (
		identity guestclient.Identity
		trusted  guestcheck.Host
	)

	uri, err := url.Parse(workload)
	if err != nil {
		t.Fatal(err)
	}

	rootKey, hostKey := key(t), key(t)

	var root, host x509.Certificate

	root.SerialNumber, host.SerialNumber = big.NewInt(1), big.NewInt(2)
	root.NotBefore, root.NotAfter = time.Now(), time.Now().Add(time.Hour)
	host.NotBefore, host.NotAfter = root.NotBefore, root.NotAfter
	root.IsCA, root.BasicConstraintsValid, root.KeyUsage = true, true, x509.KeyUsageCertSign
	host.URIs, host.KeyUsage = []*url.URL{uri}, x509.KeyUsageDigitalSignature

	rootDER, errRoot := x509.CreateCertificate(
		rand.Reader,
		&root,
		&root,
		&rootKey.PublicKey,
		rootKey,
	)

	hostDER, errHost := x509.CreateCertificate(
		rand.Reader,
		&host,
		&root,
		&hostKey.PublicKey,
		rootKey,
	)

	err = errors.Join(errRoot, errHost)
	if err != nil {
		t.Fatal(err)
	}

	authorities := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Headers: nil, Bytes: rootDER})

	trusted, err = guestcheck.Parse(authorities, []byte(workload+"\n"))
	if err != nil {
		t.Fatal(err)
	}

	identity.Certificate.Certificate, identity.Certificate.PrivateKey = [][]byte{hostDER}, hostKey

	return identity, trusted
}

// link is a session between the two ends, over a pipe.
type link struct {
	session *guestclient.Session
	served  chan error // what the guest's Serve returned
}

// join serves mux as the guest of handler, and connects the host to it.
func join(t *testing.T, handler *guest.Handler, mux http.Handler) (link, error) {
	t.Helper()

	hostIdentity, trusted := boot(t)
	hostEnd, guestEnd := net.Pipe()
	ctx, cancel := context.WithCancel(context.Background())
	served := make(chan error, 1)

	go func() { served <- handler.Serve(ctx, guestEnd, trusted, mux) }()

	session, err := guestclient.Connect(context.Background(), hostEnd, hostIdentity)

	t.Cleanup(func() {
		if session != nil {
			_ = session.Close()
		}

		cancel()

		select {
		case err := <-served:
			_ = err // The test looks at it, if it matters.
		case <-time.After(time.Minute):
			t.Error("the guest's end didn't stop")
		}
	})

	return link{session: session, served: served}, err
}

// joined is a session with a guest that does what fake does.
func joined(t *testing.T, fake *fakeGuest) link {
	t.Helper()

	handler, err := guest.New(guest.Deps{Guest: fake})
	if err != nil {
		t.Fatal(err)
	}

	mux := http.NewServeMux()
	handler.RegisterHTTP(mux)

	made, err := join(t, handler, mux)
	if err != nil {
		t.Fatal(err)
	}

	return made
}

// hostile is a session with a guest whose routes are these, after an honest hello.
func hostile(t *testing.T, routes map[string]http.HandlerFunc) *guestclient.Session {
	t.Helper()

	handler, err := guest.New(guest.Deps{Guest: newFake()})
	if err != nil {
		t.Fatal(err)
	}

	mux := http.NewServeMux()
	if routes["POST /v1/hello"] == nil {
		mux.HandleFunc("POST /v1/hello", say(http.StatusOK, "{}"))
	}

	for pattern, route := range routes {
		mux.HandleFunc(pattern, route)
	}

	made, err := join(t, handler, mux)
	if err != nil {
		t.Fatal(err)
	}

	return made.session
}

// say answers with this status and body.
func say(status int, body string) http.HandlerFunc {
	return func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(status)
		_, _ = io.WriteString(writer, body)
	}
}

// hang sends this much of an answer, and then nothing until the host gives up. Without a body, it sends no headers.
func hang(body string) http.HandlerFunc {
	return func(writer http.ResponseWriter, request *http.Request) {
		if body != "" {
			_, _ = io.WriteString(writer, body)
			_ = http.NewResponseController(writer).Flush()
		}

		<-request.Context().Done()
	}
}

// fakeProcess is a task whose end the test decides.
type fakeProcess struct {
	mu     sync.Mutex
	input  bytes.Buffer
	ended  int // the calls of CloseWrite
	size   [2]uint32
	exit   chan struct{}
	once   sync.Once
	code   *int
	stuck  bool // Write waits for the end of the task
	broken bool // Write fails while the task runs
}

func newProcess() *fakeProcess {
	process := new(fakeProcess)
	process.exit = make(chan struct{})

	return process
}

func (p *fakeProcess) ExitCode(ctx context.Context) (*int, error) {
	select {
	case <-p.exit:
		return p.code, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (p *fakeProcess) Write(data []byte) (int, error) {
	if p.stuck {
		<-p.exit

		return 0, io.ErrClosedPipe
	}

	if p.broken {
		return 0, io.ErrClosedPipe
	}

	p.mu.Lock()
	defer p.mu.Unlock()

	_, _ = p.input.Write(data) // A buffer never fails.

	return len(data), nil
}

func (p *fakeProcess) CloseWrite() error {
	p.mu.Lock()
	defer p.mu.Unlock()

	p.ended++

	return nil
}

func (p *fakeProcess) Resize(_ context.Context, width, height uint32) error {
	p.mu.Lock()
	defer p.mu.Unlock()

	p.size = [2]uint32{width, height}

	return nil
}

func (p *fakeProcess) end(code *int) {
	p.once.Do(func() {
		p.code = code
		close(p.exit)
	})
}

func (p *fakeProcess) seen() (string, int, [2]uint32) {
	p.mu.Lock()
	defer p.mu.Unlock()

	return p.input.String(), p.ended, p.size
}

var errReset = errors.New("the connection was reset")

type chunk struct {
	from workloads.GuestStream
	data string
}

// fakeOutput gives what's sent to chunks, and ends with end.
type fakeOutput struct {
	missed uint64
	chunks chan chunk
	end    error // once chunks closes: io.EOF, or a lost log
	closed chan struct{}
	once   sync.Once
}

func (o *fakeOutput) Missed() uint64 { return o.missed }

func (o *fakeOutput) Read(ctx context.Context, data []byte) (workloads.GuestStream, int, error) {
	select {
	case got, more := <-o.chunks:
		if !more {
			return 0, 0, o.end
		}

		return got.from, copy(data, got.data), nil
	case <-ctx.Done():
		return 0, 0, ctx.Err()
	}
}

func (o *fakeOutput) Close() { o.once.Do(func() { close(o.closed) }) }

// fakeGuest records what the handler asks for.
type fakeGuest struct {
	mu        sync.Mutex
	asked     []string
	canceled  []string
	process   *fakeProcess
	output    *fakeOutput
	container workloads.GuestContainer
	command   workloads.GuestCommand
	links     map[string]*fakeLink
	reports   chan workloads.GuestConnection
	closed    []string // the ids of the connections that the guest was told to close
	lookups   chan []byte
	answers   chan []byte
	patch     string
	fails     error                           // of every operation that returns an error
	block     func(ctx context.Context) error // runs inside exec, diff, create and health
}

func newFake() *fakeGuest {
	output := new(fakeOutput)
	output.chunks, output.end, output.closed = make(chan chunk, 16), io.EOF, make(chan struct{})

	fake := new(fakeGuest)
	fake.process, fake.output, fake.patch = newProcess(), output, "the patch"
	fake.links, fake.reports = map[string]*fakeLink{}, make(chan workloads.GuestConnection, 16)
	fake.lookups, fake.answers = make(chan []byte, 16), make(chan []byte, 16)

	return fake
}

func (f *fakeGuest) Hello(context.Context) error { return f.note("hello") }

func (f *fakeGuest) Health(ctx context.Context) (workloads.GuestHealth, error) {
	return workloads.GuestHealth{Uptime: time.Second, ContainerdReady: true},
		errors.Join(f.note("health"), f.wait(ctx))
}

func (f *fakeGuest) SetClock(_ context.Context, now time.Time) error {
	return f.note("clock " + now.UTC().Format(time.RFC3339))
}

func (f *fakeGuest) CreateContainer(
	ctx context.Context, container workloads.GuestContainer,
) (workloads.GuestSecurity, error) {
	f.mu.Lock()
	f.container = container
	f.mu.Unlock()

	err := f.note("create")
	if err == nil {
		err = f.wait(ctx)
	}

	return container.Security, err
}

func (f *fakeGuest) StartContainer(_ context.Context, start workloads.GuestStart) (bool, error) {
	return true, f.note("start " + start.Container + " " + start.TaskID)
}

func (f *fakeGuest) ContainerExit(
	_ context.Context,
	name string,
) (workloads.GuestExitWaiter, error) {
	wait := func(ctx context.Context) (workloads.GuestContainerExit, error) {
		code, err := f.process.ExitCode(ctx)

		return workloads.GuestContainerExit{
			Reason: "exited", Code: code, Started: time.UnixMilli(1), Finished: time.UnixMilli(2),
		}, err
	}

	return wait, f.note("exit of " + name)
}

func (f *fakeGuest) SignalContainer(
	_ context.Context,
	name string,
	signal workloads.GuestSignal,
) error {
	return f.note("signal " + name + " " + string(signal))
}

func (f *fakeGuest) Exec(ctx context.Context, command workloads.GuestCommand) (bool, error) {
	f.mu.Lock()
	f.command = command
	f.mu.Unlock()

	err := f.note("exec " + command.ID)
	if err == nil {
		err = f.wait(ctx)
	}

	return true, err
}

func (f *fakeGuest) Task(
	_ context.Context,
	taskID string,
	offset int64,
) (workloads.GuestTask, error) {
	if taskID == "gone" {
		return workloads.GuestTask{}, &workloads.GuestError{
			Kind:   workloads.GuestNotFound,
			Reason: "no_task",
			Err:    errGone,
		}
	}

	task := workloads.GuestTask{Process: f.process, Output: nil}
	if offset >= 0 {
		task.Output = f.output
	}

	return task, f.note("task " + taskID)
}

func (f *fakeGuest) SignalTask(_ context.Context, id string, signal workloads.GuestSignal) error {
	return f.note("signal " + id + " " + string(signal))
}

func (f *fakeGuest) Cancel(id string) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.canceled = append(f.canceled, id)
}

func (f *fakeGuest) Hydrate(
	ctx context.Context, request workloads.GuestHydration,
) (workloads.WorkspaceStatus, error) {
	repository := ""
	if request.Git != nil {
		repository = " " + request.Git.Repository
	}

	err := f.note("hydrate" + repository)
	if err == nil {
		err = f.wait(ctx)
	}

	var status workloads.WorkspaceStatus
	if request.Git != nil {
		status.Commit, status.Branch = strings.Repeat("a", 40), request.Git.Branch
	}

	return status, err
}

func (f *fakeGuest) Diff(
	ctx context.Context,
	_ string,
	patch io.Writer,
) (workloads.GuestDiff, error) {
	err := f.note("diff")
	if err == nil {
		_, err = io.WriteString(patch, f.patch)
	}

	if err == nil {
		err = f.wait(ctx)
	}

	return workloads.GuestDiff{NestedRepositories: []string{"nested"}, IgnoredNewFiles: 1}, err
}

func (f *fakeGuest) Shutdown(_ context.Context, grace time.Duration) ([]string, error) {
	return []string{"workspace", "home"}, f.note("shutdown " + grace.String())
}

// fakeLink is a connection of a program, with the two ends that the test has: program and the guest's handlers.
type fakeLink struct {
	sent      *io.PipeReader // what the program sends
	sending   *io.PipeWriter
	got       *io.PipeReader // what the program receives
	receiving *io.PipeWriter
	done      chan struct{}
	closing   sync.Once
}

// reset is the end of a connection that breaks.
func (l *fakeLink) reset() {
	l.closing.Do(func() {
		_ = l.sending.CloseWithError(errReset)
		_ = l.sent.CloseWithError(errReset)
		_ = l.receiving.CloseWithError(errReset)
		close(l.done)
	})
}

func (f *fakeGuest) NextLookup(ctx context.Context) ([]byte, error) {
	select {
	case query := <-f.lookups:
		return query, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (f *fakeGuest) AnswerLookup(answer []byte) { f.answers <- answer }

func (f *fakeGuest) NextConnection(ctx context.Context) (workloads.GuestConnection, error) {
	select {
	case next := <-f.reports:
		return next, nil
	case <-ctx.Done():
		return workloads.GuestConnection{}, ctx.Err()
	}
}

func (f *fakeGuest) Connection(_ context.Context, id string) (workloads.GuestLink, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	link, found := f.links[id]
	if !found {
		var none workloads.GuestLink

		return none, &workloads.GuestError{
			Kind: workloads.GuestNotFound, Reason: "no_connection", Err: errGone,
		}
	}

	return workloads.GuestLink{Sent: link.sent, Received: link.receiving, Done: link.done}, nil
}

func (f *fakeGuest) CloseConnection(id string) {
	f.mu.Lock()
	link := f.links[id]
	f.closed = append(f.closed, id)
	f.mu.Unlock()

	if link != nil {
		link.reset()
	}
}

func (f *fakeGuest) note(what string) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.asked = append(f.asked, what)

	return f.fails
}

func (f *fakeGuest) notes() ([]string, []string) {
	f.mu.Lock()
	defer f.mu.Unlock()

	return append([]string(nil), f.asked...), append([]string(nil), f.canceled...)
}

func (f *fakeGuest) wait(ctx context.Context) error {
	if f.block != nil {
		return f.block(ctx)
	}

	return nil
}

// connect makes a program's connection to a name, and reports it.
func (f *fakeGuest) connect(connectionID, name string, port uint16) *fakeLink {
	link := new(fakeLink)
	link.sent, link.sending = io.Pipe()
	link.got, link.receiving = io.Pipe()
	link.done = make(chan struct{})

	f.mu.Lock()
	f.links[connectionID] = link
	f.mu.Unlock()

	f.reports <- workloads.GuestConnection{ID: connectionID, Name: name, Port: port}

	return link
}

func (f *fakeGuest) closedConnections() []string {
	f.mu.Lock()
	defer f.mu.Unlock()

	return append([]string(nil), f.closed...)
}
