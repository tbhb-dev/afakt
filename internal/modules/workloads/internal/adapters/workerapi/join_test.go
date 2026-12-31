// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workerapi_test

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/secrets"
	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/app"
	"go.tbhb.dev/afakt/internal/platform/atomicfile"
	"go.tbhb.dev/afakt/internal/platform/spiffe"
	"go.tbhb.dev/afakt/internal/platform/spiffe/spiffetest"
)

var errFull = errors.New("the disk is full")

// join joins the worker of a home, as one start of its program.
func join(
	t testing.TB, s *stand, h *home, pasted workloads.CredentialToken, name string,
) (app.Joined, error) {
	t.Helper()

	return app.NewJoiner(h.member(s)).Join(t.Context(), pasted, who(name))
}

// joined returns a home whose worker has joined.
func joined(t testing.TB, s *stand) *home {
	t.Helper()

	h := newHome(t)

	got, err := join(t, s, h, s.invitation(tokenName), "studio")
	if err != nil || got.Missing != nil {
		t.Fatal(err, got.Missing)
	}

	return h
}

func TestJoin(t *testing.T) {
	t.Parallel()

	s := start(t)
	h := newHome(t)
	got, err := join(t, s, h, s.invitation(tokenName), "studio")

	want := app.Joined{
		WorkerID: "worker1", Address: s.address, TrustDomain: domainName, Missing: nil,
	}
	if err != nil || got != want {
		t.Fatalf("joined %+v, %v", got, err)
	}

	server, err := h.folder().Read()
	if err != nil || server.WorkerID != "worker1" || server.Address != s.address {
		t.Errorf("the file has %+v, %v", server, err)
	}

	requests := s.all()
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
	conns, bytes  atomic.Int32
	certificate   *tls.Certificate
	handshakeDone atomic.Int32
}

func showing(t *testing.T, certificate *tls.Certificate) *listener {
	t.Helper()

	shown := &listener{
		address: "", conns: atomic.Int32{}, bytes: atomic.Int32{}, certificate: certificate,
		handshakeDone: atomic.Int32{},
	}
	config := &tls.Config{
		MinVersion: tls.VersionTLS13, NextProtos: []string{"h2"},
		Certificates: []tls.Certificate{*certificate}, ClientAuth: tls.RequestClientCert,
	}
	accepting := listen(t)
	shown.address = "https://" + accepting.Addr().String()

	t.Cleanup(func() { _ = accepting.Close() })

	go func() {
		for {
			conn, err := accepting.Accept()
			if err != nil {
				return
			}

			shown.conns.Add(1)
			go shown.read(tls.Server(conn, config))
		}
	}()

	return shown
}

func (l *listener) read(conn *tls.Conn) {
	defer func() { _ = conn.Close() }()

	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))

	if conn.Handshake() != nil {
		return
	}

	l.handshakeDone.Add(1)

	got, _ := io.ReadFull(conn, make([]byte, 1))
	l.bytes.Add(int32(got))
}

// wrongServers are what may answer at a server's address.
func wrongServers(t *testing.T, s *stand) map[string]*tls.Certificate {
	t.Helper()

	other := newIssuer(t)
	issue := func(by *issuer, id string) *tls.Certificate {
		key := newKeyPair(t)

		return tlsCertificate(by.issue(t, id, key.Public(),
			time.Now().Add(-time.Minute), time.Now().Add(time.Hour)), key)
	}

	return map[string]*tls.Certificate{
		"a worker's certificate":           issue(s.ca, "spiffe://"+domainName+"/worker/other"),
		"a workload's certificate":         issue(s.ca, "spiffe://"+domainName+"/workload/other"),
		"a certificate for the host name":  issue(s.ca, ""),
		"the server of another domain":     issue(s.ca, "spiffe://other.example.com/server"),
		"the server of another authority":  issue(other, "spiffe://"+domainName+"/server"),
		"another authority's ordinary one": spiffetest.NewAuthority(t, domainName).Server(t),
	}
}

