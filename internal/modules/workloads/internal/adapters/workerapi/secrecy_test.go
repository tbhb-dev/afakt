// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workerapi_test

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/x509"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/secrets"
	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/app"
)

// said collects each text that the worker makes: its log and its errors.
type said struct {
	mu   sync.Mutex
	text bytes.Buffer
}

func (s *said) Write(line []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.text.Write(line)
}

func (s *said) log() *slog.Logger {
	debug := &slog.HandlerOptions{AddSource: false, Level: slog.LevelDebug, ReplaceAttr: nil}

	return slog.New(slog.NewMultiHandler(
		slog.NewTextHandler(s, debug), slog.NewJSONHandler(s, debug)))
}

// also adds a value in each form that a program could print it in.
func (s *said) also(values ...any) {
	for _, value := range values {
		_, _ = fmt.Fprintf(s, "%v %+v %#v %s\n", value, value, value, value)
	}
}

// lastingKey returns the key that the worker of a home has stored.
func lastingKey(t testing.TB, h *home) []string {
	t.Helper()

	der, err := os.ReadFile(filepath.Join(h.path, "lasting.key"))
	if errors.Is(err, fs.ErrNotExist) {
		names, listed := h.store.fake.List(t.Context(), "")
		if listed != nil || len(names) != 1 {
			t.Fatal(names, listed)
		}

		der, err = h.store.fake.Get(t.Context(), names[0])
	}

	if err != nil {
		t.Fatal(err)
	}

	key, err := x509.ParsePKCS8PrivateKey(der)
	private, isECDSA := key.(*ecdsa.PrivateKey)

	if err != nil || !isECDSA {
		t.Fatal("no lasting key", err)
	}

	return texts(t, private)
}

// failures runs a join into each way that it can fail, and keeps what it says.
func failures(t *testing.T, s *stand, all *said) []workloads.CredentialToken {
	t.Helper()

	var invited []workloads.CredentialToken

	for name, arrange := range map[string]func(h *home){
		"a refusal": func(*home) {
			s.fail(joinPath, answers(http.StatusForbidden, "WorkerRemoved"))
		},
		"an unknown code": func(*home) { s.fail(joinPath, answers(http.StatusTeapot, "Made-Up")) },
		"a lost answer":   func(*home) { s.fail(joinPath, lose) },
		"a failed signature": func(h *home) {
			h.before = func(step string) error {
				if step == "sign" {
					return secrets.ErrSecretStoreDenied
				}

				return nil
			}
		},
		"a file that stays": func(h *home) {
			h.before = func(step string) error {
				if step == "write the file" {
					return errFull
				}

				return nil
			}
		},
		"no word of who": func(*home) {
			s.fail(whoamiPath, answers(http.StatusUnauthorized, "InvalidCertificate"))
		},
	} {
		h := newHome(t)
		arrange(h)

		number := len(invited)
		pasted := s.invitation(fmt.Sprint("token-", number))
		invited = append(invited, pasted)

		joiner := app.NewJoiner(h.member(s))
		got, err := joiner.Join(t.Context(), pasted, who(fmt.Sprint("worker-", number)))
		all.also(name, got, err, pasted)

		if err != nil {
			all.also(err.Error())
		}
	}

	return invited
}

// renewals runs a session into each way that a renewal can fail.
func renewals(ctx context.Context, t *testing.T, s *stand, h *home, all *said) {
	t.Helper()

	member := h.member(s)

	session, err := app.NewSession(member, all.log())
	if err != nil {
		server, _ := member.Records.Read()
		t.Fatalf("new session for %+v: %v", server, err)

		return
	}

	for _, with := range []fault{
		nil, lose, answers(http.StatusServiceUnavailable, "SigningFailed"),
		answers(http.StatusUnauthorized, "InvalidStatement"),
		answers(http.StatusUnauthorized, "StatementExpired"),
		answers(http.StatusBadRequest, "InvalidRequest"),
		answers(http.StatusForbidden, "WorkerRemoved"),
	} {
		if with != nil {
			s.fail(renewPath, with)
		}

		// Past the certificate's end, and past the wait after the last failure.
		s.sleep(2 * time.Hour)

		_, err := report(ctx, session)
		all.also(err)

		if err != nil {
			all.also(err.Error())
		}
	}
}

// Nothing that the worker logs or returns has a string, a token, a statement, a
// key or a certificate request, though the server repeats what it gets.
func TestNoSecretInText(t *testing.T) {
	t.Parallel()

	s := start(t)
	all := &said{mu: sync.Mutex{}, text: bytes.Buffer{}}
	h := newHome(t)
	pasted := s.invitation(tokenName)
	got, err := app.NewJoiner(h.member(s)).Join(t.Context(), pasted, who("studio"))
	all.also(got, err)

	renewals(t.Context(), t, s, h, all)

	invited := append(failures(t, s, all), pasted)
	secret := append(lastingKey(t, h), h.made...)

	for _, pasted := range invited {
		text, err := workloads.ParseJoinString(pasted.Reveal())
		if err != nil {
			t.Fatal(err)
		}

		secret = append(secret, pasted.Reveal(), text.JoinToken.Reveal())
	}

	s.mu.Lock()
	secret = append(secret, s.secrets...)
	s.mu.Unlock()

	for i, value := range secret {
		for _, line := range strings.Split(value, "\n") {
			// The first and last line of a request in PEM say only what it is.
			if len(line) >= 16 && !strings.HasPrefix(line, "-----") &&
				strings.Contains(all.text.String(), line) {
				t.Errorf("secret %d of %d is in a text", i, len(secret))
			}
		}
	}

	// The search looks at something.
	for _, want := range []string{"tries again", "has ended", "HTTP 418", "HTTP 503"} {
		if !strings.Contains(all.text.String(), want) {
			t.Errorf("no text has %q", want)
		}
	}
}
