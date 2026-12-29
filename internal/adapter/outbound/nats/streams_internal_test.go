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
	"strconv"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/nats-io/nats-server/v2/server"
	"github.com/nats-io/nats.go/jetstream"
)

func requireOK(t *testing.T, err error) {
	t.Helper()

	if err != nil {
		t.Fatal(err)
	}
}

func limit(t *testing.T) context.Context {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	t.Cleanup(cancel)

	return ctx
}

// ensured connects as the server does, sets up the stream, and stops the bus at the end.
func ensured(t *testing.T, address, folder string) Bus {
	t.Helper()

	bus, err := Connect(address, "", folder)
	requireOK(t, err)
	t.Cleanup(bus.Stop)
	requireOK(t, bus.EnsureStreams(limit(t)))

	return bus
}

// use runs do with a JetStream client on the bus.
func use(t *testing.T, bus Bus, do func(context.Context, jetstream.JetStream)) {
	t.Helper()

	client, err := jetstream.New(bus.conn)
	if err == nil {
		do(limit(t), client)
	}

	requireOK(t, err)
}

func info(t *testing.T, bus Bus) jetstream.StreamInfo {
	t.Helper()

	var found jetstream.StreamInfo

	use(t, bus, func(ctx context.Context, client jetstream.JetStream) {
		stream, err := client.Stream(ctx, externalStream)
		if err == nil {
			found = *stream.CachedInfo()
		}

		requireOK(t, err)
	})

	return found
}

func publish(t *testing.T, bus Bus) {
	t.Helper()

	use(t, bus, func(ctx context.Context, client jetstream.JetStream) {
		_, err := client.Publish(ctx, "afakt.external.github.1.pull", nil)
		requireOK(t, err)
	})
}

// freeAddresses returns three addresses on loopback that nothing listens on.
func freeAddresses(t *testing.T) []*net.TCPAddr {
	t.Helper()

	var (
		listen net.ListenConfig
		found  []*net.TCPAddr
	)

	for range 3 {
		free, err := listen.Listen(t.Context(), "tcp", "127.0.0.1:0")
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

		opts.ServerName, opts.Host, opts.Port = "n"+strconv.Itoa(index), "127.0.0.1", -1
		// Its own name, so that another test's cluster can't join on a port that it reused.
		opts.Cluster.Name = "test-" + strconv.Itoa(addresses[0].Port)
		opts.Cluster.Host, opts.Cluster.Port = "127.0.0.1", address.Port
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

func TestEnsureStreams(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		address func(*testing.T) string
		copies  int
	}{
		"built-in":         {address: func(*testing.T) string { return "" }, copies: 1},
		"cluster of three": {address: cluster, copies: 3},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			cfg := info(t, ensured(t, test.address(t), "")).Config

			got := fmt.Sprint(cfg.Subjects, cfg.MaxAge, cfg.MaxBytes, cfg.MaxMsgSize, cfg.Discard,
				cfg.Duplicates, cfg.Storage, cfg.Replicas)
			want := fmt.Sprint([]string{"afakt.external.>"}, 72*time.Hour, 64<<20, 9<<10,
				jetstream.DiscardOld, 2*time.Minute, jetstream.FileStorage, test.copies)

			if got != want {
				t.Error("stream:", got, "want:", want)
			}
		})
	}
}

// A cluster of three would accept three copies of a stream that has one.
func TestEnsureStreamsKeepsCopies(t *testing.T) {
	t.Parallel()

	address := cluster(t)
	bus, err := Connect(address, "", "")
	requireOK(t, err)
	t.Cleanup(bus.Stop)

	var old jetstream.StreamConfig

	old.Name, old.Subjects, old.Replicas = externalStream, []string{externalSubjects}, 1

	use(t, bus, func(ctx context.Context, client jetstream.JetStream) {
		_, err := client.CreateStream(ctx, old)
		requireOK(t, err)
	})
	requireOK(t, bus.EnsureStreams(limit(t)))

	cfg := info(t, bus).Config
	if cfg.Replicas != 1 || cfg.MaxAge != externalAge {
		t.Error("copies and age:", cfg.Replicas, cfg.MaxAge)
	}
}

