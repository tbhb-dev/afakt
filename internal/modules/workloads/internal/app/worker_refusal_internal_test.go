// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// A worker that gets another's certificate, with a newer trust bundle, keeps
// nothing of the answer.

package app

import (
	"context"
	"crypto/tls"
	"encoding/json/jsontext"
	"encoding/pem"
	"errors"
	"log/slog"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/platform/joinstring"
	"go.tbhb.dev/afakt/internal/platform/spiffe"
	"go.tbhb.dev/afakt/internal/platform/spiffe/spiffetest"
)

const (
	refusalDomain = "prod.example.com"
	thisWorker    = "01kd2y8m3zf5s9q7v4x6n0t1ab"
	otherWorker   = "01kd2y8m3zf5s9q7v4x6n0t1cd"
)

// stand is a worker's file, lasting key and server, which gives one answer.
type stand struct {
	Link

	saved       *ServerRecord
	writes      int
	answer      Issued
	key         spiffe.Key // The key of the next certificate request.
	connections []*standLink
}

type standLink struct {
	*stand

	closed bool
}

func (l *standLink) Close() { l.closed = true }

func (s *stand) Join(context.Context, JoinMessage) (Issued, error) { return s.answer, nil }

func (s *stand) Renew(context.Context, spiffe.Secret, spiffe.Secret) (Issued, error) {
	return s.answer, nil
}

func (s *stand) Read() (ServerRecord, error) {
	if s.saved == nil {
		return ServerRecord{}, ErrNoServer
	}

	return *s.saved, nil
}

func (s *stand) Write(ServerRecord) error { return s.wrote() }

func (s *stand) SetTrustBundle(jsontext.Value) error { return s.wrote() }

func (s *stand) Remove() error { return s.wrote() }

func (s *stand) Key(context.Context) (spiffe.Key, error) { return s.key, nil }

func (s *stand) Statement(context.Context, spiffe.ID, spiffe.Secret, time.Time) (
	spiffe.Secret, error,
) {
	return spiffe.NewSecret("made-up-statement"), nil
}

func (s *stand) Delete(context.Context) error { return nil }

// wrote counts every change of the saved record.
func (s *stand) wrote() error {
	s.writes++

	return nil
}

func (s *stand) member(now *time.Time) Membership {
	return Membership{
		Records: s, Key: s,
		NewRequest: func() (spiffe.Key, spiffe.Secret, error) {
			return s.key, spiffe.NewSecret("made-up-request"), nil
		},
		Connect: func(string, *tls.Config) (Link, error) {
			link := &standLink{stand: s, closed: false}
			s.connections = append(s.connections, link)

			return link, nil
		},
		Now:    func() time.Time { return *now },
		Random: func() float64 { return 0 },
	}
}

// answers makes the server answer with the certificate of this worker, and a
// bundle with this sequence number. The next request has the certificate's key.
func (s *stand) answers(
	t *testing.T, authority *spiffetest.Authority, worker string, sequence uint64,
) {
	t.Helper()

	certificate := authority.Worker(t, worker)
	block := &pem.Block{Type: "CERTIFICATE", Headers: nil, Bytes: certificate.Certificate[0]}
	s.key = spiffe.NewKey(certificate.PrivateKey)
	s.answer = Issued{
		WorkerID: thisWorker, Certificate: string(pem.EncodeToMemory(block)),
		TrustBundle: bundleAt(t, authority, sequence),
	}
}

func bundleAt(t *testing.T, authority *spiffetest.Authority, sequence uint64) jsontext.Value {
	t.Helper()

	bundle, err := spiffe.NewBundle(authority.Domain, sequence, authority.Certificate)
	if err != nil {
		t.Fatal(err)
	}

	text, err := bundle.Marshal()
	if err != nil {
		t.Fatal(err)
	}

	return text
}

// The answers that aren't this worker's: another's certificate, or this one's for
// another key than the request's.
func refusals() map[string]string {
	return map[string]string{"another worker": otherWorker, "another key": thisWorker}
}

// refuse makes the next answer one of the refusals, with a newer trust bundle.
func (s *stand) refuse(t *testing.T, authority *spiffetest.Authority, worker string) {
	t.Helper()

	s.answers(t, authority, worker, 2)

	if worker == thisWorker {
		s.key, _ = spiffetest.NewKey(t)
	}
}

func TestJoinKeepsNothingOfARefusedAnswer(t *testing.T) {
	t.Parallel()

	for name, worker := range refusals() {
		authority := spiffetest.NewAuthority(t, refusalDomain)
		server, now := new(stand), time.Now()
		server.refuse(t, authority, worker)

		pasted, err := joinstring.JoinString{
			Address: "https://worker-api.example.com", TrustDomain: refusalDomain,
			TrustBundle: bundleAt(t, authority, 1),
			JoinToken:   authority.JoinToken(t, otherWorker),
		}.Encode(workloads.WorkerJoinPrefix)
		if err != nil {
			t.Fatal(err)
		}

		_, err = NewJoiner(server.member(&now)).Join(t.Context(),
			workloads.NewCredentialToken(pasted),
			Applicant{Name: "studio", Version: "", OS: "", Architecture: "", Hypervisor: ""})

		// One connection is the join's: none confirms the refused certificate.
		if !errors.Is(err, errNotOurs) || server.writes != 0 || len(server.connections) != 1 {
			t.Errorf("%s: %d writes, %d connections, %v",
				name, server.writes, len(server.connections), err)
		}
	}
}

// certified returns the session of a worker that has its first certificate, and the
// connection that shows it.
func (s *stand) certified(t *testing.T, now *time.Time) (*Session, *connection) {
	t.Helper()

	session, err := NewSession(s.member(now), slog.New(slog.DiscardHandler))
	if err != nil {
		panic(err) // The nil analyzer doesn't take t.Fatal as an end.
	}

	present, err := session.current(t.Context())
	if err != nil {
		panic(err)
	}

	return session, present
}

func TestRenewalKeepsNothingOfARefusedAnswer(t *testing.T) {
	t.Parallel()

	for name, worker := range refusals() {
		authority := spiffetest.NewAuthority(t, refusalDomain)
		server, now := new(stand), time.Now()
		server.saved = &ServerRecord{
			Address: "https://worker-api.example.com", TrustDomain: refusalDomain,
			TrustBundle: bundleAt(t, authority, 1), WorkerID: thisWorker,
		}
		server.answers(t, authority, thisWorker, 1)

		session, present := server.certified(t, &now)
		trust, renewed := session.trust.Load(), session.Renewed()

		server.refuse(t, authority, worker)

		// The certificate is due, and hasn't ended.
		now = now.Add(30 * time.Minute)
		_, _, _ = session.choose()
		_, err := session.renew(t.Context())
		kept, _ := session.current(t.Context())

		// The first connection took the statement, and the second is the present one.
		if !errors.Is(err, errNotOurs) || server.writes != 0 || session.trust.Load() != trust ||
			kept != present || len(server.connections) != 2 || server.connections[1].closed ||
			session.Renewed() != renewed {
			t.Errorf("%s: %d writes, %v", name, server.writes, err)
		}
	}
}
