// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package supervisor

// Live workload instance fixture wiring a real Supervisor, real afaktworkloadproxy.Module,
// real system control socket, and real vmprovider records.

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/x509"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/afaktworkloadproxy"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/connections"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/control"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/vmprovider"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/handover"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/sockets"
	"go.tbhb.dev/afakt/internal/platform/serverlink"
	"go.tbhb.dev/afakt/internal/platform/serverlink/serverlinktest"
	"go.tbhb.dev/afakt/internal/platform/spiffe"
)

const liveStopOp byte = 'S'

type liveOptions struct {
	outside connections.Dialer
	roots   *x509.CertPool
	creds   []workloads.Credential
}

type liveInstance struct {
	t           *testing.T
	workloadID  string
	controlPath string
	key         []byte
	fixture     *world
	session     *session
	link        *serverlink.Link
	supLog      *record
	proxyLog    *record
	vmDestroyed atomic.Bool
	vmSaved     atomic.Bool
	stopped     chan struct{}
}

type llmCheckResult struct {
	status int
	id     string
	err    error
}

func newLiveProvider(t *testing.T, stateDir string) vmprovider.Provider {
	t.Helper()

	return vmprovider.Provider{
		Binary: "", Assets: "", State: stateDir, Cache: "",
		Logs: "", Sockets: "", Managed: true, Progress: nil,
	}
}

func startLiveInstance(
	t *testing.T, server *liveServer, provider vmprovider.Provider, workloadID string,
) *liveInstance {
	t.Helper()

	return startLiveWith(t, server, provider, workloadID, liveOptions{
		outside: nil, roots: nil, creds: nil,
	})
}

func prepareLiveFolder(
	t *testing.T,
	server *liveServer,
	provider vmprovider.Provider,
	workloadID, instanceID string,
	creds []workloads.Credential,
) workloads.Folder {
	t.Helper()

	server.mu.Lock()
	server.workloads[workloadID] = &liveEntry{
		instanceID: instanceID, ended: atomic.Bool{}, credentials: creds,
	}
	server.mu.Unlock()

	const digest = "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"

	var intent workloads.Intent

	intent.InstanceID, intent.WorkerID = instanceID, restartWorker
	intent.Run, intent.Reservation = 1, 1
	intent.WorkloadID, intent.Image, intent.ImageDigest = workloadID, "alpine@"+digest, digest
	intent.VCPUs, intent.Memory = 1, "1GiB"
	intent.WorkspaceBytes, intent.ScratchBytes = workloads.MinDiskSize, workloads.MinDiskSize

	err := provider.Intend(intent)
	if err != nil {
		t.Fatal(err)
	}

	folder := findFolder(t, provider, workloadID)

	var receipt workloads.ClaimAnswer

	receipt.Receipt.Control, receipt.Receipt.Run = 1, 1
	receipt.Receipt.ClaimedAt = server.wall()
	receipt.Receipt.Command = []string{fixtureShellPath, "-c", "run"}

	err = provider.Received(folder, receipt)
	if err != nil {
		t.Fatal(err)
	}

	return findFolder(t, provider, workloadID)
}

func startLiveWith(
	t *testing.T,
	server *liveServer,
	provider vmprovider.Provider,
	workloadID string,
	opts liveOptions,
) *liveInstance {
	t.Helper()

	_, fixture := newWorld(t, realProxy)
	instanceID := "workload_instance_" + workloadID
	folder := prepareLiveFolder(t, server, provider, workloadID, instanceID, opts.creds)

	inst := &liveInstance{
		t: t, workloadID: workloadID, controlPath: filepath.Join(t.TempDir(), "control"),
		key: make([]byte, control.KeySize), fixture: fixture, session: nil, link: nil,
		supLog: new(record), proxyLog: new(record),
		vmDestroyed: atomic.Bool{}, vmSaved: atomic.Bool{},
		stopped: make(chan struct{}),
	}
	_, _ = rand.Read(inst.key)

	sup := Supervisor{
		Proxy: realProxy(t, folder.Dir), Stderr: inst.supLog, OutputDir: folder.Dir,
		Clock: server.clock, startProxyFn: func(
			pctx context.Context, doc handover.Document,
		) (*proxyProcess, net.Conn, net.Conn, error) {
			return inst.startProxy(pctx, server.clock, doc, opts)
		},
	}

	boot := fixture.instance(t.Context(), http.StatusOK)
	boot.ID, boot.InstanceID, boot.Access = workloadID, instanceID, server.access(workloadID)
	boot.Cause = func(reason string) error {
		return provider.Cause(folder, workloads.Cause{Reason: reason, At: server.wall(), Grace: 0})
	}

	got, err := sup.Supervise(t.Context(), boot)
	if err != nil || got == nil {
		t.Fatal(err)

		return inst
	}

	sess, ok := got.(*session)
	if !ok {
		t.Fatal("unexpected session type")

		return inst
	}

	inst.session = sess
	inst.watchVM(sess)
	t.Cleanup(func() { sess.Close(); <-inst.stopped })
	inst.listenControl()

	return inst
}

