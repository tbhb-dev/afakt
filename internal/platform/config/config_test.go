// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package config_test

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/platform/config"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/folders"
)

var (
	errImageDenied = errors.New("denied")
	errImageCred   = errors.New("image user:pass@example.com/repo")
)

func TestSafeFlagErrorKeepsImageDigests(t *testing.T) {
	t.Parallel()

	sum := strings.Repeat("a", 64)

	digestErr := fmt.Errorf("image docker.io/library/debian@sha256:%s: %w", sum, errImageDenied)

	got := config.SafeFlagError(digestErr)
	if !errors.Is(got, digestErr) {
		t.Fatalf("digest error redacted: %v", got)
	}

	credErr := fmt.Errorf("%w@sha256:%s", errImageCred, sum)

	got = config.SafeFlagError(credErr)
	if strings.Contains(got.Error(), "pass") {
		t.Fatalf("credential error leaked: %v", got)
	}
}

const (
	homeEnv      = "HOME"
	configEnv    = "AFAKT_CONFIG"
	noUserConfig = "no-user-config"
	publicIP     = "8.8.8.8"
	publicIPv6   = "2606:4700:4700::1111"
	anyIP        = "0.0.0.0"
	portKey      = "port"
	assetsEnv    = "AFAKT_STORAGE_ASSETS"
	relativeDir  = "relative"
	enabled      = "true"
	disabled     = "false"
	loopbackIP   = "127.0.0.1"
	temporalAddr = "temporal-address"

	defaultSocket = "/default.sock"
)

// resolver stands in for a system's driver.
type resolver struct {
	files    []string
	err      error
	relative bool
}

func (r resolver) HostConfigFiles(
	folders.Lookup,
	string,
) ([]string, error) {
	return r.files, r.err
}
func (r resolver) AllowRelativeAssets() bool { return r.relative }

func (resolver) Resolve(
	_ folders.Lookup, assets folders.Assets, _ bool,
) (folders.Folders, error) {
	var found folders.Folders

	found.Assets, found.Socket = cmp.Or(assets.Env, assets.File), defaultSocket

	return found, nil
}

func (resolver) Local(
	_ context.Context, _ folders.Lookup, assets folders.Assets,
) (folders.Folders, error) {
	return folders.Own(assets), nil
}

func loader(files []string, err error, relative bool) config.Loader {
	return config.Loader{Folders: resolver{files, err, relative}}
}

func TestLoadFlags(t *testing.T) {
	t.Parallel()

	const (
		filePort = "port=12"
		envPort  = "AFAKT_SERVER_PORT"
	)

	for _, test := range []struct {
		name, file string
		env        map[string]string
		changed    map[string]string
		want       uint16
		invalid    bool
	}{
		{"default", "", nil, nil, 8080, false},
		{"file", filePort, nil, nil, 12, false},
		{"env", filePort, map[string]string{envPort: "14"}, nil, 14, false},
		{"flag", filePort, map[string]string{envPort: "14"}, map[string]string{portKey: "0"}, 0, false},
		{"empty", "", map[string]string{envPort: ""}, nil, 0, true},
		{"range", "", nil, map[string]string{portKey: "65536"}, 0, true},
		{"negative", "port=-1", nil, nil, 0, true},
		{"unknown", "secret='x'", nil, map[string]string{portKey: "0"}, 0, true},
		{"malformed", "port=", nil, nil, 0, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			path := filepath.Join(t.TempDir(), "config.toml")

			err := os.WriteFile(path, []byte(test.file), 0o600)
			if err != nil {
				t.Fatal(err)
			}

			lookup := func(key string) (string, bool) {
				if key == configEnv {
					return path, true
				}

				value, ok := test.env[key]

				return value, ok
			}

			got, err := config.LoadFlags(test.changed, lookup, 8080, io.Discard)
			if (err != nil) != test.invalid || got.Port != test.want {
				t.Fatalf("got %v, %v; want port %d, invalid %t", got, err, test.want, test.invalid)
			}
		})
	}
}

