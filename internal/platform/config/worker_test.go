// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package config_test

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/platform/config"
)

// loadFile reads one configuration file in place of the others.
func loadFile(t *testing.T, text string) (config.Config, error) {
	t.Helper()

	path := filepath.Join(t.TempDir(), "config.toml")

	err := os.WriteFile(path, []byte(text), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	lookup := func(key string) (string, bool) { return path, key == configEnv }

	return config.LoadFlags(nil, lookup, 8081, io.Discard)
}

// The owner keeps 8 GiB of memory and no processor, unless a file says otherwise.
func TestWorkerReserve(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		text   string
		memory int64
		cpus   int
	}{
		{"", 8 << 30, 0},
		{"[worker]", 8 << 30, 0},
		{"[worker]\nreserved_cpus=2", 8 << 30, 2},
		{"[worker]\nreserved_memory='0B'\nreserved_cpus=65535", 0, 65535},
		{"[worker]\nreserved_memory='512MiB'", 512 << 20, 0},
	} {
		cfg, err := loadFile(t, test.text)
		if err != nil || cfg.Worker.ReservedBytes != test.memory ||
			cfg.Worker.ReservedCPUs != test.cpus {
			t.Errorf("%q: got %+v, %v", test.text, cfg.Worker, err)
		}
	}
}

// Safety: a reserve that can't be one stops the program, which names the key.
func TestWorkerReserveRefused(t *testing.T) {
	t.Parallel()

	const size, count = "reserved_memory", "reserved_cpus"

	for text, key := range map[string]string{
		"reserved_memory='-1GiB'":            size,
		"reserved_memory='8GB'":              size,
		"reserved_memory='8'":                size,
		"reserved_memory=8":                  size,
		"reserved_memory=''":                 size,
		"reserved_memory='9999999999TiB'":    size,
		"reserved_cpus=-1":                   count,
		"reserved_cpus=65536":                count,
		"reserved_cpus=99999999999999999999": count,
		"reserved_cpus='2'":                  count,
		"reserved_gpus=1":                    "reserved_gpus",
	} {
		_, err := loadFile(t, "[worker]\n"+text)
		if err == nil || !strings.Contains(err.Error(), "worker."+key) {
			t.Errorf("%q: got %v, want an error about %s", text, err, key)
		}
	}
}

// Safety: a file that's committed in a repository can't set the reserve, and a
// private one in the same checkout can.
func TestWorkerReserveCommitted(t *testing.T) {
	t.Chdir(t.TempDir())

	for _, dir := range []string{repositoryConfigDir, ".git/afakt"} {
		err := os.MkdirAll(dir, 0o700)
		if err != nil {
			t.Fatal(err)
		}
	}

	_, err := loadCheckout(t, ".git/afakt/config.toml")
	if err != nil {
		t.Fatal(err)
	}

	got, err := loadCheckout(t, ".afakt/config.toml")
	if err == nil ||
		!strings.Contains(err.Error(), "committed config cannot set the [worker] table") {
		t.Errorf("committed: got %+v, %v", got.Worker, err)
	}
}

// loadCheckout reads a checkout whose one file at path keeps three processors.
func loadCheckout(t *testing.T, path string) (config.Config, error) {
	t.Helper()

	err := os.WriteFile(path, []byte("[worker]\nreserved_cpus=3"), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	lookup := func(string) (string, bool) { return "", false }

	got, err := loader(nil, nil, false).LoadFlags(nil, lookup, 8081)
	if err == nil && got.Worker.ReservedCPUs != 3 {
		t.Errorf("%s: got %+v", path, got.Worker)
	}

	removed := os.Remove(path)
	if removed != nil {
		t.Fatal(removed)
	}

	return got, err
}

func TestCheckWorkerName(t *testing.T) {
	t.Parallel()

	for _, name := range []string{"a", "worker-1", "mac-mini-01", strings.Repeat("a", 63)} {
		err := config.CheckWorkerName(name)
		if err != nil {
			t.Errorf("CheckWorkerName(%q) = %v, want nil", name, err)
		}
	}

	bad := []string{"", "Alpha", "1worker", "worker_1", "-worker", strings.Repeat("a", 64)}
	for _, name := range bad {
		err := config.CheckWorkerName(name)
		if err == nil {
			t.Errorf("CheckWorkerName(%q) = nil, want error", name)
		}
	}
}
