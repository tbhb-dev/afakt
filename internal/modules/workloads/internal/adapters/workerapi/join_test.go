// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workerapi_test

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/secrets"
	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/app"
	"go.tbhb.dev/afakt/internal/platform/atomicfile"
	"go.tbhb.dev/afakt/internal/platform/joinstring"
	"go.tbhb.dev/afakt/internal/platform/spiffe"
	"go.tbhb.dev/afakt/internal/platform/spiffe/spiffetest"
)

var errFull = errors.New("the disk is full")

// join joins the worker of a home, as one start of its program.
func join(
	t *testing.T, server *stand, computer *home, pasted workloads.CredentialToken, name string,
) (app.Joined, error) {
	t.Helper()

	return app.NewJoiner(computer.member(server)).Join(t.Context(), pasted, who(name))
}

// joined returns a home whose worker has joined.
func joined(t *testing.T, server *stand) *home {
	t.Helper()

	computer := newHome(t)

	got, err := join(t, server, computer, server.invitation(tokenName), "studio")
	if err != nil || got.Missing != nil {
		t.Fatal(err, got.Missing)
	}

	return computer
}

func TestJoin(t *testing.T) {
	t.Parallel()

	server := start(t)
	computer := newHome(t)
	got, err := join(t, server, computer, server.invitation(tokenName), "studio")

	want := app.Joined{
		WorkerID: firstWorker, Address: server.address, TrustDomain: domainName, Missing: nil,
	}
	if err != nil || got != want {
		t.Fatalf("joined %+v, %v", got, err)
	}

	record, err := computer.folder().Read()
	if err != nil || record.WorkerID != firstWorker || record.Address != server.address {
		t.Errorf("the file has %+v, %v", record, err)
	}

	joinedOverTwo(t, server.all())
}

// joinedOverTwo checks that a join went out without a certificate, and the
// question who the worker is with one, on a connection of its own.
func joinedOverTwo(t *testing.T, requests []seen) {
	t.Helper()

	if len(requests) != 2 || requests[0].path != joinPath || requests[0].certificate != "" ||
		requests[1].path != whoamiPath || requests[1].certificate == "" ||
		requests[0].connection == requests[1].connection {
		t.Errorf("the server saw %+v", requests)
	}
}

// listener is a server that shows one certificate, and counts what it gets after
// the handshake.
type listener struct {
	address       string
	conns, bytes  atomic.Int64
	certificate   *tls.Certificate
	handshakeDone atomic.Int64
}

func showing(t *testing.T, certificate *tls.Certificate) *listener {
	t.Helper()

	shown := &listener{
		address: "", conns: atomic.Int64{}, bytes: atomic.Int64{}, certificate: certificate,
		handshakeDone: atomic.Int64{},
	}
	config := new(tls.Config)
	config.MinVersion, config.NextProtos = tls.VersionTLS13, []string{"h2"}
	config.Certificates = []tls.Certificate{*certificate}
	config.ClientAuth = tls.RequestClientCert
	accepting := listen(t)
	shown.address = "https://" + accepting.Addr().String()

	t.Cleanup(func() { _ = accepting.Close() })

	ctx := t.Context()

	go func() {
		for {
			conn, err := accepting.Accept()
			if err != nil {
				return
			}

			shown.conns.Add(1)
			go shown.read(ctx, tls.Server(conn, config))
		}
	}()

	return shown
}

func (l *listener) read(ctx context.Context, conn *tls.Conn) {
	defer func() { _ = conn.Close() }()

	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))

	if conn.HandshakeContext(ctx) != nil {
		return
	}

	l.handshakeDone.Add(1)

	got, _ := io.ReadFull(conn, make([]byte, 1))
	l.bytes.Add(int64(got))
}

// wrongServers are what may answer at a server's address.
func wrongServers(t *testing.T, server *stand) map[string]*tls.Certificate {
	t.Helper()

	other := newIssuer(t)
	issue := func(by *issuer, id string) *tls.Certificate {
		key := newKeyPair(t)

		return tlsCertificate(by.issue(t, id, key.Public(),
			time.Now().Add(-time.Minute), time.Now().Add(time.Hour)), key)
	}

	return map[string]*tls.Certificate{
		"a worker's certificate": issue(
			server.ca,
			"spiffe://"+domainName+"/worker/other",
		),
		"a workload's certificate": issue(
			server.ca,
			"spiffe://"+domainName+"/workload/other",
		),
		"a certificate for the host name":  issue(server.ca, ""),
		"the server of another domain":     issue(server.ca, "spiffe://other.example.com/server"),
		"the server of another authority":  issue(other, "spiffe://"+domainName+"/server"),
		"another authority's ordinary one": spiffetest.NewAuthority(t, domainName).Server(t),
	}
}