func TestRenamedEnvironmentBindings(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	path := filepath.Join(root, "config.toml")

	err := os.WriteFile(path, nil, 0o600)
	if err != nil {
		t.Fatal(err)
	}

	assets := filepath.Join(root, "assets")
	credentials := filepath.Join(root, "nats.creds")
	secret := filepath.Join(root, "github.secret")
	env := map[string]string{
		configEnv:                           path,
		"AFAKT_SERVER_PORT":                 "4321",
		assetsEnv:                           assets,
		"AFAKT_NATS_CREDENTIALS_FILE":       credentials,
		"AFAKT_WEBHOOKS_GITHUB_SECRET_FILE": secret,
		"AFAKT_SECRET_KEY_FILE":             secret + ".key",
	}
	lookup := func(key string) (string, bool) {
		value, ok := env[key]

		return value, ok
	}

	got, err := config.LoadFlags(nil, lookup, 8080, io.Discard)
	if err != nil {
		t.Fatal(err)
	}

	if got.Port != 4321 || got.Source != "AFAKT_SERVER_PORT" || got.Folders.Assets != assets ||
		got.NATSCredsFile != credentials || got.WebhookSecretFile != secret ||
		got.SecretKeyFile != secret+".key" {
		t.Errorf("unexpected configuration: %+v", got)
	}
}

func TestConfigReadErrorOmitsPath(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "SECRET.toml")
	lookup := func(key string) (string, bool) {
		if key == configEnv {
			return path, true
		}

		return "", false
	}

	_, err := config.LoadFlags(nil, lookup, 8080, io.Discard)
	if !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected missing config file, got %v", err)
	}

	const want = "could not read config file (AFAKT_CONFIG): "

	message := err.Error()
	if strings.Contains(message, "SECRET") || !strings.Contains(message, want) {
		t.Errorf("unexpected config read error: %s", message)
	}
}

func TestConfigContentErrorsOmitPath(t *testing.T) {
	const marker = "secret-directory"

	root := filepath.Join(t.TempDir(), marker)
	for _, dir := range []string{".git", repositoryConfigDir} {
		err := os.MkdirAll(filepath.Join(root, dir), 0o700)
		if err != nil {
			t.Fatal(err)
		}
	}

	t.Chdir(root)

	path := filepath.Join(root, repositoryConfigDir, "config.toml")
	for _, test := range []struct {
		explicit bool
		body     string
		want     string
	}{
		{true, "port=", "config file (AFAKT_CONFIG): expected port = 0..65535: toml:"},
		{false, "[server]", "config file (repository): committed config cannot set listeners or service addresses"},
	} {
		err := os.WriteFile(path, []byte(test.body), 0o600)
		if err != nil {
			t.Fatal(err)
		}

		lookup := func(key string) (string, bool) {
			if key == configEnv && test.explicit {
				return path, true
			}

			return "", false
		}

		changed := map[string]string{noUserConfig: enabled}

		_, err = config.LoadFlags(changed, lookup, 8080, io.Discard)
		if err == nil || !strings.Contains(err.Error(), test.want) ||
			strings.Contains(err.Error(), marker) {
			t.Errorf("config %q: got %v, want %q without the path", test.body, err, test.want)
		}
	}
}

func TestLoadFlagsCredentials(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "config.toml")
	lookup := func(key string) (string, bool) { return path, key == configEnv }

	err := os.WriteFile(path, nil, 0o600)
	if err != nil {
		t.Fatal(err)
	}

	for _, scheme := range []string{"postgres", "nats"} {
		name := scheme + "-url"
		value := scheme + "://user:private@localhost"

		var output strings.Builder

		_, err := config.LoadFlags(map[string]string{name: value}, lookup, 8080, &output)
		if err == nil || !strings.Contains(err.Error(), "--"+name) ||
			strings.Contains(err.Error()+output.String(), "private") {
			t.Errorf("%s: expected a redacted flag error", name)
		}
	}
}

