// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package nats

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/nats-io/nats-server/v2/server"
	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"
	"pgregory.net/rapid"
)

// A stream of the tests' own.
const (
	testStream  = "TEST_EVENTS"
	testSubject = "test.events"
	loopback    = "127.0.0.1"
)

func requireOK(test interface {
	Helper()
	Fatal(args ...any)
}, err error,
) {
	test.Helper()

	if err != nil {
		test.Fatal(err)
	}
}

func limit(t *testing.T) context.Context {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	t.Cleanup(cancel)

	return ctx
}

// testConfig has the settings of the test's stream.
func testConfig(name string) jetstream.StreamConfig {
	var cfg jetstream.StreamConfig

	cfg.Name, cfg.Subjects = name, []string{testSubject}
	if name != testStream {
		cfg.Subjects = []string{testSubject + "." + name}
	}

	cfg.MaxAge, cfg.MaxBytes, cfg.Storage = time.Hour, 1<<20, jetstream.FileStorage

	return cfg
}

// streaming is a bus with its client for JetStream.
type streaming struct {
	bus    Bus
	client jetstream.JetStream
}

func streams(t *testing.T, bus Bus) streaming {
	t.Helper()

	client, err := bus.JetStream()
	requireOK(t, err)

	return streaming{bus: bus, client: client}
}

// connected connects as a server does, turns on streams, and stops the bus at the end.
func connected(t *testing.T, address, folder string) streaming {
	t.Helper()

	bus, err := Connect(address, "", folder)
	requireOK(t, err)
	t.Cleanup(bus.Stop)
	requireOK(t, bus.EnableStreams())

	return streams(t, bus)
}

// ensured is the built-in NATS with the test's stream set up.
func ensured(t *testing.T, folder string) streaming {
	t.Helper()

	found := connected(t, "", folder)
	requireOK(t, EnsureStream(limit(t), found.client, testConfig(testStream)))

	return found
}

func info(t *testing.T, client jetstream.JetStream, name string) jetstream.StreamInfo {
	t.Helper()

	var found jetstream.StreamInfo

	stream, err := client.Stream(limit(t), name)
	if err != nil {
		t.Fatal(err)

		return found
	}

	return *stream.CachedInfo()
}

func publish(t *testing.T, client jetstream.JetStream, body string) {
	t.Helper()

	_, err := client.Publish(limit(t), testSubject, []byte(body))
	requireOK(t, err)
}

// freeAddresses returns three addresses on loopback that nothing listens on.
func freeAddresses(t *testing.T) []*net.TCPAddr {
	t.Helper()

	var (
		listen net.ListenConfig
		found  []*net.TCPAddr
	)

	for range 3 {
		free, err := listen.Listen(t.Context(), "tcp", loopback+":0")
		if err != nil {
			t.Fatal(err)

			return nil
		}

		// Held until all three have one, so that they differ.
		defer func() { requireOK(t, free.Close()) }()

		address, ok := free.Addr().(*net.TCPAddr)
		if !ok {
			t.Fatal("no TCP address")
		}

		found = append(found, address)
	}

	return found
}

// startCluster starts three members on loopback. It returns false if one couldn't, because
// something else can take a free port before its member does.
func startCluster(t *testing.T) ([]*server.Server, bool) {
	t.Helper()

	addresses := freeAddresses(t)
	routes := make([]string, len(addresses))

	for index, address := range addresses {
		routes[index] = "nats://" + address.String()
	}

	members := make([]*server.Server, len(addresses))

	for index, address := range addresses {
		var opts server.Options

		opts.ServerName, opts.Host, opts.Port = "n"+strconv.Itoa(index), loopback, -1
		// Its own name, so that another test's cluster can't join on a port that it reused.
		opts.Cluster.Name = "test-" + strconv.Itoa(addresses[0].Port)
		opts.Cluster.Host, opts.Cluster.Port = loopback, address.Port
		opts.Routes = server.RoutesFromStr(strings.Join(routes, ","))
		opts.JetStream, opts.StoreDir, opts.NoSigs = true, t.TempDir(), true

		member, err := server.NewServer(&opts)
		if err != nil {
			t.Fatal(err)
		}

		t.Cleanup(member.Shutdown)

		members[index] = member

		go member.Start()

		if !member.ReadyForConnections(5 * time.Second) {
			for _, started := range members[:index+1] {
				started.Shutdown()
			}

			return nil, false
		}
	}

	return members, true
}

