// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package imagedisk_test

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/json/v2"
	"encoding/pem"
	"errors"
	"fmt"
	"strings"
	"testing"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/imagedisk"
)

// held and running are requests that pass, without and with a main process.
func held() guestv1.ContainerCreateParams {
	var image imagedisk.Image

	image.Digest = "sha256:" + strings.Repeat("a", 64)

	return image.Container(nil)
}

func running() guestv1.ContainerCreateParams {
	var image imagedisk.Image

	image.Digest = "sha256:" + strings.Repeat("a", 64)

	return image.Container([]string{"sh"})
}

// Each case changes one thing of a request that passes, and want is the text of
// its refusal, or empty when it passes too.
func TestCheckCreateRules(t *testing.T) {
	t.Parallel()

	type params = guestv1.ContainerCreateParams

	const (
		hold, main = "hold takes no", "without hold"
		nul        = "a NUL in"
	)

	args, dir, unclean, zero := []string{"sh"}, "/w", "/w/../etc", []string{"A=\x00"}
	task := &guestv1.TaskSecurity{Landlock: guestv1.LandlockRulesNone}

	for name, test := range map[string]struct {
		base   func() params
		change func(*params)
		want   string
	}{
		"held":                {held, func(*params) {}, ""},
		"held with args":      {held, func(p *params) { p.Args = &args }, hold},
		"held with a folder":  {held, func(p *params) { p.WorkingDir = &dir }, hold},
		"held with a main":    {held, func(p *params) { p.Security.Main = task }, hold},
		"held with tty":       {held, func(p *params) { p.Tty = true }, hold},
		"held with stdin":     {held, func(p *params) { p.Stdin = true }, hold},
		"running":             {running, func(*params) {}, ""},
		"no args":             {running, func(p *params) { p.Args = nil }, main},
		"no folder":           {running, func(p *params) { p.WorkingDir = nil }, main},
		"no main":             {running, func(p *params) { p.Security.Main = nil }, main},
		"tty":                 {running, func(p *params) { p.Tty = true }, "tty requires stdin"},
		"tty and stdin":       {running, func(p *params) { p.Tty, p.Stdin = true, true }, ""},
		"an unclean folder":   {running, func(p *params) { p.WorkingDir = &unclean }, "clean path"},
		"zero in a variable":  {running, func(p *params) { p.Env = &zero }, nul},
		"zero in image's one": {running, func(p *params) { p.ImageEnv = &zero }, nul},
		"an unknown rule": {running, func(p *params) {
			p.Security.Exec.Landlock = "some"
		}, "TaskSecurity"},
		"no disk": {running, func(p *params) { p.Disk = "" }, "pattern"},
	} {
		request := test.base()
		test.change(&request)

		err := imagedisk.CheckCreate(request)
		if (err == nil) != (test.want == "") || !strings.Contains(fmt.Sprint(err), test.want) {
			t.Errorf("%s: %v, want %q", name, err, test.want)
		}
	}
}

// The limit counts the whole request, and not the parameters alone.
func TestCheckCreateSizeLimit(t *testing.T) {
	t.Parallel()

	const limit = 64 << 10

	size := func(request guestv1.ContainerCreateParams) int {
		params, err := json.Marshal(request)
		if err != nil {
			t.Fatal(err)
		}

		data, err := json.Marshal(guestv1.Request{
			Jsonrpc: guestv1.VersionN20, Id: "c_00000000000000000000000000",
			Method: "container.create", Params: params,
		})
		if err != nil {
			t.Fatal(err)
		}

		return len(data)
	}

	request := running()
	room := limit - size(request) + len((*request.Args)[0])

	for extra, want := range map[int]bool{0: true, 1: false} {
		args := []string{strings.Repeat("a", room+extra)}
		request.Args = &args

		if got := size(request); got != limit+extra {
			t.Fatalf("the request has %d bytes, want %d", got, limit+extra)
		}

		err := imagedisk.CheckCreate(request)
		if (err == nil) != want {
			t.Errorf("%d bytes over: %v", extra, err)
		}
	}
}

// An error can quote the request, so it stays short.
func TestCheckCreateShortError(t *testing.T) {
	t.Parallel()

	request := running()
	request.User = strings.Repeat("\x01", 4000)

	err := imagedisk.CheckCreate(request)
	if err == nil || len(err.Error()) > 400 || strings.ContainsRune(err.Error(), 1) {
		t.Errorf("%d bytes: %.500q", len(fmt.Sprint(err)), fmt.Sprint(err))
	}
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
func TestCheckCreateCACertificate(t *testing.T) {
	t.Parallel()

	good, key := certificate(t, true, "")
	other, _ := certificate(t, true, "")
	leaf, _ := certificate(t, false, "")
	long, _ := certificate(t, true, strings.Repeat("a", 8192))
	begin, body, _ := strings.Cut(good, "\n")

	const refused = "isn't just one PEM certificate"

	for name, test := range map[string]struct{ text, want string }{
		"an authority":         {good, ""},
		"a key in front":       {key + good, refused},
		"a key behind":         {good + key, refused},
		"only a key":           {key, refused},
		"two certificates":     {good + other, refused},
		"no authority":         {leaf, refused},
		"text in front":        {"a\n" + good, refused},
		"text behind":          {good + "a", refused},
		"a header":             {begin + "\nA: b\n\n" + body, refused},
		"another type":         {strings.ReplaceAll(good, "CERT", "X509 CERT"), refused},
		"a key as certificate": {strings.ReplaceAll(key, "PRIVATE KEY", "CERTIFICATE"), refused},
		"a long one":           {long, "maxLength"},
		"empty":                {"", ""}, // The message leaves it out.
	} {
		request := held()
		request.CaCertificate = &test.text

		err := imagedisk.CheckCreate(request)
		text := fmt.Sprint(err)

		if (err == nil) != (test.want == "") || !strings.Contains(text, test.want) {
			t.Errorf("%s: %v, want %q", name, err, test.want)
		}

		// Each base64 of DER begins with MI. The schema's error quotes the start of a
		// text that's too long, as before.
		quoted := strings.Contains(text, "BEGIN") || strings.Contains(text, "MI")
		if name != "a long one" && quoted {
			t.Errorf("%s: the error quotes the text: %v", name, err)
		}
	}
}