func TestLoadFlagsUserConfig(t *testing.T) {
	root := t.TempDir()
	t.Chdir(root)

	path := filepath.Join(root, "config.toml")

	err := os.WriteFile(path, []byte("port=42"), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	working, broken := loader([]string{path}, nil, false), loader(nil, os.ErrPermission, false)
	env := map[string]string{}
	lookup := func(key string) (string, bool) {
		value, ok := env[key]

		return value, ok
	}

	for _, test := range []struct {
		envValue string
		changed  map[string]string
		want     uint16
	}{
		{disabled, nil, 42},
		{enabled, nil, 8080},
		{disabled, map[string]string{noUserConfig: enabled}, 8080},
		{enabled, map[string]string{noUserConfig: disabled}, 42},
	} {
		env["AFAKT_NO_USER_CONFIG"] = test.envValue

		// Only a load that reads the host's files needs to find them.
		_, err := broken.LoadFlags(test.changed, lookup, 8080)
		if errors.Is(err, os.ErrPermission) != (test.want == 42) {
			t.Errorf("env %s, flags %v, no folder: %v", test.envValue, test.changed, err)
		}

		got, err := working.LoadFlags(test.changed, lookup, 8080)
		if err != nil || got.Port != test.want {
			t.Errorf(
				"env %s, flags %v: got %d, %v; want %d",
				test.envValue,
				test.changed,
				got.Port,
				err,
				test.want,
			)
		}
	}
}

func TestLoadFlagsAddresses(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "config.toml")

	err := os.WriteFile(path, nil, 0o600)
	if err != nil {
		t.Fatal(err)
	}

	env := map[string]string{
		configEnv:                  path,
		"AFAKT_TEMPORAL_ADDRESS":   "env",
		"AFAKT_TEMPORAL_NAMESPACE": "namespace",
	}
	lookup := func(key string) (string, bool) {
		value, ok := env[key]

		return value, ok
	}
	changed := map[string]string{
		temporalAddr:   "",
		"postgres-url": "postgres://localhost/db",
		"nats-url":     "nats://localhost",
	}

	got, err := config.LoadFlags(changed, lookup, 8080, io.Discard)
	if err != nil || got.TemporalAddress != "" || got.TemporalNamespace != "namespace" ||
		got.PostgresURL != changed["postgres-url"] || got.NATSURL != changed["nats-url"] {
		t.Errorf("address flags: got %v, %v", got.Addresses, err)
	}
}

func TestFileLayers(t *testing.T) {
	root := t.TempDir()
	t.Chdir(root)
	system, user := filepath.Join(root, "system.toml"), filepath.Join(root, "user.toml")
	layers := loader([]string{system, user}, nil, false)
	env := map[string]string{}
	lookup := func(name string) (string, bool) {
		value, found := env[name]

		return value, found
	}
	write := func(name, value string) {
		t.Helper()

		path := filepath.Join(root, name)

		err := os.MkdirAll(filepath.Dir(path), 0o700)
		if err != nil {
			t.Fatal(err)
		}

		err = os.WriteFile(path, []byte(value), 0o600)
		if err != nil {
			t.Fatal(err)
		}
	}
	write(".git", "gitdir: common/worktrees/one")
	write("common/worktrees/one/commondir", "../..")

	for index, name := range []string{
		"system.toml",
		"user.toml",
		".afakt/config.toml",
		"common/afakt/config.toml",
		"common/worktrees/one/afakt/config.worktree.toml",
	} {
		want := index + 1
		write(name, fmt.Sprintf("port=%d", want))

		got, err := layers.LoadFlags(nil, lookup, 8080)
		if err != nil || int(got.Port) != want {
			t.Fatalf("%s: got %v, %v", name, got, err)
		}
	}

	write(".afakt/config.toml", "[server]\napi_address='100.64.0.1'")

	_, loadErr := layers.LoadFlags(nil, lookup, 8080)
	if loadErr == nil {
		t.Fatal("accepted server settings from committed config")
	}

	env[configEnv] = filepath.Join(root, "missing.toml")

	_, err := layers.LoadFlags(nil, lookup, 8080)
	if !errors.Is(err, os.ErrNotExist) || strings.Contains(err.Error(), env[configEnv]) {
		t.Fatalf("missing replacement: %v", err)
	}
}