// cluster runs a NATS cluster of three, as one outside, and returns an address.
func cluster(t *testing.T) string {
	t.Helper()

	members, started := startCluster(t)
	for range 3 {
		if !started {
			members, started = startCluster(t)
		}
	}

	// JetStream can place three copies once its leader knows all three.
	for ctx := limit(t); started; {
		for _, member := range members {
			if member.JetStreamIsLeader() && len(member.JetStreamClusterPeers()) == len(members) {
				return member.ClientURL()
			}
		}

		select {
		case <-ctx.Done():
			started = false
		case <-time.After(50 * time.Millisecond):
		}
	}

	t.Fatal("the cluster has no leader that knows all three")

	return ""
}

// Every order of two calls, on a stream that's new or has one or three copies, with
// every number of copies that a caller might put into its config. A cluster of three
// would accept a change of the copies, so only EnsureStream keeps them.
func TestEnsureStreamCopies(t *testing.T) {
	t.Parallel()

	asked := []int{0, 1, ClusterCopies}

	for name, test := range map[string]struct {
		address func(*testing.T) string
		// had is the copies of the stream before the first call, or 0 without a stream.
		had  []int
		most int
	}{
		"built-in":         {address: func(*testing.T) string { return "" }, had: []int{0, 1}, most: 1},
		"cluster of three": {address: cluster, had: []int{0, 1, 3}, most: 3},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			client := connected(t, test.address(t), "").client

			for _, had := range test.had {
				for _, first := range asked {
					for _, second := range asked {
						checkCopies(t, client, had, test.most, first, second)
					}
				}
			}
		})
	}
}

// checkCopies calls EnsureStream twice, and compares the stream with what it should be.
func checkCopies(t *testing.T, client jetstream.JetStream, had, most, first, second int) {
	t.Helper()

	name := fmt.Sprintf("COPIES_%d_%d_%d", had, first, second)
	cfg := testConfig(name)
	want := had

	if had == 0 {
		want = most
	} else {
		cfg.Replicas = had
		_, err := client.CreateStream(limit(t), cfg)
		requireOK(t, err)
	}

	for call, copies := range []int{first, second} {
		cfg.Replicas, cfg.MaxAge = copies, time.Duration(call+2)*time.Hour
		requireOK(t, EnsureStream(limit(t), client, cfg))

		got := info(t, client, name).Config
		if got.Replicas != want || got.MaxAge != cfg.MaxAge ||
			got.Storage != jetstream.FileStorage {
			t.Errorf("%s, call %d: %d copies and age %v, want %d and %v",
				name, call, got.Replicas, got.MaxAge, want, cfg.MaxAge)
		}
	}

	requireOK(t, client.DeleteStream(limit(t), name))
}

// A stream that keeps its data in memory can't switch to files. It stays as it was.
func TestEnsureStreamRefused(t *testing.T) {
	t.Parallel()

	client := connected(t, cluster(t), "").client

	cfg := testConfig(testStream)
	cfg.Storage = jetstream.MemoryStorage
	_, err := client.CreateStream(limit(t), cfg)
	requireOK(t, err)

	err = EnsureStream(limit(t), client, testConfig(testStream))
	refused(t, err, "update TEST_EVENTS: ")

	if got := info(t, client, testStream).Config.Storage; got != jetstream.MemoryStorage {
		t.Error("storage:", got)
	}

	other := testConfig("OTHER")
	other.Subjects = []string{testSubject} // The first stream has it.

	err = EnsureStream(limit(t), client, other)
	refused(t, err, "create OTHER: ")
}

func refused(t *testing.T, err error, action string) {
	t.Helper()

	if !errors.Is(err, errStreamRequest) || !strings.HasPrefix(fmt.Sprint(err), action) {
		t.Errorf("want a refusal to %q, got %v", action, err)
	}
}