// watchVM mirrors vmprovider.supervise: an unexpected session end destroys the VM without Save.
func (inst *liveInstance) watchVM(sess *session) {
	go func() {
		defer close(inst.stopped)

		<-sess.Ended()

		if sess.Err() == nil {
			_ = sess.Save(context.Background())

			inst.vmSaved.Store(true)
		}

		inst.vmDestroyed.Store(true)
	}()
}

func (inst *liveInstance) startProxy(
	ctx context.Context, clock serverlink.Clock, doc handover.Document, opts liveOptions,
) (*proxyProcess, net.Conn, net.Conn, error) {
	guests, childGuests := pair(inst.t)
	servers, childServers := pair(inst.t)
	ctrl, childCtrl := pair(inst.t)

	module, err := inst.buildProxyModule(clock, doc, opts, childGuests, childCtrl, childServers)
	if err != nil {
		return nil, nil, nil, err
	}

	pctx, cancel := context.WithCancel(ctx)
	ran, done := make(chan struct{}), make(chan struct{})

	go func() { defer close(ran); _ = module.Run(pctx) }()

	stop := func() {
		cancel()

		_ = ctrl.Close()
		_ = childCtrl.Close()
		_ = childGuests.Close()
		_ = childServers.Close()
	}

	// The end of ctx kills the built proxy at once, so this one is gone at once too.
	// Its module can still wait to say its last words to a supervisor that reads none.
	go func() {
		defer close(done)

		select {
		case <-pctx.Done():
		case <-ran:
		}

		stop()
	}()

	inst.t.Cleanup(func() { cancel(); <-ran })

	proc := &proxyProcess{process: nil, control: ctrl, done: done, stop: stop}

	return proc, guests, servers, nil
}

func (inst *liveInstance) buildProxyModule(
	clock serverlink.Clock,
	doc handover.Document,
	opts liveOptions,
	childGuests, childCtrl, childServers net.Conn,
) (*afaktworkloadproxy.Module, error) {
	passedGuests, err := sockets.Passed(childGuests)
	if err != nil {
		return nil, err
	}

	passedServers, err := sockets.Passed(childServers)
	if err != nil {
		return nil, err
	}

	var encoded bytes.Buffer

	err = doc.Encode(&encoded)
	if err != nil {
		return nil, err
	}

	logger := slog.New(slog.NewTextHandler(inst.proxyLog, nil))
	inst.link = serverlink.New(serverlink.Config{Clock: clock, Log: logger})

	module, err := afaktworkloadproxy.New(afaktworkloadproxy.Deps{
		Handover: &encoded, Log: logger, Link: inst.link,
		Guests: passedGuests, Control: childCtrl, Servers: passedServers,
		Outside: opts.outside, Roots: opts.roots,
	})
	if err != nil {
		return nil, err
	}

	model, err := newStandInModels(module.Hosts())
	if err != nil {
		return nil, err
	}

	module.RegisterModels(model)

	err = module.RegisterSupervisor(serveOrders(inst.link))
	if err != nil {
		return nil, err
	}

	return module, nil
}