func TestAssetsSetting(t *testing.T) {
	root := t.TempDir()
	t.Chdir(root)

	err := errors.Join(os.Mkdir(".git", 0o700), os.Mkdir(repositoryConfigDir, 0o700))
	if err != nil {
		t.Fatal(err)
	}

	host, committed := filepath.Join(
		root,
		"host.toml",
	), filepath.Join(
		repositoryConfigDir,
		"config.toml",
	)
	lookup := func(string) (string, bool) { return "", false }

	for _, test := range []struct {
		file, assets string
		relative     bool
		want         string
	}{
		{host, relativeDir, true, relativeDir},
		{host, relativeDir, false, ""},
		{host, root, true, root},
		{host, root, false, root},
		{committed, root, true, ""},
		{committed, root, false, ""},
	} {
		err := os.WriteFile(test.file, []byte("[storage]\nassets='"+test.assets+"'"), 0o600)
		if err != nil {
			t.Fatal(err)
		}

		got, err := loader([]string{host}, nil, test.relative).LoadFlags(nil, lookup, 8080)
		if errors.Is(err, os.ErrInvalid) != (test.want == "") || got.Folders.Assets != test.want {
			t.Errorf("%+v: got %q, %v", test, got.Folders.Assets, err)
		}
	}
}

func TestServerSocket(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "config.toml")
	socket := filepath.VolumeName(path) + string(filepath.Separator) + "s"
	lookup := func(key string) (string, bool) { return path, key == configEnv }

	for file, want := range map[string]string{
		"":                                   defaultSocket,
		"socket=''":                          defaultSocket,
		"socket='" + socket + "'":            socket,
		"unauthenticated_binds=['loopback']": "",
	} {
		written := os.WriteFile(path, []byte("[server]\n"+file), 0o600)
		// The replacement file needs none of the host's files.
		cfg, err := loader(nil, os.ErrPermission, false).LoadFlags(nil, lookup, 8080)

		err = errors.Join(written, err)
		if err != nil || cfg.Server.Socket != want {
			t.Errorf("%q: got %q, %v, want %q", file, cfg.Server.Socket, err, want)
		}
	}
}

func TestServerEnvironment(t *testing.T) {
	t.Parallel()

	const (
		first, second = "10.0.0.1", "10.0.0.2"
		file          = "api_address='10.0.0.1'\nunauthenticated_binds=['10.0.0.1']"
	)

	path := filepath.Join(t.TempDir(), "config.toml")

	for _, test := range []struct {
		name, file, address, binds, wantAPI, wantSocket string
		refused                                         bool
	}{
		{"both replace the file", file, second, second, second, "", false},
		{"empty leaves the file", file, "", "", first, "", false},
		{"address outside the file's list", file, second, "", second, "", true},
		{"address outside the variable's list", file, "", second, first, "", true},
		{"commas separate", file, second, "loopback," + second, second, "", false},
		{"unspecified IPv4", file, anyIP, anyIP, anyIP, "", true},
		{"unspecified IPv6", file, "::", "::", "::", "", true},
		{"public IPv4", file, publicIP, publicIP, publicIP, "", true},
		{"public IPv6", file, publicIPv6, publicIPv6, publicIPv6, "", true},
		{"list without unix", "unauthenticated_binds=['unix']", first, first, first, "", false},
		{"list with unix", file, "", first + ",unix", first, defaultSocket, false},
		{"socket without unix", "socket='/s'", first, first, first, "/s", true},
	} {
		env := map[string]string{
			configEnv:                            path,
			"AFAKT_SERVER_API_ADDRESS":           test.address,
			"AFAKT_SERVER_UNAUTHENTICATED_BINDS": test.binds,
		}
		lookup := func(key string) (string, bool) {
			value, ok := env[key]

			return value, ok
		}
		written := os.WriteFile(path, []byte("[server]\n"+test.file), 0o600)

		cfg, err := loader(nil, nil, false).LoadFlags(nil, lookup, 8080)

		err = errors.Join(written, err)
		if err != nil || cfg.Server.API != test.wantAPI || cfg.Server.Socket != test.wantSocket {
			t.Errorf("%s: got %+v, %v", test.name, cfg.Server, err)
		}

		// The default socket has no volume, which Windows needs.
		if cfg.Server.Socket == defaultSocket {
			cfg.Server.Socket = ""
		}

		err = cfg.Server.Validate()
		if errors.Is(err, config.ErrBind) != test.refused || (err != nil) != test.refused {
			t.Errorf("%s: refused %t, got %v", test.name, test.refused, err)
		}
	}
}

