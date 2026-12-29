// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package guestrules_test

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"strings"
	"testing"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/support/wire"
	"go.tbhb.dev/afakt/internal/support/wire/guestrules"
)

// check decodes each message, and runs the rule on it.
func check[T any](t *testing.T, rule func(T) error, messages map[string]error) {
	t.Helper()

	for message, want := range messages {
		params, err := wire.Decode[T]([]byte(message))
		if err != nil {
			t.Fatal(err)
		}

		err = rule(params)
		if !errors.Is(err, want) {
			t.Errorf("%s: %v, want %v", message, err, want)
		}
	}
}

func TestSignal(t *testing.T) {
	t.Parallel()

	check(t, guestrules.Signal, map[string]error{
		`{"signal":"TERM","container":"main"}`:               nil,
		`{"signal":"TERM","task_id":"a"}`:                    nil,
		`{"signal":"TERM"}`:                                  wire.ErrInvalid,
		`{"signal":"TERM","container":"main","task_id":"a"}`: wire.ErrInvalid,
	})
}

func TestContainerCreate(t *testing.T) {
	t.Parallel()

	const (
		held = `{"hold":true,"security":{"exec":{"landlock":"wide"}}`
		main = `{"args":["sh"],"working_dir":"/w","security":{"main":{"landlock":"none"}}`
	)

	check(t, guestrules.ContainerCreate, map[string]error{
		held + `}`:                                   nil,
		main + `}`:                                   nil,
		held + `,"args":["sh"]}`:                     wire.ErrInvalid,
		held + `,"working_dir":"/"}`:                 wire.ErrInvalid,
		held + `,"tty":true}`:                        wire.ErrInvalid,
		held + `,"stdin":true}`:                      wire.ErrInvalid,
		main + `,"tty":true}`:                        wire.ErrInvalid,
		main + `,"tty":true,"stdin":false}`:          wire.ErrInvalid,
		main + `,"tty":true,"stdin":true}`:           nil,
		`{"hold":true,` + main[1:] + `}`:             wire.ErrInvalid,
		`{"working_dir":"/","security":{"main":{}}}`: wire.ErrInvalid,
		`{"args":["sh"],"security":{"main":{}}}`:     wire.ErrInvalid,
		`{"args":["sh"],"working_dir":"/"}`:          wire.ErrInvalid,
		main + `,"env":["A=\u0000"]}`:                wire.ErrInvalid,
		main + `,"image_env":["A=\u0000"]}`:          wire.ErrInvalid,
		`{"args":["sh"],"working_dir":"/w/../etc","security":{"main":{}}}`: wire.ErrInvalid,
	})
}

func TestTasks(t *testing.T) {
	t.Parallel()

	check(t, guestrules.ContainerStart, map[string]error{
		`{"name":"main"}`: nil,
		`{"task_id":"a","tunnel":{"id":"a","input_id":"b"}}`: nil,
		`{"tunnel":{"id":"a","input_id":"b"}}`:               wire.ErrInvalid,
		`{"tty_size":{"width":1,"height":1}}`:                wire.ErrInvalid,
		`{"task_id":"a","tunnel":{"id":"a","input_id":"a"}}`: wire.ErrInvalid,
	})
	check(t, guestrules.Exec, map[string]error{
		`{"command":{"args":["ls"]}}`:                                    nil,
		`{"command":{"args":["\u0000"]}}`:                                wire.ErrInvalid,
		`{"command":{"args":["ls"],"dir":"/\u0000"}}`:                    wire.ErrInvalid,
		`{"command":{"args":["ls"]},"tunnel":{"id":"a","input_id":"a"}}`: wire.ErrInvalid,
	})
	check(t, guestrules.Attach, map[string]error{
		`{"tunnel":{"id":"a","input_id":"b"}}`: nil,
		`{"tunnel":{"id":"a","input_id":"a"}}`: wire.ErrInvalid,
	})
}

func TestExits(t *testing.T) {
	t.Parallel()

	check(t, guestrules.ContainerExited, map[string]error{
		`{"reason":"exited","code":0}`:       nil,
		`{"reason":"oom_killed","code":137}`: nil,
		`{"reason":"lost"}`:                  nil,
		`{"reason":"exited"}`:                wire.ErrInvalid,
		`{"reason":"lost","code":0}`:         wire.ErrInvalid,
	})
	check(t, guestrules.ExecStatus, map[string]error{
		`{"type":"truncated","missed_bytes":1}`:          nil,
		`{"type":"exit","code":0}`:                       nil,
		`{"type":"exit","lost":true}`:                    nil,
		`{"type":"truncated"}`:                           wire.ErrInvalid,
		`{"type":"truncated","missed_bytes":1,"code":0}`: wire.ErrInvalid,
		`{"type":"exit","code":0,"missed_bytes":1}`:      wire.ErrInvalid,
		`{"type":"exit"}`:                                wire.ErrInvalid,
		`{"type":"exit","code":0,"lost":true}`:           wire.ErrInvalid,
	})
}