func (inst *liveInstance) listenControl() {
	inst.t.Helper()

	listener, err := sockets.Listen(context.Background(), inst.controlPath)
	if err != nil || listener == nil {
		inst.t.Fatal(err)

		return
	}

	router, err := control.NewRouter(inst.session, slog.New(slog.NewTextHandler(inst.supLog, nil)))
	if err != nil || router == nil {
		_ = listener.Close()

		inst.t.Fatal(err)

		return
	}

	ctx, cancel := context.WithCancel(context.Background())

	go control.Accept(ctx, listener, inst.key, inst.supLog, func(conn net.Conn, op byte) {
		switch op {
		case control.CommandOp:
			router.Serve(ctx, conn)
		case liveStopOp:
			inst.session.Close()

			_, _ = conn.Write([]byte{liveStopOp})
		}
	})

	inst.t.Cleanup(func() { cancel(); _ = listener.Close() })
}

func (inst *liveInstance) stopByControl() error {
	conn, err := sockets.Dial(context.Background(), inst.controlPath)
	if err != nil {
		return err
	}

	defer func() { _ = conn.Close() }()

	_, err = conn.Write(append(slices.Clone(inst.key), liveStopOp))
	if err != nil {
		return fmt.Errorf("write stop op: %w", err)
	}

	var ack [1]byte

	_, err = io.ReadFull(conn, ack[:])
	if err != nil {
		return fmt.Errorf("read stop ack: %w", err)
	}

	return nil
}

func (inst *liveInstance) health() error {
	conn, err := sockets.Dial(context.Background(), inst.controlPath)
	if err != nil {
		return err
	}

	defer func() { _ = conn.Close() }()

	_, err = conn.Write(append(slices.Clone(inst.key), control.CommandOp))
	if err != nil {
		return fmt.Errorf("write command op: %w", err)
	}

	var result guestv1.HealthResult

	return control.Call(
		context.Background(), conn, "health", guestv1.HealthParams{UnderscoreMeta: nil}, &result,
	)
}

func (inst *liveInstance) roundTripLLM() llmCheckResult {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		"http://elsewhere.invalid"+fixtureLLMPath, strings.NewReader("check"))
	if err != nil {
		return llmCheckResult{status: 0, id: "", err: err}
	}

	resp, err := inst.link.Client(spiffe.ServiceLLM).RoundTrip(req)
	if err != nil {
		return llmCheckResult{status: 0, id: "", err: err}
	}

	defer func() { _ = resp.Body.Close() }()

	_, _ = io.Copy(io.Discard, resp.Body)

	return llmCheckResult{status: resp.StatusCode, id: resp.Header.Get("X-Workload-Id"), err: nil}
}

func waitLLMResult(
	results <-chan llmCheckResult, clock *serverlinktest.Clock, late time.Time,
) (llmCheckResult, bool) {
	for time.Now().Before(late) {
		select {
		case got := <-results:
			return got, true
		case <-time.After(2 * time.Millisecond):
			clock.Advance(250 * time.Millisecond)
		}
	}

	return llmCheckResult{status: 0, id: "", err: nil}, false
}

func (inst *liveInstance) checkLLMWhile(clock *serverlinktest.Clock, wantID string) {
	inst.t.Helper()

	var last llmCheckResult

	for late := time.Now().Add(patience); time.Now().Before(late); {
		results := make(chan llmCheckResult, 1)

		go func() { results <- inst.roundTripLLM() }()

		got, received := waitLLMResult(results, clock, late)
		if !received {
			break
		}

		last = got
		if got.err == nil && got.status == http.StatusOK {
			if got.id != wantID {
				inst.t.Fatalf("proxy for %s presented token of %s", wantID, got.id)
			}

			return
		}

		clock.Advance(time.Second)
		time.Sleep(2 * time.Millisecond)
	}

	inst.t.Fatalf("at %s for %s: status=%d id=%q err=%v\nsup=%s\nproxy=%s",
		clock.Now(), wantID, last.status, last.id, last.err,
		inst.supLog.String(), inst.proxyLog.String())
}

func findFolder(t *testing.T, provider vmprovider.Provider, workloadID string) workloads.Folder {
	t.Helper()

	var missing workloads.Folder

	for _, folder := range provider.Instances(context.Background()).Instances {
		if folder.WorkloadID == workloadID {
			return folder
		}
	}

	t.Fatalf("folder for %s not found", workloadID)

	return missing
}
