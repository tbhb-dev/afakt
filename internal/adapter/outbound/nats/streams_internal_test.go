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
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/nats-io/nats-server/v2/server"
	"github.com/nats-io/nats.go"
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
	failed := bus.EnsureStreams(limit(t), 10*time.Second)
	requireOK(t, errors.Join(failed.Events, failed.Content))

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

func info(t *testing.T, bus Bus, name string) jetstream.StreamInfo {
	t.Helper()

	var found jetstream.StreamInfo

	use(t, bus, func(ctx context.Context, client jetstream.JetStream) {
		stream, err := client.Stream(ctx, name)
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

			address := test.address(t)
			bus := ensured(t, address, "")
			checkContent(t, bus, test.copies)

			if address != "" {
				checkContent(t, ensured(t, address, ""), test.copies)
			}

			cfg := info(t, bus, externalStream).Config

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

		var bucket jetstream.ObjectStoreConfig

		bucket.Bucket, bucket.Replicas, bucket.TTL = "AFAKT_CONTENT", 1, time.Hour
		_, err = client.CreateObjectStore(ctx, bucket)
		requireOK(t, err)
	})
	failed := bus.EnsureStreams(limit(t), 10*time.Second)
	requireOK(t, errors.Join(failed.Events, failed.Content))

	checkContent(t, bus, 1)

	cfg := info(t, bus, externalStream).Config
	if cfg.Replicas != 1 || cfg.MaxAge != externalAge {
		t.Error("copies and age:", cfg.Replicas, cfg.MaxAge)
	}
}

// Another program on a shared NATS server can own a bucket called CONTENT.
func TestContentLeavesOtherBucket(t *testing.T) {
	t.Parallel()

	bus, err := Connect(cluster(t), "", "")
	requireOK(t, err)
	t.Cleanup(bus.Stop)

	use(t, bus, func(ctx context.Context, client jetstream.JetStream) {
		var cfg jetstream.ObjectStoreConfig

		cfg.Bucket, cfg.MaxBytes, cfg.TTL, cfg.Replicas = "CONTENT", 1<<20, time.Hour, 1
		store, err := client.CreateObjectStore(ctx, cfg)
		requireOK(t, err)
		_, err = store.PutString(ctx, "theirs", "another program's object")
		requireOK(t, err)
	})

	before := info(t, bus, "OBJ_CONTENT")
	requests, err := bus.conn.SubscribeSync("$JS.API.>")
	requireOK(t, err)

	failed := bus.EnsureStreams(limit(t), 10*time.Second)
	requireOK(t, errors.Join(failed.Events, failed.Content))
	checkUnasked(t, bus, requests, "OBJ_CONTENT", "OBJ_AFAKT_CONTENT")

	after := info(t, bus, "OBJ_CONTENT")
	if !reflect.DeepEqual(after.Config, before.Config) || !after.Created.Equal(before.Created) ||
		after.State.LastSeq != before.State.LastSeq || after.State.Msgs != before.State.Msgs {
		t.Errorf("the other bucket changed: %+v, was %+v", after, before)
	}

	use(t, bus, func(ctx context.Context, client jetstream.JetStream) {
		store, err := client.ObjectStore(ctx, "CONTENT")
		requireOK(t, err)

		got, err := store.GetString(ctx, "theirs")
		if err != nil || got != "another program's object" {
			t.Errorf("the other object: %q, %v", got, err)
		}
	})
	checkContent(t, bus, 3)
}

// checkUnasked fails if a JetStream request named the stream unwanted. It also fails if
// none named wanted, because then the subscription saw nothing to judge by.
func checkUnasked(
	t *testing.T, bus Bus, requests *nats.Subscription, unwanted, wanted string,
) {
	t.Helper()
	requireOK(t, bus.conn.Flush())

	waiting, _, err := requests.Pending()
	requireOK(t, err)

	seen := false

	for range waiting {
		request, err := requests.NextMsg(time.Second)
		if err != nil {
			t.Fatal(err)

			return
		}

		tokens := strings.Split(request.Subject, ".")
		if slices.Contains(tokens, unwanted) {
			t.Error("asked about the other bucket:", request.Subject)
		}

		seen = seen || slices.Contains(tokens, wanted)
	}

	if !seen {
		t.Error("saw no request for", wanted)
	}
}