func TestLocal(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "config.toml")
	root := filepath.VolumeName(path) + string(filepath.Separator)

	for _, test := range []struct{ file, override, want string }{
		{"[storage]\nassets='" + root + "file'", "", root + "file"},
		{"broken", "", ""},
		// The environment needs no file, so a broken one can't stop it.
		{"broken", root + "environment", root + "environment"},
	} {
		env := map[string]string{configEnv: path, assetsEnv: test.override}
		lookup := func(name string) (string, bool) { return env[name], env[name] != "" }
		written := os.WriteFile(path, []byte(test.file), 0o600)

		got, err := loader(nil, nil, false).Local(t.Context(), lookup)
		if written != nil || got.Assets != test.want || (err != nil) != (test.want == "") {
			t.Errorf("%+v: got %q, %v, %v", test, got.Assets, err, written)
		}
	}
}

// found stands in for a driver that finds these folders for local workloads.
type found struct {
	resolver

	paths folders.Folders
	err   error
}

func (f found) Local(context.Context, folders.Lookup, folders.Assets) (folders.Folders, error) {
	return f.paths, f.err
}

// Safety: the workloads from the server never share a folder with local ones.
func TestManaged(t *testing.T) {
	t.Parallel()

	data := filepath.Join("data", "afakt")
	lookup := func(string) (string, bool) { return "set", true }

	for _, test := range []struct {
		state, logs, wantState, wantLogs string
		err                              error
	}{
		{filepath.Join(data, "local"), "", filepath.Join(data, "managed"), "", nil},
		{
			filepath.Join(data, "local"), "logs",
			filepath.Join(data, "managed"), filepath.Join("logs", "managed"), nil,
		},
		{"", "", "", "", os.ErrInvalid},
	} {
		var driver found

		driver.paths.State, driver.paths.Logs, driver.err = test.state, test.logs, test.err
		driver.paths.Cache = "cache"

		got, err := config.Loader{Folders: driver}.Managed(t.Context(), lookup)

		want := driver.paths
		want.State, want.Logs = test.wantState, test.wantLogs

		if got != want || !errors.Is(err, test.err) {
			t.Errorf("%+v: got %+v, %v", test, got, err)
		}
	}
}

func TestServerBinds(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	path := filepath.Join(root, "config.toml")
	// Nothing opens the socket. A path in root could be too long for one.
	socket := filepath.VolumeName(root) + string(filepath.Separator) + "api.sock"
	lookup := func(key string) (string, bool) {
		if key == configEnv {
			return path, true
		}

		return "", false
	}
	load := func(body string) config.Server {
		t.Helper()

		err := os.WriteFile(path, []byte(body), 0o600)
		if err != nil {
			t.Fatal(err)
		}

		cfg, err := config.LoadFlags(map[string]string{portKey: "0"}, lookup, 8080, io.Discard)
		if err != nil {
			t.Fatal(err)
		}

		return cfg.Server
	}
	defaults := load("[server]\nsocket='" + socket + "'")

	checkListeners(t, defaults)
	checkWebListen(t, load, defaults)
	checkWebhookListen(t, load, defaults)

	custom := load(`[server]
api_address="fd00::1"
unauthenticated_binds=["loopback","fd00::1","8.8.8.8","::"]
`)

	err := custom.Validate()
	if err != nil {
		t.Fatal(err)
	}

	custom.Socket = socket
	if !errors.Is(custom.Validate(), config.ErrBind) {
		t.Error("accepted unlisted socket")
	}

	custom.Socket = ""
	for _, host := range []string{publicIP, "::", "100.64.1.2"} {
		custom.API = host
		if !errors.Is(custom.Validate(), config.ErrBind) {
			t.Errorf("accepted %s", host)
		}
	}
}