// Neither a join nor a renewal sends a byte to a server that isn't the one of
// the string.
func TestTokenOnlyForTheServerOfTheString(t *testing.T) {
	t.Parallel()

	server := start(t)
	computer := joined(t, server)

	for name, certificate := range wrongServers(t, server) {
		wrong := showing(t, certificate)
		pasted := invitationTo(
			t,
			wrong.address,
			server.ca.bundle(t, 1),
			server.tokens.JoinToken(t, tokenName),
		)

		// A join that took the server for the right one would go on for minutes.
		ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
		joiner := app.NewJoiner(newHome(t).member(server))

		_, err := joiner.Join(ctx, pasted, who("studio"))

		cancel()

		if !errors.Is(err, app.ErrWrongServer) {
			t.Errorf("%s at a join: %v", name, err)
		}

		renewing := renewalAt(t, server, computer, wrong.address)
		if !errors.Is(renewing, app.ErrWrongServer) {
			t.Errorf("%s at a renewal: %v", name, renewing)
		}

		// The server's side of a handshake that the worker ends never finishes.
		if wrong.conns.Load() != 2 || wrong.handshakeDone.Load() != 0 || wrong.bytes.Load() != 0 {
			t.Errorf("%s: %d connections, %d handshakes, %d bytes", name,
				wrong.conns.Load(), wrong.handshakeDone.Load(), wrong.bytes.Load())
		}
	}
}

// renewalAt returns what a session says whose server is at another address.
func renewalAt(t *testing.T, server *stand, computer *home, address string) error {
	t.Helper()

	member := computer.member(server)

	record, err := member.Records.Read()
	if err != nil {
		t.Fatal(err)
	}

	moved := record
	moved.Address = address

	err = member.Records.Write(moved)
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = member.Records.Write(record) }()

	_, err = report(t.Context(), newSession(member))

	return err
}

// newSession returns the session of a worker that has joined.
func newSession(member app.Membership) *app.Session {
	session, err := app.NewSession(member, silent())
	if err != nil {
		panic(err) // nilaway doesn't see that t.Fatal ends the test
	}

	return session
}

// report sends a request of the rest of the worker through the session.
func report(ctx context.Context, session *app.Session) (int, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodPost,
		session.URL()+reportPath, strings.NewReader("{}"))
	if err != nil {
		return 0, fmt.Errorf("make a report: %w", err)
	}

	response, err := session.Do(request)
	if err != nil {
		return 0, fmt.Errorf("report: %w", err)
	}

	return response.StatusCode, response.Body.Close()
}

// theSameWorker joins again as a new start of the program, and checks that the
// server has one worker with one lasting key, which the worker's file names.
func theSameWorker(t *testing.T, server *stand, computer *home, pasted workloads.CredentialToken) {
	t.Helper()

	computer.before, computer.write = func(string) error { return nil }, nil

	got, err := join(t, server, computer, pasted, "studio")
	if err != nil && !errors.Is(err, app.ErrHasServer) {
		t.Fatalf("the next try: %v", err)
	}

	record, err := computer.folder().Read()
	workers := server.registered()

	if err != nil || got.Missing != nil || len(workers) != 1 || record.WorkerID != firstWorker {
		t.Fatalf("the file has %+v (%v, %v), and the server %d workers",
			record, err, got.Missing, len(workers))
	}
}

// run runs a join, and says whether the program stopped in it.
func run(join func()) bool {
	halted := false

	func() {
		defer func() {
			value := recover()
			if _, ours := value.(stopped); value != nil && !ours {
				panic(value)
			}

			halted = value != nil
		}()

		join()
	}()

	return halted
}

func TestStopAtEachStep(t *testing.T) {
	t.Parallel()

	for _, halt := range []string{
		"read the file", stepReadKey, "new request", "connect", stepSign, "send the join",
		"after the answer", "write the file", "after the file is written", "ask who",
	} {
		t.Run(halt, func(t *testing.T) {
			t.Parallel()

			server := start(t)
			computer := newHome(t)
			pasted := server.invitation(tokenName)
			computer.before = func(step string) error {
				if step == halt {
					panic(stopped{step})
				}

				return nil
			}

			if !run(func() { _, _ = join(t, server, computer, pasted, "studio") }) {
				t.Fatal("the program didn't stop")
			}

			theSameWorker(t, server, computer, pasted)
		})
	}
}