func TestEnableStreams(t *testing.T) {
	t.Parallel()

	bus, err := Start("")
	requireOK(t, err)
	t.Cleanup(bus.Stop)

	client := streams(t, bus).client

	err = EnsureStream(limit(t), client, testConfig(testStream))
	if !errors.Is(err, nats.ErrNoResponders) && !errors.Is(err, jetstream.ErrJetStreamNotEnabled) {
		t.Error("before EnableStreams:", err)
	}

	// Modules may turn it on at the same time.
	results := make(chan error)

	for range 8 {
		go func() { results <- bus.EnableStreams() }()
	}

	for range 8 {
		requireOK(t, <-results)
	}

	requireOK(t, EnsureStream(limit(t), client, testConfig(testStream)))
	publish(t, client, "kept")
	requireOK(t, bus.EnableStreams())

	if got := info(t, client, testStream).State.Msgs; got != 1 {
		t.Error("messages after another call:", got)
	}
}

// NATS counts JetStream as on even after it failed to start, so a call that asked
// NATS would report success.
func TestEnableStreamsKeepsFailure(t *testing.T) {
	t.Parallel()

	folder := filepath.Join(t.TempDir(), "nats")
	requireOK(t, os.WriteFile(folder, nil, 0o600))

	bus, err := Start(folder)
	requireOK(t, err)
	t.Cleanup(bus.Stop)

	for call := range 2 {
		err = bus.EnableStreams()
		if err == nil || !strings.HasPrefix(err.Error(), "turn on JetStream in "+folder+": ") {
			t.Errorf("call %d: %v", call, err)
		}
	}
}

// outside runs a NATS server on loopback with JetStream off, as one outside.
func outside(t *testing.T) *server.Server {
	t.Helper()

	var opts server.Options

	opts.Host, opts.Port, opts.NoSigs = loopback, -1, true

	srv, err := server.NewServer(&opts)
	if err != nil {
		t.Fatal(err)

		return nil
	}

	t.Cleanup(srv.Shutdown)

	go srv.Start()

	if !srv.ReadyForConnections(5 * time.Second) {
		t.Fatal("the server isn't ready")
	}

	return srv
}

// A server outside keeps its settings: here JetStream stays off.
func TestEnableStreamsLeavesOtherServer(t *testing.T) {
	t.Parallel()

	srv := outside(t)
	client := connected(t, srv.ClientURL(), "").client

	if srv.JetStreamEnabled() {
		t.Error("JetStream is on")
	}

	err := EnsureStream(limit(t), client, testConfig(testStream))
	if !errors.Is(err, nats.ErrNoResponders) && !errors.Is(err, jetstream.ErrJetStreamNotEnabled) {
		t.Error("with JetStream off:", err)
	}
}

// The server here asks for nothing, so only the missing file can fail the connection.
func TestConnectReadsCredentials(t *testing.T) {
	t.Parallel()

	bus, err := Connect(outside(t).ClientURL(), filepath.Join(t.TempDir(), "missing.creds"), "")
	if !errors.Is(err, errConnect) {
		bus.Stop()
		t.Error("connected without the credentials file:", err)
	}
}

var errElsewhere = errors.New("an error from elsewhere")

// Whatever a remote server or the address says stays out of the text.
func TestStreamError(t *testing.T) {
	t.Parallel()

	safe := []error{
		nats.ErrNoResponders, jetstream.ErrNoStreamResponse, jetstream.ErrJetStreamNotEnabled,
		jetstream.ErrJetStreamNotEnabledForAccount, context.DeadlineExceeded, context.Canceled,
	}

	rapid.Check(t, func(run *rapid.T) {
		remote := "remote-" + rapid.String().Draw(run, "remote")

		var api jetstream.APIError

		api.Description = remote
		api.ErrorCode = rapid.SampledFrom([]jetstream.ErrorCode{0, 10074, 10075, 10077}).
			Draw(run, "code")

		kept := rapid.SampledFrom(safe).Draw(run, "kept")
		other := fmt.Errorf("%w: %s", errElsewhere, remote)
		cause := rapid.SampledFrom([]error{&api, other, kept}).Draw(run, "cause")
		err := fmt.Errorf("%s: %w", remote, cause)

		got := StreamError("read", err)
		if strings.Contains(got.Error(), "remote-") {
			run.Error("exposed the server's text:", got)
		}

		// The code of a refusal stays, and so does a cause that says nothing remote. Some
		// of the client's own errors carry a code too.
		found, refused := errors.AsType[*jetstream.APIError](cause)
		switch {
		case errors.Is(cause, kept):
			if !errors.Is(got, kept) {
				run.Error("lost the cause:", got)
			}
		case refused:
			if !strings.HasSuffix(got.Error(), "(code "+strconv.Itoa(int(found.ErrorCode))+")") {
				run.Error("lost the code:", got)
			}
		}

		if SingleServer(err) != (refused && found.ErrorCode == 10074) {
			run.Error("single server:", cause, SingleServer(err))
		}
	})
}