// Exercise every combination of drift in the three mutable settings, then open
// again. Only the first open of a changed configuration may send an update.
func TestContentSettings(t *testing.T) {
	t.Parallel()

	bus := ensured(t, "", "")

	var trace jetstream.ClientTrace

	updates := 0
	trace.RequestSent = func(subject string, payload []byte) {
		if strings.Contains(subject, ".STREAM.UPDATE.") {
			updates++

			if !strings.Contains(string(payload), `"num_replicas":1`) {
				t.Error("update omitted or changed the copy count")
			}
		}
	}

	client, err := jetstream.New(bus.conn, jetstream.WithClientTrace(&trace))
	if err != nil {
		t.Fatal(err)

		return
	}

	ctx := limit(t)
	for mask := range 8 {
		cfg := info(t, bus, "OBJ_AFAKT_CONTENT").Config
		if mask&1 != 0 {
			cfg.MaxAge = time.Hour
		}

		if mask&2 != 0 {
			cfg.MaxBytes = 4096
		}

		if mask&4 != 0 {
			cfg.Discard = jetstream.DiscardOld
		}

		_, err = client.UpdateStream(ctx, cfg)
		requireOK(t, err)

		updates = 0

		requireOK(t, ensureContent(ctx, client))
		requireOK(t, ensureContent(ctx, client))
		checkContent(t, bus, 1)

		if updates != min(mask, 1) {
			t.Errorf("settings %d: %d updates", mask, updates)
		}
	}
}

// Each step that can fail says which bucket it was about.
func TestContentErrorsNameBucket(t *testing.T) {
	t.Parallel()

	bus := ensured(t, "", "")

	for _, test := range []struct {
		request string
		nth     int
		action  string
	}{
		{"INFO", 1, "open AFAKT_CONTENT"},
		{"INFO", 2, "read AFAKT_CONTENT status"},
		{"UPDATE", 1, "update AFAKT_CONTENT MaxBytes, MaxAge or Discard"},
		{"CREATE", 1, "create AFAKT_CONTENT"},
	} {
		use(t, bus, func(ctx context.Context, client jetstream.JetStream) {
			cfg := info(t, bus, "OBJ_AFAKT_CONTENT").Config
			cfg.MaxBytes = 4096 // So that there's something to update.
			_, err := client.UpdateStream(ctx, cfg)
			requireOK(t, err)

			if test.request == "CREATE" {
				requireOK(t, client.DeleteObjectStore(ctx, "AFAKT_CONTENT"))
			}
		})

		ctx, cancel := context.WithCancel(limit(t))
		seen := 0

		var trace jetstream.ClientTrace

		trace.RequestSent = func(subject string, _ []byte) {
			if strings.Contains(subject, ".STREAM."+test.request+".") {
				seen++
				if seen == test.nth {
					cancel()
				}
			}
		}

		client, err := jetstream.New(bus.conn, jetstream.WithClientTrace(&trace))
		if err != nil {
			t.Fatal(err)

			return
		}

		got := fmt.Sprint(ensureContent(ctx, client))
		if got != test.action+": context canceled" {
			t.Error("want a failure to", test.action, "got:", got)
		}

		cancel()
	}
}

func checkContent(t *testing.T, bus Bus, copies int) {
	t.Helper()

	cfg := info(t, bus, "OBJ_AFAKT_CONTENT").Config
	if cfg.Storage != jetstream.FileStorage || cfg.Replicas != copies || cfg.MaxAge != 0 ||
		cfg.MaxBytes != 512<<20 || cfg.Discard != jetstream.DiscardNew {
		t.Errorf("content settings: %+v", cfg)
	}
}

func TestContentFull(t *testing.T) {
	t.Parallel()

	bus := ensured(t, "", "")
	cfg := info(t, bus, "OBJ_AFAKT_CONTENT").Config
	cfg.MaxBytes = 4096

	use(t, bus, func(ctx context.Context, client jetstream.JetStream) {
		_, err := client.UpdateStream(ctx, cfg)
		requireOK(t, err)
		store, err := client.ObjectStore(ctx, "AFAKT_CONTENT")
		requireOK(t, err)

		body := strings.Repeat("x", 2500)
		_, err = store.PutString(ctx, "first", body)
		requireOK(t, err)

		_, err = store.PutString(ctx, "second", body)

		api, ok := errors.AsType[*jetstream.APIError](err)
		if !ok || api.ErrorCode != 10077 {
			t.Errorf("write past limit: %v", err)
		}

		got, err := store.GetString(ctx, "first")
		if err != nil || got != body {
			t.Errorf("first object after refusal: %d bytes, %v", len(got), err)
		}
	})
}