// The program stops at each step of writing each file, the key's too.
func TestStopAtEachWrite(t *testing.T) {
	t.Parallel()

	server := start(t)

	for nth, halted := 1, true; halted; nth++ {
		if nth > 1 {
			server = start(t)
		}

		computer := newHome(t)
		pasted := server.invitation(tokenName)
		left := nth
		computer.write = func(step atomicfile.Step, _ string) error {
			left--
			if left == 0 {
				panic(stopped{string(step)})
			}

			return nil
		}

		halted = run(func() { _, _ = join(t, server, computer, pasted, "studio") })

		theSameWorker(t, server, computer, pasted)
	}
}

// Each step of writing the server down fails once. The join says so, and the
// same string works again.
func TestFileThatCannotBeWritten(t *testing.T) {
	t.Parallel()

	for _, step := range []atomicfile.Step{
		atomicfile.Write, atomicfile.Sync, atomicfile.Rename, atomicfile.SyncFolder,
	} {
		t.Run(string(step), func(t *testing.T) {
			t.Parallel()

			server := start(t)
			computer := newHome(t)
			pasted := server.invitation(tokenName)
			answered := false
			computer.before = func(at string) error {
				answered = answered || at == "after the answer"

				return nil
			}
			computer.write = func(at atomicfile.Step, _ string) error {
				if answered && at == step {
					answered = false

					return errFull
				}

				return nil
			}

			_, err := join(t, server, computer, pasted, "studio")
			if !errors.Is(err, app.ErrNotKept) || !errors.Is(err, errFull) {
				t.Fatalf("the join: %v", err)
			}

			computer.write = nil

			got, err := join(t, server, computer, pasted, "studio")
			if err != nil || got.WorkerID != firstWorker || len(server.registered()) != 1 {
				t.Fatalf(
					"the next try: %+v, %v, with %d workers",
					got,
					err,
					len(server.registered()),
				)
			}
		})
	}
}

// A lost answer and a server that can't sign: the same join goes out again.
func TestJoinAsksAgain(t *testing.T) {
	t.Parallel()

	for name, once := range map[string]fault{
		"the answer is lost":      lose,
		"the server can't sign":   answers(http.StatusServiceUnavailable, "SigningFailed"),
		"the server has an error": answers(http.StatusInternalServerError, "Internal"),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			server := start(t)
			server.fail(joinPath, once, once)

			got, err := join(t, server, newHome(t), server.invitation(tokenName), "studio")
			if err != nil || got.WorkerID != firstWorker || len(server.registered()) != 1 ||
				server.count(joinPath) != 3 {
				t.Fatalf("%+v, %v, after %d joins", got, err, server.count(joinPath))
			}
		})
	}
}

// Without the key nothing is sent, and the token still works.
func TestKeyBeforeAnything(t *testing.T) {
	t.Parallel()

	server := start(t)
	computer := newHome(t)
	pasted := server.invitation(tokenName)
	computer.before = func(step string) error {
		if step == stepReadKey {
			return secrets.ErrSecretStoreLocked
		}

		return nil
	}

	_, err := join(t, server, computer, pasted, "studio")
	if !errors.Is(err, app.ErrKeyUnavailable) || !errors.Is(err, secrets.ErrSecretStoreLocked) ||
		len(server.all()) != 0 {
		t.Fatalf("%v, after %d requests", err, len(server.all()))
	}

	theSameWorker(t, server, computer, pasted)
}

func TestJoinWithoutAnswerToWho(t *testing.T) {
	t.Parallel()

	server := start(t)
	server.fail(whoamiPath, lose, lose)

	got, err := join(t, server, newHome(t), server.invitation(tokenName), "studio")
	if err != nil || got.Missing == nil || got.WorkerID != firstWorker {
		t.Fatalf("%+v, %v", got, err)
	}
}

func TestJoinWithAServer(t *testing.T) {
	t.Parallel()

	server := start(t)
	computer := joined(t, server)

	_, err := join(t, server, computer, server.invitation("second"), "studio")

	var has *app.HasServerError
	if !errors.As(err, &has) || !errors.Is(err, app.ErrHasServer) ||
		has.Address != server.address ||
		has.TrustDomain != domainName ||
		!strings.Contains(err.Error(), server.address) {
		t.Errorf("a worker with a server: %v", err)
	}
}

// A second computer, with a token or a name that the first one has.
func TestJoinRefusals(t *testing.T) {
	t.Parallel()

	server := start(t)
	joined(t, server)

	_, err := join(t, server, newHome(t), server.invitation(tokenName), "laptop")

	var used *app.TokenUsedError
	if !errors.As(err, &used) || !errors.Is(err, app.ErrTokenUsed) || used.TokenID != tokenName ||
		!strings.Contains(err.Error(), tokenName) {
		t.Errorf("a used token: %v", err)
	}

	other := newHome(t)
	third := server.invitation("third")

	_, err = join(t, server, other, third, "studio")
	if !errors.Is(err, workloads.ErrNameInUse) {
		t.Errorf("a taken name: %v", err)
	}

	got, err := join(t, server, other, third, "laptop")
	if err != nil || got.WorkerID != "worker2" {
		t.Errorf("another name with the same token: %+v, %v", got, err)
	}
}

