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
	"go.tbhb.dev/afakt/internal/platform/joinstring"
)

// said collects each text that the worker makes: its log and its errors.
type said struct {
	mu   sync.Mutex
	text bytes.Buffer
}

func (all *said) Write(line []byte) (int, error) {
	all.mu.Lock()
	defer all.mu.Unlock()

	n, err := all.text.Write(line)
	if err != nil {
		return n, fmt.Errorf("keep a line: %w", err)
	}

	return n, nil
}

func (all *said) log() *slog.Logger {
	debug := &slog.HandlerOptions{AddSource: false, Level: slog.LevelDebug, ReplaceAttr: nil}

	return slog.New(slog.NewMultiHandler(
		slog.NewTextHandler(all, debug), slog.NewJSONHandler(all, debug),
	))
}

// also adds a value in each form that a program could print it in.
func (all *said) also(values ...any) {
	for _, value := range values {
		_, _ = fmt.Fprintf(all, "%v %+v %#v %s\n", value, value, value, value)
	}
}

// lastingKey returns the key that the worker of a home has stored.
func lastingKey(t *testing.T, computer *home) []string {
	t.Helper()

	der, err := os.ReadFile(filepath.Join(computer.path, "lasting.key"))
	if errors.Is(err, fs.ErrNotExist) {
		names, listed := computer.store.fake.List(t.Context(), "")
		if listed != nil || len(names) != 1 {
			panic(fmt.Sprint(names, listed)) // nilaway doesn't see that t.Fatal ends the test
		}

		der, err = computer.store.fake.Get(t.Context(), names[0])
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
func failures(t *testing.T, server *stand, all *said) []workloads.CredentialToken {
	t.Helper()

	invited := make([]workloads.CredentialToken, 0, 6)

	for name, arrange := range map[string]func(computer *home){
		"a refusal": func(*home) {
			server.fail(joinPath, answers(http.StatusForbidden, "WorkerRemoved"))
		},
		"an unknown code": func(*home) { server.fail(joinPath, answers(http.StatusTeapot, "Made-Up")) },
		"a lost answer":   func(*home) { server.fail(joinPath, lose) },
		"a failed signature": func(computer *home) {
			computer.before = func(step string) error {
				if step == stepSign {
					return secrets.ErrSecretStoreDenied
				}

				return nil
			}
		},
		"a file that stays": func(computer *home) {
			computer.before = func(step string) error {
				if step == "write the file" {
					return errFull
				}

				return nil
			}
		},
		"no word of who": func(*home) {
			server.fail(whoamiPath, answers(http.StatusUnauthorized, "InvalidCertificate"))
		},
	} {
		computer := newHome(t)
		arrange(computer)

		number := len(invited)
		pasted := server.invitation(fmt.Sprint("token-", number))
		invited = append(invited, pasted)

		joiner := app.NewJoiner(computer.member(server))
		got, err := joiner.Join(t.Context(), pasted, who(fmt.Sprint("worker-", number)))
		all.also(name, got, err, pasted)

		if err != nil {
			all.also(err.Error())
		}
	}

	return invited
}

// renewals runs a session into each way that a renewal can fail.
func renewals(ctx context.Context, t *testing.T, server *stand, computer *home, all *said) {
	t.Helper()

	member := computer.member(server)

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
			server.fail(renewPath, with)
		}

		// Past the certificate's end, and past the wait after the last failure.
		server.sleep(2 * time.Hour)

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

	server := start(t)
	all := &said{mu: sync.Mutex{}, text: bytes.Buffer{}}
	computer := newHome(t)
	pasted := server.invitation(tokenName)
	got, err := app.NewJoiner(computer.member(server)).Join(t.Context(), pasted, who("studio"))
	all.also(got, err)

	renewals(t.Context(), t, server, computer, all)

	invited := append(failures(t, server, all), pasted)
	secret := append(lastingKey(t, computer), computer.made...)

	for _, pasted := range invited {
		text, err := joinstring.Parse(workloads.WorkerJoinPrefix, pasted.Reveal())
		if err != nil {
			t.Fatal(err)
		}

		secret = append(secret, pasted.Reveal(), text.JoinToken.Reveal())
	}

	server.mu.Lock()
	secret = append(secret, server.secrets...)
	server.mu.Unlock()

	for i, value := range secret {
		for line := range strings.SplitSeq(value, "\n") {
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