func TestServerLongSocket(t *testing.T) {
	t.Parallel()

	// Windows needs a volume, and 103 bytes fits on all three systems.
	root := filepath.VolumeName(t.TempDir()) + string(filepath.Separator)

	server := config.Server{
		API:                  loopbackIP,
		Socket:               root + strings.Repeat("s", 103-len(root)),
		UnauthenticatedBinds: []string{"loopback", "unix"},
		WebOrigin:            "", WebAddresses: nil, WebPort: 0, WebhookAddress: "", WebhookPort: 0,
	}

	err := server.Validate()
	if err != nil {
		t.Errorf("103 bytes: %v", err)
	}

	server.Socket += "12345"

	err = server.Validate()
	if err == nil || !errors.Is(err, os.ErrInvalid) {
		t.Fatalf("long socket: got %v, want os.ErrInvalid", err)

		return
	}

	// The message quotes the path, which doubles each backslash on Windows.
	named := fmt.Sprintf("%q has %d bytes", server.Socket, len(server.Socket))

	for _, want := range []string{named, "-byte limit", "server.socket"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("long socket error %q missing %q", err, want)
		}
	}
}

func checkWebListen(t *testing.T, load func(string) config.Server, defaults config.Server) {
	t.Helper()

	off := defaults.WebListen() // Without web_origin.
	defaults.WebOrigin = "https://a"
	set := load("[server]\nweb_origin='https://a'\nweb_addresses=['10.1.2.3']\nweb_port=9")

	got := fmt.Sprint(off, defaults.WebListen(), set.WebListen())
	if got != "[] [127.0.0.1:8082 [::1]:8082] [10.1.2.3:9]" {
		t.Error("the web UI listens on", got)
	}
}

// Only webhook_address turns the webhook's listener on, and the server refuses one that
// the list doesn't allow.
func checkWebhookListen(t *testing.T, load func(string) config.Server, defaults config.Server) {
	t.Helper()

	const table = "[server]\nunauthenticated_binds=['loopback']\nwebhook_address="

	off := defaults.WebhookListen()
	set := load(table + "'::1'")
	other := load(table + "'127.0.0.1'\nwebhook_port=9")

	got := fmt.Sprintf("%q %q %q", off, set.WebhookListen(), other.WebhookListen())
	if got != `"" "[::1]:8084" "127.0.0.1:9"` || set.Validate() != nil {
		t.Error("webhooks arrive on", got, set.Validate())
	}

	for _, address := range []string{anyIP, "::", "10.0.0.1", publicIP, "a.example"} {
		refused := load(table + "'" + address + "'").Validate()
		if !errors.Is(refused, config.ErrBind) ||
			!strings.Contains(fmt.Sprint(refused), "server.webhook_address") {
			t.Errorf("webhook_address %q: %v", address, refused)
		}
	}
}

func TestWebSettings(t *testing.T) {
	t.Parallel()

	check := func(origin, want string, addresses ...string) {
		t.Helper()

		server := config.Server{
			API: loopbackIP, Socket: "", UnauthenticatedBinds: []string{"loopback"},
			WebOrigin: origin, WebAddresses: addresses, WebPort: 8082,
			WebhookAddress: "", WebhookPort: 0,
		}

		err := server.Validate()
		if (err == nil) != (want == "") || err != nil && !strings.Contains(err.Error(), want) {
			t.Errorf("%q at %q: got %v, want %q", origin, addresses, err, want)
		}
	}

	good := "http://afakt.localhost:8082 https://a.example http://a:443 http://[::1]:8082"
	for origin := range strings.FieldsSeq(good) {
		check(origin, "", loopbackIP, "::1")
	}

	bad := "ftp://a a.example http:// http://a/ http://u@a http://a?x http://a: " +
		"http://A.example http://a:80 https://a:443 http://a:08 http://a:65536"
	for origin := range strings.FieldsSeq(bad) {
		check(origin, "server.web_origin", loopbackIP)
	}

	for _, address := range []string{anyIP, "::", "10.0.0.1", publicIP, "localhost"} {
		check("https://a", fmt.Sprintf("server.web_addresses %q", address), loopbackIP, address)
	}

	check("https://a", "server.web_addresses is empty")
	check("", "", publicIP) // Without web_origin, nothing listens.
}