func TestJoinFailures(t *testing.T) {
	t.Parallel()

	server := start(t)
	away := hangingUp(t)

	for name, test := range map[string]struct {
		pasted workloads.CredentialToken
		worker string
		want   error
	}{
		"no string": {workloads.NewCredentialToken("nonsense"), "a", joinstring.ErrInvalid},
		"a token that isn't one": {
			invitationTo(t, server.address, server.ca.bundle(t, 1), spiffe.NewSecret("nonsense")), "a",
			joinstring.ErrInvalid,
		},
		"a bundle that isn't one": {
			invitationTo(t, server.address, []byte(`{"keys":[]}`), server.tokens.JoinToken(t, "a")), "a",
			joinstring.ErrInvalid,
		},
		"a wrong name": {server.invitation("name"), "Not A Name", app.ErrWorkerName},
		"an ended token": {
			invitationTo(t, server.address, server.ca.bundle(t, 1),
				spiffetest.NewAuthority(t, domainName).JoinToken(t, "other")),
			"a", app.ErrTokenEnded,
		},
		"a server that's away": {
			invitationTo(t, away, server.ca.bundle(t, 1),
				server.tokens.JoinToken(t, "away")),
			"a", app.ErrServerAway,
		},
	} {
		_, err := join(t, server, newHome(t), test.pasted, test.worker)
		if !errors.Is(err, test.want) {
			t.Errorf("%s: %v, want %v", name, err, test.want)
		}
	}
}

// hangingUp is an address where no server answers. It keeps its port, which
// another test's server could otherwise take.
func hangingUp(t *testing.T) string {
	t.Helper()

	listener := listen(t)
	t.Cleanup(func() { _ = listener.Close() })

	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}

			_ = conn.Close()
		}
	}()

	return "https://" + listener.Addr().String()
}

// A wrong clock is named with the worker's own time, which nothing sets.
func TestJoinNamesTheTime(t *testing.T) {
	t.Parallel()

	server := start(t)
	key := newKeyPair(t)
	later := server.ca.issue(t, spiffe.ServerID(server.domain).String(), key.Public(),
		time.Now().Add(time.Hour), time.Now().Add(2*time.Hour))
	early := showing(t, tlsCertificate(later, key))
	mine := time.Now().UTC().Format("2006-01-02T15")

	_, err := join(t, server, newHome(t), invitationTo(t, early.address, server.ca.bundle(t, 1),
		server.tokens.JoinToken(t, tokenName)), "studio")

	var clock *app.ClockError
	if !errors.As(err, &clock) || !errors.Is(err, app.ErrClock) ||
		!strings.Contains(err.Error(), mine) || early.bytes.Load() != 0 {
		t.Errorf("a certificate from the future: %v", err)
	}

	for _, code := range []string{"StatementExpired", "InvalidStatement"} {
		server.fail(joinPath, answers(http.StatusUnauthorized, code))

		_, err = join(t, server, newHome(t), server.invitation(code), "a"+strings.ToLower(code))
		if err == nil || !strings.Contains(err.Error(), mine) ||
			errors.Is(err, app.ErrClock) != (code == "StatementExpired") {
			t.Errorf("%s: %v", code, err)
		}
	}
}

func TestLeave(t *testing.T) {
	t.Parallel()

	server := start(t)
	computer := joined(t, server)

	for round, forget := range []bool{false, true} {
		asked := len(server.all())

		err := app.NewJoiner(computer.member(server)).Leave(t.Context(), forget)
		if err != nil || len(server.all()) != asked {
			t.Fatalf("leave: %v, with %d requests", err, len(server.all())-asked)
		}

		_, err = computer.folder().Read()
		if err == nil {
			t.Fatal("the worker still has its server")
		}

		// A worker with a new key is another worker, which needs a name of its own.
		name := []string{"studio", "laptop"}[round]

		_, err = join(t, server, computer, server.invitation(fmt.Sprint("again", round)), name)
		if err != nil {
			t.Fatal(err)
		}

		// With its key the worker comes back as itself, and without it as another.
		if got, want := len(server.registered()), round+1; got != want {
			t.Errorf("forget %v: the server has %d lasting keys, want %d", forget, got, want)
		}
	}
}
