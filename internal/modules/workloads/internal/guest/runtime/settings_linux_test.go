// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package runtime //nolint:testpackage // Uses the made-up containerd's types.

import (
	"encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/containerd/containerd/v2/pkg/oci"

	"go.tbhb.dev/afakt/internal/modules/workloads"
)

// The authority and the bundle are readable, and an empty authority clears both files.
func TestCertificateFile(t *testing.T) {
	t.Parallel()

	t.Run("image without roots", func(t *testing.T) {
		t.Parallel()
		checkCertificateFiles(t, "")
	})
	t.Run("image with roots", func(t *testing.T) {
		t.Parallel()
		checkCertificateFiles(t, "image root with no final newline")
	})
}

func checkCertificateFiles(t *testing.T, roots string) {
	t.Helper()

	image, folder := t.TempDir(), t.TempDir()
	parent := filepath.Join(folder, "ca")

	if roots != "" {
		writeImageRoots(t, image, roots)
	}

	for _, certificate := range []string{"first boot", "second boot"} {
		err := writeCertificate(folder, image, certificate)
		if err != nil {
			t.Fatal(err)
		}

		bundle := certificate
		if roots != "" {
			bundle = roots + "\n" + certificate
		}

		checkPEM(t, filepath.Join(parent, "afakt.pem"), certificate)
		checkPEM(t, filepath.Join(parent, "bundle.pem"), bundle)
	}

	info, err := os.Stat(parent)
	if err != nil || info == nil || info.Mode() != os.ModeDir|0o755 {
		t.Errorf("certificate directory mode: %v, %v", info, err)
	}

	err = writeCertificate(folder, image, "")
	if left, _ := os.ReadDir(folder); err != nil || len(left) != 0 {
		t.Error("without a certificate:", left, err)
	}
}

// A Fedora image uses an absolute symlink inside its root.
func writeImageRoots(t *testing.T, image, roots string) {
	t.Helper()

	const target = "/etc/pki/ca-trust/tls-ca-bundle.pem"

	certs := filepath.Join(image, "etc/pki/tls/certs")
	path := filepath.Join(image, target)

	err := errors.Join(os.MkdirAll(certs, 0o700), os.MkdirAll(filepath.Dir(path), 0o700))
	if err != nil {
		t.Fatal(err)
	}

	err = errors.Join(
		os.WriteFile(path, []byte(roots), 0o600),
		os.Symlink(target, filepath.Join(certs, "ca-bundle.crt")),
	)
	if err != nil {
		t.Fatal(err)
	}
}

func checkPEM(t *testing.T, name, want string) {
	t.Helper()

	data, err := os.ReadFile(filepath.Clean(name))
	info, statErr := os.Stat(name)

	if err != nil || statErr != nil || info == nil || info.Mode() != 0o444 || string(data) != want {
		t.Errorf("%s = %q, mode %v, errors %v and %v; want %q, read-only",
			name, data, info, err, statErr, want)
	}
}

// A failure writing either file removes the directory and both files.
func TestCertificateCutOff(t *testing.T) {
	t.Parallel()

	for file, target := range map[string]string{"afakt.pem": "/proc/self/comm", "bundle.pem": "/dev/full"} {
		parent := filepath.Join(t.TempDir(), "ca")
		err := errors.Join(os.Mkdir(parent, 0o700), os.Symlink(target, filepath.Join(parent, file)))

		failed := fillCertificates(parent, filepath.Join(parent, "afakt.pem"), t.TempDir(), "a")
		_, gone := os.Lstat(parent)

		if err != nil || failed == nil || !errors.Is(gone, os.ErrNotExist) {
			t.Error(target, err, failed, gone)
		}
	}
}

// A bundle path naming a pipe fails before the reader can block.
func TestInvalidImageRoots(t *testing.T) {
	t.Parallel()

	image, folder := t.TempDir(), t.TempDir()
	roots := filepath.Join(image, "etc/ssl/cert.pem")

	err := errors.Join(
		os.MkdirAll(filepath.Dir(roots), 0o700),
		syscall.Mkfifo(roots, 0o600),
	)
	if err != nil {
		t.Fatal(err)
	}

	err = writeCertificate(folder, image, "authority")
	if left, _ := os.ReadDir(folder); !errors.Is(err, os.ErrInvalid) || len(left) != 0 {
		t.Error("invalid image roots:", left, err)
	}
}

// Only a guest has ownFolder, so the write fails here.
func TestCertificateNotWritten(t *testing.T) {
	t.Parallel()

	subject, daemon := workload(t)
	params := strings.Replace(held, "{", `{"caCertificate":"a",`, 1)
	failed := createContainer(t, subject, params)
	_, start := startContainer(t, subject, `{"name":"main"}`)

	if !strings.HasPrefix(failed, "write "+ownFolder+"/ca/afakt.pem: ") ||
		daemon.spec != "" || start != "no_such_container" {
		t.Error("got", failed, daemon.spec, start)
	}
}

// Each name is there once, with the value of the last source that has it.
func TestEnvironment(t *testing.T) {
	t.Parallel()

	host, _ := os.Hostname()
	image := `["PATH=/bin","A=1","A=2","B=image","HOME=/image","HOSTNAME=image"]`

	for _, test := range []struct{ env, command, main, exec string }{
		{
			`[]`, `[]`,
			"PATH=/bin A=2 B=image HOME=/home/run HOSTNAME=" + host,
			"PATH=/bin A=2 B=image HOME=/home/run HOSTNAME=" + host,
		},
		{
			`["B=","HOME=/own","HOSTNAME=own","C=1","C=2"]`,
			`["A=","C=3","D=1","HOME=/exec","D=2"]`,
			"PATH=/bin A=2 B= HOME=/own HOSTNAME=own C=2",
			"PATH=/bin A= B= HOME=/exec HOSTNAME=own C=3 D=2",
		},
	} {
		subject, daemon := workload(t)
		served := make(chan string, 1)

		params := strings.Replace(command, `["HOME=/image"]`, image, 1)
		params = strings.Replace(params, `["A=spec"]`, test.env, 1)
		created := createContainer(t, subject, params)
		_, started := startContainer(t, subject, `{"name":"main"}`)
		params = fmt.Sprintf(request, "a", "exit 0")
		params = strings.Replace(params, `]}`, `],"env":`+test.command+`}`, 1)
		_, executed := execCommand(t, subject, params)

		if created+started+executed != "<nil><nil><nil>" {
			t.Fatal(created, started, executed)
		}

		serve(t, subject, "a", func(task workloads.GuestTask) { served <- collect(t, task) })
		<-served

		var spec oci.Spec

		err := json.Unmarshal([]byte(daemon.spec), &spec)
		if err != nil {
			t.Fatal(err)
		}

		main, exec := strings.Join(spec.Process.Env, " "), strings.Join(daemon.described.Env, " ")
		if main != test.main || exec != test.exec {
			t.Errorf("process 1 has %s, and the command %s", main, exec)
		}
	}
}