// Both programs refuse the same paths, and neither creates anything for a check.
func TestModelSettings(t *testing.T) {
	t.Parallel()

	folder := filepath.Join(t.TempDir(), "run")
	// Windows needs a volume, and 103 bytes fits on all three systems.
	root := filepath.VolumeName(folder) + string(filepath.Separator)
	fits := root + strings.Repeat("s", 103-len(root))

	for path, want := range map[string]string{
		fits:           "",
		"":             "link.sock needs an absolute path for AFAKT_STORAGE_ASSETS",
		fits + "12345": "set AFAKT_STORAGE_ASSETS to a shorter absolute path, or use a shorter HOME",
	} {
		err := config.CheckModelSocket(path)
		if (err == nil) != (want == "") || err != nil &&
			(!errors.Is(err, os.ErrInvalid) || !strings.Contains(err.Error(), want)) {
			t.Errorf("%q: got %v, want %q", path, err, want)
		}
	}

	_ = config.CheckModelSocket(filepath.Join(folder, "s")) // It can also be too long.

	_, err := os.Lstat(folder)
	if !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the check made a folder: %v", err)
	}

	both := []string{"interface:lo", "unix"}

	for _, test := range []struct {
		link  string
		binds []string
		want  bool
	}{
		{fits, both, true},
		{"", both, false},
		{fits, both[:1], false},
		{fits, nil, false},
	} {
		var cfg config.Config

		cfg.Folders.Link, cfg.Server.UnauthenticatedBinds = test.link, test.binds
		if cfg.ModelsEnabled() != test.want {
			t.Errorf("link %q, binds %v: want %t", test.link, test.binds, test.want)
		}
	}
}

func TestWorkerNameConfig(t *testing.T) {
	t.Parallel()

	const (
		nameFlag = "name"
		name     = "alpha"
	)

	lookup := func(k string) (string, bool) {
		v, ok := map[string]string{"AFAKT_NO_USER_CONFIG": "true"}[k]

		return v, ok
	}
	for _, test := range []struct {
		flags map[string]string
		want  string
	}{
		{map[string]string{nameFlag: ""}, "--name must match ^[a-z][a-z0-9-]{0,62}$"},
		{map[string]string{nameFlag: "Alpha"}, "--name must match ^[a-z][a-z0-9-]{0,62}$"},
		{map[string]string{nameFlag: name}, "--name requires --temporal-address and --temporal-namespace"},
		{map[string]string{nameFlag: name, temporalAddr: "127.0.0.1:7233"}, "--name requires --temporal-namespace"},
		{map[string]string{nameFlag: name, "temporal-namespace": "ns"}, "--name requires --temporal-address"},
	} {
		_, err := config.LoadFlags(test.flags, lookup, 8081, io.Discard)
		if err == nil || err.Error() != test.want {
			t.Errorf("LoadFlags(%v): got %v, want %q", test.flags, err, test.want)
		}
	}

	got, err := config.LoadFlags(map[string]string{
		nameFlag: name, temporalAddr: "127.0.0.1:7233", "temporal-namespace": "ns",
	}, lookup, 8081, io.Discard)
	if err != nil || got.WorkerName != name {
		t.Fatalf("valid worker config: %+v, %v", got, err)
	}
}

func checkListeners(t *testing.T, defaults config.Server) {
	t.Helper()

	for _, test := range []struct {
		host    string
		allowed bool
	}{
		{loopbackIP, true},
		{"::1", true},
		{"100.64.0.0", true},
		{"100.127.255.255", true},
		{anyIP, false},
		{"::", false},
		{"::ffff:0.0.0.0", false},
		{"100.63.255.255", false},
		{"100.128.0.0", false},
		{publicIP, false},
		{publicIPv6, false},
		{"192.168.0.1", false},
		{"fd00::1", false},
		{"localhost", false},
	} {
		settings := defaults
		settings.API = test.host

		err := settings.Validate()
		if test.allowed && err != nil || !test.allowed && !errors.Is(err, config.ErrBind) {
			t.Errorf("%s: %v", test.host, err)
		}
	}
}