// Whatever order a server publishes, sets up its stream and restarts in, the built-in
// NATS has every confirmed message, and one copy of the stream.
func TestStreamSurvivesRestart(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(run *rapid.T) {
		folder := t.TempDir()
		server := ensured(t, folder)
		sent := []string{}
		steps := rapid.SliceOfN(rapid.SampledFrom([]string{"publish", "ensure", "restart"}), 1, 5).
			Draw(run, "steps")

		for _, step := range append(steps, "restart") {
			switch step {
			case "publish":
				body := strconv.Itoa(len(sent))
				publish(t, server.client, body)
				sent = append(sent, body)
			case "ensure":
				requireOK(run, EnsureStream(limit(t), server.client, testConfig(testStream)))
			default:
				server.bus.Stop()

				if server.bus.srv.Running() {
					run.Error("NATS still running after Stop")
				}

				// Without EnsureStream, which would create a stream that's gone.
				server = connected(t, "", folder)
			}
		}

		got := info(t, server.client, testStream)
		if got.Config.Replicas != 1 || got.State.Msgs != uint64(len(sent)) {
			run.Errorf("%d copies and %d messages, want 1 and %d",
				got.Config.Replicas, got.State.Msgs, len(sent))
		}

		for index, body := range sent {
			checkMessage(t, server.client, uint64(index)+1, body)
		}

		server.bus.Stop()
	})
}

func TestStartWithoutFolder(t *testing.T) {
	t.Parallel()

	servers := []streaming{ensured(t, ""), ensured(t, "")}
	if servers[0].bus.folder == servers[1].bus.folder {
		t.Error("both use", servers[0].bus.folder)
	}

	for _, server := range servers {
		publish(t, server.client, "one")
	}

	for _, server := range servers {
		if got := info(t, server.client, testStream).State.Msgs; got != 1 {
			t.Error("messages:", got)
		}

		server.bus.Stop()

		_, err := os.Stat(server.bus.folder)
		if !os.IsNotExist(err) {
			t.Error("the temporary folder is still there:", err)
		}
	}
}

func TestEmbeddedSync(t *testing.T) {
	t.Parallel()

	built := ensured(t, t.TempDir())
	if !built.bus.srv.JetStreamConfig().SyncAlways {
		t.Error("JetStream doesn't sync every write")
	}

	if info(t, built.client, testStream).Config.PersistMode == jetstream.AsyncPersistMode {
		t.Error("asynchronous persistence overrides SyncAlways")
	}

	// Stream files take SyncAlways from the server options, independently of the
	// config in EnableStreams. Let NATS derive a config from those options too.
	other, err := Start("")
	requireOK(t, err)
	t.Cleanup(other.Stop)

	var cfg server.JetStreamConfig

	cfg.StoreDir = other.folder
	requireOK(t, other.srv.EnableJetStream(&cfg))

	if !other.srv.JetStreamConfig().SyncAlways {
		t.Error("the server doesn't sync every write")
	}
}