func TestNoJetStream(t *testing.T) {
	t.Parallel()

	bus, err := Start("")
	requireOK(t, err)
	t.Cleanup(bus.Stop)

	// Only the connection, as with a separate server that has JetStream off.
	bus.srv = nil

	failed := bus.EnsureStreams(limit(t), 5*time.Second)
	if failed.Events == nil || failed.Content != nil {
		t.Errorf("want one JetStream failure, got %+v", failed)
	}
}

func TestStreamError(t *testing.T) {
	t.Parallel()

	address := "nats://" + t.Name() + "@example.invalid"

	var api jetstream.APIError

	api.Description, api.ErrorCode = address, 10075
	for _, err := range []error{&api, fmt.Errorf("%s: %w", address, errStreamRequest)} {
		if singleServer(err) || strings.Contains(streamError("read", err).Error(), address) {
			t.Error("retried or exposed the address")
		}
	}
}

func TestContentUnavailable(t *testing.T) {
	t.Parallel()

	bus, err := Connect(cluster(t), "", "")
	requireOK(t, err)
	t.Cleanup(bus.Stop)

	use(t, bus, func(ctx context.Context, client jetstream.JetStream) {
		var cfg jetstream.ObjectStoreConfig

		cfg.Bucket, cfg.Storage, cfg.MaxBytes = "AFAKT_CONTENT", jetstream.MemoryStorage, 4096
		_, err := client.CreateObjectStore(ctx, cfg)
		requireOK(t, err)
	})

	failed := bus.EnsureStreams(limit(t), 5*time.Second)
	requireOK(t, failed.Events)
	publish(t, bus)

	got := info(t, bus, "OBJ_AFAKT_CONTENT").Config
	if !errors.Is(failed.Content, errContentStorage) || got.Storage != jetstream.MemoryStorage ||
		got.MaxBytes != 4096 {
		t.Errorf("memory bucket: %v, %+v", failed.Content, got)
	}
}

func TestEventUnavailable(t *testing.T) {
	t.Parallel()

	bus, err := Connect(cluster(t), "", "")
	requireOK(t, err)
	t.Cleanup(bus.Stop)

	use(t, bus, func(ctx context.Context, client jetstream.JetStream) {
		var cfg jetstream.StreamConfig

		cfg.Name, cfg.Storage = externalStream, jetstream.MemoryStorage
		_, err := client.CreateStream(ctx, cfg)
		requireOK(t, err)
	})

	failed := bus.EnsureStreams(limit(t), 5*time.Second)
	if failed.Events == nil {
		t.Error("updated a memory stream to file storage")
	}

	requireOK(t, failed.Content)
	checkContent(t, bus, 3)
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
	object(t, first, "publish")
	first.Stop()

	if first.srv.Running() {
		t.Error("NATS still running after Stop")
	}

	again := ensured(t, "", folder)
	object(t, again, "read")

	if got := info(t, again, externalStream).State.Msgs; got != 1 {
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
	if action == "seal" {
		use(t, bus, func(ctx context.Context, client jetstream.JetStream) {
			requireOK(t, ensureContent(ctx, client))
			store, err := client.ObjectStore(ctx, "AFAKT_CONTENT")
			requireOK(t, err)
			requireOK(t, store.Seal(ctx))
		})
		t.Log("seal NATS data")

		return
	}

	if action == "publish" {
		use(t, bus, func(ctx context.Context, client jetstream.JetStream) {
			_, err := client.Publish(ctx, "afakt.external.github.1.pull", []byte(body))
			requireOK(t, err)
		})
	} else {
		checkFirstMessage(t, bus, body)
	}

	object(t, bus, action)
	t.Log(action, "NATS data")
}

func object(t *testing.T, bus Bus, action string) {
	t.Helper()
	checkContent(t, bus, 1)

	use(t, bus, func(ctx context.Context, client jetstream.JetStream) {
		store, err := client.ObjectStore(ctx, "AFAKT_CONTENT")
		requireOK(t, err)

		const body = "workload input"

		if action == "publish" {
			_, err = store.PutString(ctx, "input", body)
			requireOK(t, err)

			return
		}

		got, err := store.GetString(ctx, "input")
		if err != nil || got != body {
			t.Errorf("input after restart: %q, %v", got, err)
		}
	})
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
		if got := info(t, bus, externalStream).State.Msgs; got != 1 {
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

	if info(t, bus, externalStream).Config.PersistMode == jetstream.AsyncPersistMode {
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

	failed := bus.EnsureStreams(b.Context(), 5*time.Second)

	err = errors.Join(failed.Events, failed.Content)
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