func TestStreamSurvivesRestart(t *testing.T) {
	t.Parallel()

	if folder := os.Getenv("AFAKT_TEST_STREAM"); folder != "" {
		serverStream(t, folder)

		return
	}

	folder := t.TempDir()
	first := ensured(t, "", folder)
	publish(t, first)
	first.Stop()

	if first.srv.Running() {
		t.Error("NATS still running after Stop")
	}

	if got := info(t, ensured(t, "", folder)).State.Msgs; got != 1 {
		t.Error("messages after the restart:", got)
	}
}

// serverStream opens the stream left by a stopped afakt server. Don't call
// EnsureStreams here: that could create a stream that the server never made.
func serverStream(t *testing.T, folder string) {
	t.Helper()

	bus, err := Start(folder)
	requireOK(t, err)
	t.Cleanup(bus.Stop)

	var cfg server.JetStreamConfig

	cfg.StoreDir, cfg.SyncAlways = folder, true
	requireOK(t, bus.srv.EnableJetStream(&cfg))

	const body = "external event"

	action := os.Getenv("AFAKT_TEST_ACTION")
	if action == "publish" {
		use(t, bus, func(ctx context.Context, client jetstream.JetStream) {
			_, err := client.Publish(ctx, "afakt.external.github.1.pull", []byte(body))
			requireOK(t, err)
		})
	} else {
		checkFirstMessage(t, bus, body)
	}

	t.Log(action, body)
}

func TestStartWithoutFolder(t *testing.T) {
	t.Parallel()

	buses := []Bus{ensured(t, "", ""), ensured(t, "", "")}
	if buses[0].folder == buses[1].folder {
		t.Error("both use", buses[0].folder)
	}

	for _, bus := range buses {
		publish(t, bus)
	}

	for _, bus := range buses {
		if got := info(t, bus).State.Msgs; got != 1 {
			t.Error("messages:", got)
		}

		bus.Stop()

		_, err := os.Stat(bus.folder)
		if !os.IsNotExist(err) {
			t.Error("the temporary folder is still there:", err)
		}
	}
}

func TestEmbeddedSync(t *testing.T) {
	t.Parallel()

	bus := ensured(t, "", t.TempDir())
	if !bus.srv.JetStreamConfig().SyncAlways {
		t.Error("JetStream doesn't sync every write")
	}

	if info(t, bus).Config.PersistMode == jetstream.AsyncPersistMode {
		t.Error("asynchronous persistence overrides SyncAlways")
	}

	// Stream files take SyncAlways from the server options, independently of the
	// config in EnsureStreams. Let NATS derive a config from those options too.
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
		use(t, ensured(t, "", folder), func(ctx context.Context, client jetstream.JetStream) {
			_, err := client.Publish(ctx, "afakt.external.github.1.pull", []byte(body))
			requireOK(t, err)
			os.Exit(crashed)
		})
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

	checkFirstMessage(t, ensured(t, "", folder), body)
}

func checkFirstMessage(t *testing.T, bus Bus, body string) {
	t.Helper()

	use(t, bus, func(ctx context.Context, client jetstream.JetStream) {
		stream, err := client.Stream(ctx, externalStream)
		if err != nil {
			t.Fatal(err)

			return
		}

		msg, err := stream.GetMsg(ctx, 1)
		if err != nil {
			t.Fatal(err)
		} else if string(msg.Data) != body {
			t.Errorf("first message: %q", msg.Data)
		}
	})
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

			bus := Bus{srv: srv, conn: nil, folder: t.TempDir(), temporary: true}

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
	if err != nil {
		b.Fatal(err)
	}

	b.Cleanup(bus.Stop)

	err = bus.EnsureStreams(b.Context())
	if err != nil {
		b.Fatal(err)
	}

	client, err := jetstream.New(bus.conn)
	if err != nil {
		b.Fatal(err)

		return
	}

	message := []byte("webhook")
	for b.Loop() {
		_, err = client.Publish(b.Context(), "afakt.external.github.1.pull", message)
		if err != nil {
			b.Fatal(err)
		}
	}
}
