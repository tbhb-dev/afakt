// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package handover_test

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"io"
	"log/slog"
	"reflect"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/handover"
)

const accessLimit = 10 * time.Second

func access() handover.Access {
	return handover.Access{
		Token:       handover.NewToken(madeUp),
		ExpiresIn:   15 * time.Minute,
		TrustDomain: "prod.example.com",
		TrustBundle: []byte(`{"keys":[]}`),
		Origin:      "https://workload-api.example.com:8444",
	}
}

func written(t *testing.T) string {
	t.Helper()

	var document bytes.Buffer

	err := access().Encode(&document)
	if err != nil {
		t.Fatal(err)
	}

	return document.String()
}

// The supervisor reads what the worker wrote, and doesn't wait for the pipe's end.
func TestTheSupervisorReadsWhatTheWorkerWrote(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		reader, writer := io.Pipe()
		defer func() { _ = writer.Close() }()

		go func() { _ = access().Encode(writer) }()

		started := time.Now()

		got, err := handover.ReceiveAccess(reader, accessLimit)
		if err != nil || !reflect.DeepEqual(got, access()) || got.Token.Reveal() != madeUp ||
			time.Since(started) != 0 {
			t.Errorf("got %v after %s, %v", got, time.Since(started), err)
		}
	})
}

// Never: a supervisor that waits for good. A worker that dies before it has written
// the document, or in its middle, or writes too much, gets an error, and one that
// only stops writing gets one after the limit.
func TestReceiveAccessNeverWaitsForGood(t *testing.T) {
	t.Parallel()

	whole := written(t)
	half := whole[:len(whole)/2]
	long := strings.Replace(whole, `"`+madeUp+`"`,
		`"`+madeUp+strings.Repeat("x", handover.MaxAccess)+`"`, 1)

	for name, row := range map[string]struct {
		text  string
		dies  bool
		waits time.Duration
	}{
		"dies before it writes":   {"", true, 0},
		"writes half, and dies":   {half, true, 0},
		"writes nothing":          {"", false, accessLimit},
		"writes half":             {half, false, accessLimit},
		"writes over the limit":   {long, false, 0},
		"writes white space only": {strings.Repeat(" ", handover.MaxAccess+1), false, 0},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				reader, writer := io.Pipe()
				done := make(chan struct{})

				go func() {
					defer close(done)

					_, _ = io.WriteString(writer, row.text)
					if row.dies {
						_ = writer.Close()
					}
				}()

				started := time.Now()
				_, err := handover.ReceiveAccess(reader, accessLimit)

				if err == nil || strings.Contains(err.Error(), madeUp) ||
					time.Since(started) != row.waits {
					t.Errorf("after %s: %v, want an error after %s",
						time.Since(started), err, row.waits)
				}

				_ = writer.Close()
				_ = reader.Close()

				<-done
			})
		})
	}
}

// Safety: a document that lacks a value, or has more, is refused without a quote.
func TestReceiveAccessRefuses(t *testing.T) {
	t.Parallel()

	whole := written(t)

	for name, text := range map[string]string{
		"an unknown member":  strings.Replace(whole, `{`, `{"`+madeUp+`":1,`, 1),
		"a number for token": strings.Replace(whole, `"`+madeUp+`"`, "123456789", 1),
		"no token":           strings.Replace(whole, madeUp, "", 1),
		"zero lifetime":      strings.Replace(whole, `"expiresInMs":900000`, `"expiresInMs":0`, 1),
		"overlong lifetime":  strings.Replace(whole, `"expiresInMs":900000`, `"expiresInMs":86400001`, 1),
		"no trust domain":    strings.Replace(whole, "prod.example.com", "", 1),
		"no trust bundle":    strings.Replace(whole, `"trustBundle":{"keys":[]},`, "", 1),
		"no address":         strings.Replace(whole, "https://workload-api.example.com:8444", "", 1),
		"not JSON":           madeUp,
	} {
		if text == whole {
			t.Fatalf("%s changes nothing", name)
		}

		_, err := handover.ReceiveAccess(strings.NewReader(text), accessLimit)
		if err == nil || strings.Contains(err.Error(), madeUp) ||
			strings.Contains(err.Error(), "123456789") {
			t.Errorf("%s: got %v", name, err)
		}
	}
}

// Safety: the worker writes no document over the limit, and nothing of it is printed.
func TestAccessKeepsItsToken(t *testing.T) {
	t.Parallel()

	long := access()
	long.Token = handover.NewToken(strings.Repeat("x", handover.MaxAccess))

	var document bytes.Buffer

	err := long.Encode(&document)
	if err == nil || document.Len() != 0 {
		t.Errorf("a document of %d bytes: %v", document.Len(), err)
	}

	zero := access()
	zero.ExpiresIn = 0

	err = zero.Encode(&document)
	if err == nil || document.Len() != 0 {
		t.Errorf("zero lifetime wrote %d bytes: %v", document.Len(), err)
	}

	var logs bytes.Buffer

	slog.New(slog.NewJSONHandler(&logs, nil)).Info("made", "access", access())
	slog.New(slog.NewTextHandler(&logs, nil)).Info("made", "access", access())
	fmt.Fprintf(&logs, "%v %+v %#v %s", access(), access(), access(), access().Token)

	marshaled, err := json.Marshal(access(), json.Deterministic(true),
		json.WithMarshalers(json.MarshalToFunc(func(enc *jsontext.Encoder, d time.Duration) error {
			return enc.WriteToken(jsontext.Int(int64(d)))
		})))
	if err != nil {
		t.Fatal(err)
	}

	_, _ = logs.Write(marshaled)

	if strings.Contains(logs.String(), madeUp) {
		t.Errorf("the token is in %s", logs.String())
	}
}