// certificate makes a certificate and its key, in PEM.
func certificate(t *testing.T, authority bool, name string) (string, string) {
	t.Helper()

	var template x509.Certificate

	template.IsCA, template.BasicConstraintsValid = authority, true
	template.Subject.CommonName = name

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		panic(err) // nilaway doesn't see that t.Fatal ends the test
	}

	der, certErr := x509.CreateCertificate(rand.Reader, &template, &template, &key.PublicKey, key)
	private, keyErr := x509.MarshalPKCS8PrivateKey(key)

	err = errors.Join(certErr, keyErr)
	if err != nil {
		t.Fatal(err)
	}

	encode := func(kind string, data []byte) string {
		return string(pem.EncodeToMemory(&pem.Block{Type: kind, Headers: nil, Bytes: data}))
	}

	return encode("CERTIFICATE", der), encode("PRIVATE KEY", private)
}

// Only the certificate of an authority crosses, and never a key.
func TestCACertificate(t *testing.T) {
	t.Parallel()

	good, key := certificate(t, true, "")
	other, _ := certificate(t, true, "")
	leaf, _ := certificate(t, false, "")
	long, _ := certificate(t, true, strings.Repeat("a", 8192))
	begin, body, _ := strings.Cut(good, "\n")

	for name, test := range map[string]struct {
		text string
		want error
	}{
		"an authority":         {good, nil},
		"a key in front":       {key + good, wire.ErrInvalid},
		"a key behind":         {good + key, wire.ErrInvalid},
		"only a key":           {key, wire.ErrInvalid},
		"two certificates":     {good + other, wire.ErrInvalid},
		"no authority":         {leaf, wire.ErrInvalid},
		"text in front":        {"a\n" + good, wire.ErrInvalid},
		"text behind":          {good + "a", wire.ErrInvalid},
		"a header":             {begin + "\nA: b\n\n" + body, wire.ErrInvalid},
		"another type":         {strings.ReplaceAll(good, "CERT", "X509 CERT"), wire.ErrInvalid},
		"a key as certificate": {strings.ReplaceAll(key, "PRIVATE KEY", "CERTIFICATE"), wire.ErrInvalid},
		"too long":             {long, wire.ErrInvalid},
		"empty":                {"", wire.ErrInvalid},
	} {
		//nolint:exhaustruct_v5 // The rule reads nothing else.
		err := guestrules.ContainerCreate(guestv1.ContainerCreateParams{
			Hold: true, CaCertificate: &test.text,
		})
		if !errors.Is(err, test.want) {
			t.Errorf("%s: %v, want %v", name, err, test.want)
		}

		text := fmt.Sprint(err) // Each base64 of DER begins with MI.
		if strings.Contains(text, "BEGIN") || strings.Contains(text, "MI") {
			t.Errorf("%s: the error quotes the text: %v", name, err)
		}
	}
}

func TestWorkspaceCheckout(t *testing.T) {
	t.Parallel()

	// with is a call that passes, but for one field.
	with := func(field, value string) string {
		fields := map[string]string{
			"id": `"a"`, "format": `"sha1"`, "commit": `"` + strings.Repeat("0a", 20) + `"`,
			"size": "1", "tunnel": `{"id":"out","input_id":"in"}`,
		}
		fields[field] = value

		if value == "" {
			delete(fields, field)
		}

		members := make([]string, 0, len(fields))

		for name, value := range fields {
			members = append(members, `"`+name+`":`+value)
		}

		return "{" + strings.Join(members, ",") + "}"
	}
	commit := func(digits int) string { return `"` + strings.Repeat("f", digits) + `"` }
	long := strings.Replace(with("format", `"sha256"`), strings.Repeat("0a", 20),
		strings.Repeat("0a", 32), 1)

	check(t, guestrules.WorkspaceCheckout, map[string]error{
		with("size", "1"):                                 nil,
		with("size", "536870912"):                         nil,
		with("size", "0"):                                 wire.ErrInvalid,
		with("size", "-1"):                                wire.ErrInvalid,
		with("size", "536870913"):                         wire.ErrInvalid,
		with("size", ""):                                  wire.ErrInvalid,
		long:                                              nil,
		with("format", `"sha256"`):                        wire.ErrInvalid, // commit too short
		with("format", `"md5"`):                           wire.ErrInvalid,
		with("format", ""):                                wire.ErrInvalid,
		with("commit", commit(39)):                        wire.ErrInvalid,
		with("commit", commit(41)):                        wire.ErrInvalid,
		with("commit", commit(64)):                        wire.ErrInvalid,
		with("commit", `"HEAD`+commit(36)[1:]):            wire.ErrInvalid,
		with("commit", strings.ToUpper(commit(40))):       wire.ErrInvalid,
		with("commit", ""):                                wire.ErrInvalid,
		with("id", `"A.b_c-9"`):                           nil,
		with("id", `"`+strings.Repeat("a", 64)+`"`):       nil,
		with("id", `"`+strings.Repeat("a", 65)+`"`):       wire.ErrInvalid,
		with("id", `".checkout"`):                         wire.ErrInvalid,
		with("id", `"a/b"`):                               wire.ErrInvalid,
		with("id", ""):                                    wire.ErrInvalid,
		with("tunnel", `{"id":"same","input_id":"same"}`): wire.ErrInvalid,
		with("tunnel", ""):                                wire.ErrInvalid,
	})
}

func TestWorkspaceCheckoutUnknownField(t *testing.T) {
	t.Parallel()

	for _, message := range []string{
		`{"repository":"/src"}`,
		`{"tunnel":{"id":"out","input_id":"in","url":"x"}}`,
	} {
		_, err := wire.Decode[guestv1.WorkspaceCheckoutParams]([]byte(message))
		if !errors.Is(err, wire.ErrInvalid) {
			t.Errorf("%s: %v", message, err)
		}
	}
}