// A real child exits after JetStream confirms the message, without running Stop.
// This tests a process crash. The operating system and its disk cache stay up,
// so it says nothing about a loss of power.
func TestStreamSurvivesCrash(t *testing.T) {
	t.Parallel()

	const (
		key     = "AFAKT_TEST_NATS_FOLDER"
		crashed = 23
		body    = "webhook"
	)

	if folder := os.Getenv(key); folder != "" {
		publish(t, ensured(t, folder).client, body)
		os.Exit(crashed)
	}

	folder := t.TempDir()
	self, err := os.Executable()
	requireOK(t, err)

	child := new(exec.Cmd)
	child.Path = self
	child.Args = []string{self, "-test.run=^TestStreamSurvivesCrash$", "-test.timeout=20s"}

	child.Env = append(os.Environ(), key+"="+folder, "HOME="+t.TempDir())

	output, err := child.CombinedOutput()
	if child.ProcessState == nil || child.ProcessState.ExitCode() != crashed {
		t.Fatalf("child didn't exit after confirmation: %v\n%s", err, output)
	}

	checkMessage(t, connected(t, "", folder).client, 1, body)
}

func checkMessage(t *testing.T, client jetstream.JetStream, sequence uint64, body string) {
	t.Helper()

	stream, err := client.Stream(limit(t), testStream)
	if err != nil {
		t.Fatal(err)

		return
	}

	msg, err := stream.GetMsg(limit(t), sequence)
	if err != nil {
		t.Fatal(err)
	} else if string(msg.Data) != body {
		t.Errorf("message %d: %q, want %q", sequence, msg.Data, body)
	}
}

// Hold the first Shutdown at its last notice, after it releases the server lock.
// A second Shutdown returns immediately even though WaitForShutdown still blocks.
type pausedShutdown struct {
	server.Logger

	srv    *server.Server
	resume chan struct{}
}

func (p pausedShutdown) Noticef(string, ...any) {
	if !p.srv.Running() {
		<-p.resume
	}
}

func TestShutdownWaits(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		bus, err := Start("")
		requireOK(t, err)

		synctest.Wait()

		resume := make(chan struct{})
		bus.srv.SetLogger(pausedShutdown{nil, bus.srv, resume}, false, false)

		go bus.srv.Shutdown()

		synctest.Wait()

		stopped := make(chan struct{})

		go func() {
			bus.Stop()
			close(stopped)
		}()

		synctest.Wait()

		select {
		case <-stopped:
			t.Error("Stop returned before NATS shut down")
		default:
		}

		_, err = os.Stat(bus.folder)
		if err != nil {
			t.Error("folder removed before NATS shut down:", err)
		}

		close(resume)
		<-stopped

		_, err = os.Stat(bus.folder)
		if !os.IsNotExist(err) {
			t.Error("folder left after Stop:", err)
		}
	})
}

func TestFailedStart(t *testing.T) {
	t.Parallel()

	for _, ready := range []bool{false, true} {
		synctest.Test(t, func(t *testing.T) {
			var opts server.Options

			opts.DontListen, opts.NoSigs = true, true
			srv, err := server.NewServer(&opts)
			requireOK(t, err)

			// Either startup hasn't run yet, or it completed but NATS stopped
			// before the in-process connection could open.
			if ready {
				srv.Start()
				srv.Shutdown()
			}

			bus := Bus{srv: srv, conn: nil, folder: t.TempDir(), temporary: true, streams: nil}

			_, err = bus.connect()
			if err == nil || errors.Is(err, errNotReady) == ready {
				t.Errorf("ready %t: unexpected start error: %v", ready, err)
			}

			srv.WaitForShutdown()

			_, err = os.Stat(bus.folder)
			if !os.IsNotExist(err) {
				t.Error("folder left after a failed start:", err)
			}
		})
	}
}

func BenchmarkConfirmedPublish(b *testing.B) {
	bus, err := Start(b.TempDir())
	requireOK(b, err)
	b.Cleanup(bus.Stop)
	requireOK(b, bus.EnableStreams())

	client, err := bus.JetStream()
	if err != nil {
		b.Fatal(err)

		return
	}

	requireOK(b, EnsureStream(b.Context(), client, testConfig(testStream)))

	message := []byte("webhook")
	for b.Loop() {
		_, err = client.Publish(b.Context(), testSubject, message)
		if err != nil {
			b.Fatal(err)
		}
	}
}