// Neither a join nor a renewal sends a byte to a server that isn't the one of
// the string.
func TestTokenOnlyForTheServerOfTheString(t *testing.T) {
	t.Parallel()

	s := start(t)
	h := joined(t, s)

	for name, certificate := range wrongServers(t, s) {
		wrong := showing(t, certificate)
		pasted := invitationTo(t, wrong.address, s.ca.bundle(t, 1), s.tokens.JoinToken(t, tokenName))

		_, err := join(t, s, newHome(t), pasted, "studio")
		if !errors.Is(err, app.ErrWrongServer) {
			t.Errorf("%s at a join: %v", name, err)
		}

		renewing := renewalAt(t, s, h, wrong.address)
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
func renewalAt(t *testing.T, s *stand, h *home, address string) error {
	t.Helper()

	member := h.member(s)

	server, err := member.Records.Read()
	if err != nil {
		t.Fatal(err)
	}

	moved := server
	moved.Address = address

	err = member.Records.Write(moved)
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = member.Records.Write(server) }()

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
func theSameWorker(t *testing.T, s *stand, h *home, pasted workloads.CredentialToken) {
	t.Helper()

	h.before, h.write = func(string) error { return nil }, nil

	got, err := join(t, s, h, pasted, "studio")
	if err != nil && !errors.Is(err, app.ErrHasServer) {
		t.Fatalf("the next try: %v", err)
	}

	server, err := h.folder().Read()
	workers := s.registered()

	if err != nil || got.Missing != nil || len(workers) != 1 || server.WorkerID != "worker1" {
		t.Fatalf("the file has %+v (%v, %v), and the server %d workers",
			server, err, got.Missing, len(workers))
	}
}

// run runs a join, and says whether the program stopped in it.
func run(join func()) (halted bool) {
	defer func() {
		if value := recover(); value != nil {
			if _, ours := value.(stopped); !ours {
				panic(value)
			}

			halted = true
		}
	}()

	join()

	return false
}

func TestStopAtEachStep(t *testing.T) {
	t.Parallel()

	for _, at := range []string{
		"read the file", "read the key", "new request", "connect", "sign", "send the join",
		"after the answer", "write the file", "after the file is written", "ask who",
	} {
		t.Run(at, func(t *testing.T) {
			t.Parallel()

			s := start(t)
			h := newHome(t)
			pasted := s.invitation(tokenName)
			h.before = func(step string) error {
				if step == at {
					panic(stopped{step})
				}

				return nil
			}

			if !run(func() { _, _ = join(t, s, h, pasted, "studio") }) {
				t.Fatal("the program didn't stop")
			}

			theSameWorker(t, s, h, pasted)
		})
	}
}

// The program stops at each step of writing each file, the key's too.
func TestStopAtEachWrite(t *testing.T) {
	t.Parallel()

	s := start(t)

	for nth, halted := 1, true; halted; nth++ {
		if nth > 1 {
			s = start(t)
		}

		h := newHome(t)
		pasted := s.invitation(tokenName)
		left := nth
		h.write = func(step atomicfile.Step, _ string) error {
			left--
			if left == 0 {
				panic(stopped{string(step)})
			}

			return nil
		}

		halted = run(func() { _, _ = join(t, s, h, pasted, "studio") })
		theSameWorker(t, s, h, pasted)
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

			s := start(t)
			h := newHome(t)
			pasted := s.invitation(tokenName)
			answered := false
			h.before = func(at string) error {
				answered = answered || at == "after the answer"

				return nil
			}
			h.write = func(at atomicfile.Step, _ string) error {
				if answered && at == step {
					answered = false

					return errFull
				}

				return nil
			}

			_, err := join(t, s, h, pasted, "studio")
			if !errors.Is(err, app.ErrNotKept) || !errors.Is(err, errFull) {
				t.Fatalf("the join: %v", err)
			}

			h.write = nil

			got, err := join(t, s, h, pasted, "studio")
			if err != nil || got.WorkerID != "worker1" || len(s.registered()) != 1 {
				t.Fatalf("the next try: %+v, %v, with %d workers", got, err, len(s.registered()))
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

			s := start(t)
			s.fail(joinPath, once, once)

			got, err := join(t, s, newHome(t), s.invitation(tokenName), "studio")
			if err != nil || got.WorkerID != "worker1" || len(s.registered()) != 1 ||
				s.count(joinPath) != 3 {
				t.Fatalf("%+v, %v, after %d joins", got, err, s.count(joinPath))
			}
		})
	}
}

// Without the key nothing is sent, and the token still works.
func TestKeyBeforeAnything(t *testing.T) {
	t.Parallel()

	s := start(t)
	h := newHome(t)
	pasted := s.invitation(tokenName)
	h.before = func(step string) error {
		if step == "read the key" {
			return secrets.ErrSecretStoreLocked
		}

		return nil
	}

	_, err := join(t, s, h, pasted, "studio")
	if !errors.Is(err, app.ErrKeyUnavailable) || !errors.Is(err, secrets.ErrSecretStoreLocked) ||
		len(s.all()) != 0 {
		t.Fatalf("%v, after %d requests", err, len(s.all()))
	}

	theSameWorker(t, s, h, pasted)
}

func TestJoinWithoutAnswerToWho(t *testing.T) {
	t.Parallel()

	s := start(t)
	s.fail(whoamiPath, lose, lose)

	got, err := join(t, s, newHome(t), s.invitation(tokenName), "studio")
	if err != nil || got.Missing == nil || got.WorkerID != "worker1" {
		t.Fatalf("%+v, %v", got, err)
	}
}

// refusals is a server with a worker named studio, which used the token.
func refusals(t *testing.T) (*stand, *home) {
	t.Helper()

	s := start(t)

	return s, joined(t, s)
}

func TestJoinRefusals(t *testing.T) {
	t.Parallel()

	s, h := refusals(t)

	_, err := join(t, s, h, s.invitation("second"), "studio")

	var has *app.HasServerError
	if !errors.As(err, &has) || !errors.Is(err, app.ErrHasServer) || has.Address != s.address ||
		has.TrustDomain != domainName || !strings.Contains(err.Error(), s.address) {
		t.Errorf("a worker with a server: %v", err)
	}

	_, err = join(t, s, newHome(t), s.invitation(tokenName), "laptop")

	var used *app.TokenUsedError
	if !errors.As(err, &used) || !errors.Is(err, app.ErrTokenUsed) || used.TokenID != tokenName ||
		!strings.Contains(err.Error(), tokenName) {
		t.Errorf("a used token: %v", err)
	}

	other := newHome(t)
	third := s.invitation("third")

	_, err = join(t, s, other, third, "studio")
	if !errors.Is(err, workloads.ErrNameInUse) {
		t.Errorf("a taken name: %v", err)
	}

	got, err := join(t, s, other, third, "laptop")
	if err != nil || got.WorkerID != "worker2" {
		t.Errorf("another name with the same token: %+v, %v", got, err)
	}
}

func TestJoinFailures(t *testing.T) {
	t.Parallel()

	s := start(t)
	away := listen(t)
	_ = away.Close()

	for name, test := range map[string]struct {
		pasted workloads.CredentialToken
		worker string
		want   error
	}{
		"no string": {workloads.NewCredentialToken("nonsense"), "a", workloads.ErrInvalidJoinString},
		"a token that isn't one": {
			invitationTo(t, s.address, s.ca.bundle(t, 1), spiffe.NewSecret("nonsense")), "a",
			workloads.ErrInvalidJoinString,
		},
		"a bundle that isn't one": {
			invitationTo(t, s.address, []byte(`{"keys":[]}`), s.tokens.JoinToken(t, "a")), "a",
			workloads.ErrInvalidJoinString,
		},
		"a wrong name": {s.invitation("name"), "Not A Name", app.ErrWorkerName},
		"an ended token": {
			invitationTo(t, s.address, s.ca.bundle(t, 1),
				spiffetest.NewAuthority(t, domainName).JoinToken(t, "other")),
			"a", app.ErrTokenEnded,
		},
		"a server that's away": {
			invitationTo(t, "https://"+away.Addr().String(), s.ca.bundle(t, 1),
				s.tokens.JoinToken(t, "away")),
			"a", app.ErrServerAway,
		},
	} {
		_, err := join(t, s, newHome(t), test.pasted, test.worker)
		if !errors.Is(err, test.want) {
			t.Errorf("%s: %v, want %v", name, err, test.want)
		}
	}
}

// A wrong clock is named with the worker's own time, which nothing sets.
func TestJoinNamesTheTime(t *testing.T) {
	t.Parallel()

	s := start(t)
	key := newKeyPair(t)
	later := s.ca.issue(t, spiffe.ServerID(s.domain).String(), key.Public(),
		time.Now().Add(time.Hour), time.Now().Add(2*time.Hour))
	early := showing(t, tlsCertificate(later, key))
	mine := time.Now().UTC().Format("2006-01-02T15")

	_, err := join(t, s, newHome(t), invitationTo(t, early.address, s.ca.bundle(t, 1),
		s.tokens.JoinToken(t, tokenName)), "studio")

	var clock *app.ClockError
	if !errors.As(err, &clock) || !errors.Is(err, app.ErrClock) ||
		!strings.Contains(err.Error(), mine) || early.bytes.Load() != 0 {
		t.Errorf("a certificate from the future: %v", err)
	}

	for _, code := range []string{"StatementExpired", "InvalidStatement"} {
		s.fail(joinPath, answers(http.StatusUnauthorized, code))

		_, err = join(t, s, newHome(t), s.invitation(code), "a"+strings.ToLower(code))
		if err == nil || !strings.Contains(err.Error(), mine) ||
			errors.Is(err, app.ErrClock) != (code == "StatementExpired") {
			t.Errorf("%s: %v", code, err)
		}
	}
}

func TestLeave(t *testing.T) {
	t.Parallel()

	s := start(t)
	h := joined(t, s)

	for i, forget := range []bool{false, true} {
		asked := len(s.all())

		err := app.NewJoiner(h.member(s)).Leave(t.Context(), forget)
		if err != nil || len(s.all()) != asked {
			t.Fatalf("leave: %v, with %d requests", err, len(s.all())-asked)
		}

		_, err = h.folder().Read()
		if err == nil {
			t.Fatal("the worker still has its server")
		}

		// A worker with a new key is another worker, which needs a name of its own.
		name := []string{"studio", "laptop"}[i]

		_, err = join(t, s, h, s.invitation(fmt.Sprint("again", i)), name)
		if err != nil {
			t.Fatal(err)
		}

		// With its key the worker comes back as itself, and without it as another.
		if got, want := len(s.registered()), i+1; got != want {
			t.Errorf("forget %v: the server has %d lasting keys, want %d", forget, got, want)
		}
	}
}

var _ net.Listener = kept{Listener: nil, s: nil}
