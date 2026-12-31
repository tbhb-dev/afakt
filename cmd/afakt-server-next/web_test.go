// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"maps"
	"net"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/github"
	"go.tbhb.dev/afakt/internal/modules/web"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/shortfolder/shortfoldertest"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/webapp/webapptest"
	"go.tbhb.dev/afakt/internal/platform/testutil"
)

const (
	configEnv = "AFAKT_NEXT_CONFIG"
	// What a browser would open. The listeners of these tests are on free ports, so each
	// request names this host itself.
	testOrigin     = "http://afakt.localhost:8093"
	webListening   = "listening for the web UI"
	testWebAddress = "--web-address=127.0.0.1"
	loopbackV4     = "127.0.0.1"
	loopbackV6     = "::1"
)

func defaultWebConfig() web.Config {
	return web.Config{Origin: "", Addresses: []string{loopbackV4, loopbackV6}, Port: 8093}
}

func writeConfig(t *testing.T, data string) string {
	t.Helper()

	file := filepath.Join(t.TempDir(), "config.toml")

	err := os.WriteFile(file, []byte(data), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	return file
}

func TestWebSettingsLayers(t *testing.T) {
	t.Parallel()

	file := writeConfig(t, `
[web]
origin = 'https://file.example'
addresses = ['::1']
port = 9001
[worker]
of_another_program = true
`)
	env := map[string]string{
		configEnv:       file,
		webOriginEnv:    "https://env.example",
		webAddressesEnv: "127.0.0.2,127.0.0.3",
		webPortEnv:      "9002",
	}
	flags := []string{
		testDataDirFlag(), "--web-origin=https://flag.example", testWebAddress,
		"--web-address=::1", "--web-port=9003",
	}
	empty := map[string]string{configEnv: file, webOriginEnv: "", webPortEnv: ""}
	fromFile := web.Config{
		Origin: "https://file.example", Addresses: []string{loopbackV6}, Port: 9001,
	}

	for _, test := range []struct {
		name string
		args []string
		env  map[string]string
		want web.Config
	}{
		{"defaults", []string{testDataDirFlag()}, nil, defaultWebConfig()},
		{"the file", []string{testDataDirFlag()}, map[string]string{configEnv: file}, fromFile},
		{"empty variables", []string{testDataDirFlag()}, empty, fromFile},
		{"the environment", []string{testDataDirFlag()}, env, web.Config{
			Origin: "https://env.example", Addresses: []string{"127.0.0.2", "127.0.0.3"},
			Port: 9002,
		}},
		{"the flags", flags, env, web.Config{
			Origin: "https://flag.example", Addresses: []string{loopbackV4, loopbackV6}, Port: 9003,
		}},
		{
			"a flag takes the web UI away",
			[]string{testDataDirFlag(), "--web-origin="},
			map[string]string{configEnv: file},
			web.Config{Origin: "", Addresses: []string{loopbackV6}, Port: 9001},
		},
	} {
		cfg, err := loadWithEnv(test.args, test.env)
		if err != nil || !reflect.DeepEqual(cfg.web, test.want) {
			t.Errorf("%s: %+v, %v, want %+v", test.name, cfg.web, err, test.want)
		}
	}
}

func TestWebSettingsRefuses(t *testing.T) {
	t.Parallel()

	inFile := func(data string) map[string]string {
		return map[string]string{configEnv: writeConfig(t, data)}
	}
	variable := func(name, value string) map[string]string {
		return map[string]string{name: value}
	}
	missing := map[string]string{configEnv: filepath.Join(t.TempDir(), "missing")}

	const badValue = "invalid configuration value"

	for _, test := range []struct {
		flag string
		env  map[string]string
		want string
	}{
		{"", missing, configEnv},
		{"", inFile("[server]\nport = 1"), `unknown key "server.port"`},
		{"", inFile("port = 1"), `unknown key "port"`},
		{"", inFile("[web]\nweb_port = 1"), `unknown key "web.web_port"`},
		{"", inFile("[web]\nport = 'x'"), badValue},
		{"", inFile("[web]\nport = 65536"), badValue},
		{"", inFile("[web]\naddresses = '::1'"), badValue},
		{"", inFile("[web]\naddresses = ['localhost']"), `web.addresses "localhost"`},
		{"", inFile("[web]\norigin = 'example'"), `web.origin "example"`},
		{"", inFile("[web]\norigin = 'https://a'\naddresses = []"), "web.addresses is empty"},
		{"", variable(webOriginEnv, "https://a/"), `web.origin "https://a/"`},
		{"", variable(webAddressesEnv, "::1, ::1"), `web.addresses " ::1"`},
		{"", variable(webPortEnv, "65536"), webPortEnv},
		{"--web-origin=a", nil, `web.origin "a"`},
		{"--web-address=::1,::1", nil, `web.addresses "::1,::1"`},
		{"--web-port=65536", nil, "--web-port"},
		// A higher layer doesn't hide a value of a wrong form.
		{testWebAddress, variable(webAddressesEnv, "localhost"), `"localhost"`},
		{testWebAddress, inFile("[web]\naddresses = ['localhost']"), `"localhost"`},
		{"--web-port=1", variable(webPortEnv, "x"), webPortEnv},
		{"--web-origin=https://a", variable(webOriginEnv, "a"), `web.origin "a"`},
	} {
		args := []string{testDataDirFlag()}
		if test.flag != "" {
			args = append(args, test.flag)
		}

		_, err := loadWithEnv(args, test.env)
		if err == nil || !strings.Contains(err.Error(), test.want) {
			t.Errorf("%q with %v: got %v, want %q", test.flag, test.env, err, test.want)
		}
	}
}

// A single configuration file can set both [github] and [web] alongside [worker], while
// an unknown table still stops the start.
func TestConfigFileWithGitHubAndWeb(t *testing.T) {
	t.Parallel()

	both := writeConfig(t, `
[github]
webhook_address = '127.0.0.1'
webhook_port = 9004
[web]
origin = 'https://file.example'
addresses = ['::1']
port = 9001
[worker]
of_another_program = true
`)

	cfg, err := loadWithEnv([]string{testDataDirFlag()}, map[string]string{configEnv: both})
	if err != nil {
		t.Fatalf("load config with [github] and [web]: %v", err)
	}

	wantGitHub := github.Config{
		WebhookAddress: loopbackV4, WebhookPort: 9004, WebhookSecretFile: "",
	}
	wantWeb := web.Config{
		Origin: "https://file.example", Addresses: []string{loopbackV6}, Port: 9001,
	}

	if cfg.github != wantGitHub || !reflect.DeepEqual(cfg.web, wantWeb) {
		t.Errorf("got github=%+v web=%+v, want github=%+v web=%+v",
			cfg.github, cfg.web, wantGitHub, wantWeb)
	}

	withUnknown := writeConfig(t, `
[github]
webhook_address = '127.0.0.1'
[web]
origin = 'https://file.example'
[unknown]
key = 1
`)

	_, err = loadWithEnv([]string{testDataDirFlag()}, map[string]string{configEnv: withUnknown})
	if err == nil || !strings.Contains(err.Error(), `unknown key "unknown"`) {
		t.Errorf("unknown table alongside [github] and [web]: got %v, want unknown key", err)
	}
}

// M38 of RFC 0018: the full name of a module's key starts with the module's name. A
// key of the program, such as server.worker_api_port, stays in the program's table.
func TestModuleKeysStartWithTheModulesName(t *testing.T) {
	t.Parallel()

	for table := range reflect.TypeFor[configFile]().Fields() {
		if table.Type == reflect.TypeFor[serverSettings]() && table.Tag.Get("toml") == "server" {
			continue
		}

		if module := path.Base(table.Type.PkgPath()); table.Tag.Get("toml") != module {
			t.Errorf("the table of the module %s is %q", module, table.Tag.Get("toml"))
		}
	}
}

// webLogAddress returns the address in a line of the log that says that the web UI
// listens, or "".
func webLogAddress(line []byte) string {
	var entry struct {
		Listener string `json:"listener"`
		Msg      string `json:"msg"`
		Address  string `json:"address"`
	}

	err := json.Unmarshal(line, &entry)
	if err != nil || entry.Listener != "web" || entry.Msg != webListening {
		return ""
	}

	return entry.Address
}

// startWebServer runs the server with a web UI on a free port, and returns where that
// listens.
func startWebServer(
	ctx context.Context, t *testing.T, dataDir string,
) (string, <-chan int) {
	t.Helper()

	reader, writer := io.Pipe()
	done := make(chan int, 1)

	go func() {
		defer func() { _ = writer.Close() }()

		args := []string{
			"--data-dir=" + dataDir, testHealthFlag, "--web-origin=" + testOrigin,
			testWebAddress, "--web-port=0",
		}
		done <- run(ctx, newTestProcess(args, io.Discard, writer, "v1.2.3"), defaultModules())
	}()

	scanner := bufio.NewScanner(reader)
	for scanner.Scan() {
		if address := webLogAddress(scanner.Bytes()); address != "" {
			go func() { _, _ = io.Copy(io.Discard, reader) }()

			return address, done
		}
	}

	t.Fatalf("the web UI didn't start: %v", scanner.Err())

	return "", done
}

// webAnswer is what the web listener sent back.
type webAnswer struct {
	status int
	header http.Header
	body   string
}

// browse sends a request as the web UI's own page would.
func browse(t *testing.T, method, address, target string) webAnswer {
	t.Helper()

	var none webAnswer

	req, err := http.NewRequestWithContext(t.Context(), method, "http://"+address+target, nil)
	if err != nil || req == nil {
		t.Fatal(err)

		return none
	}

	req.Host = strings.TrimPrefix(testOrigin, "http://")
	req.Header.Set("Sec-Fetch-Site", "same-origin")

	resp, err := tcpClient().Do(req)
	if err != nil || resp == nil {
		t.Fatalf("%s %s: %v", method, target, err)

		return none
	}
	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}

	return webAnswer{status: resp.StatusCode, header: resp.Header, body: string(body)}
}

func TestWebListenerAnswersHealthAndVersionOnly(t *testing.T) {
	t.Setenv("TMPDIR", "/tmp") // Unix sockets need a short path even under Bazel.

	dir := shortfoldertest.Data(t)

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	address, done := startWebServer(ctx, t, dir)

	checkWebAnswer(t, address, "/api/v1/system/health", `{"status":"Ok"}`)
	checkWebAnswer(t, address, "/api/v1/system/version", `{"version":"v1.2.3"}`)
	checkOtherRoutes(t, address, filepath.Join(dir, apiSocketFile))

	cancel()

	if code := <-done; code != 0 {
		t.Fatalf("server exit = %d", code)
	}
}

// checkWebAnswer checks the whole of an answer, so that no handler has loosened a header
// that the listener sets, or added one such as Access-Control-Allow-Origin.
func checkWebAnswer(t *testing.T, address, target, want string) {
	t.Helper()

	got := browse(t, http.MethodGet, address, target)
	if got.status != http.StatusOK || strings.TrimSpace(got.body) != want {
		t.Errorf("GET %s = %d %q, want %s", target, got.status, got.body, want)
	}

	header := got.header.Clone()
	header.Del("Date")
	header.Del("Content-Length")

	wantHeader := http.Header{
		"Cache-Control": {"no-store"},
		"Content-Security-Policy": {
			"default-src 'self'; object-src 'none'; base-uri 'none'; " +
				"frame-ancestors 'none'; form-action 'self'",
		},
		"Content-Type":                 {"application/json"},
		"Cross-Origin-Opener-Policy":   {"same-origin"},
		"Cross-Origin-Resource-Policy": {"same-origin"},
		"Referrer-Policy":              {"no-referrer"},
		"X-Content-Type-Options":       {"nosniff"},
	}
	if !maps.EqualFunc(header, wantHeader, slices.Equal) {
		t.Errorf("GET %s has the headers %v, want %v", target, header, wantHeader)
	}
}

// checkOtherRoutes asks for every other route of the API on the web listener. The socket
// shows that each of them is one.
func checkOtherRoutes(t *testing.T, address, apiSocket string) {
	t.Helper()

	const (
		list     = "/api/v1/secrets"
		profiles = "/api/v1/models/llm-profiles"
	)

	client := unixClient(apiSocket)
	t.Cleanup(client.CloseIdleConnections)

	for _, route := range []struct{ method, path string }{
		{http.MethodGet, "/api/v1/system/status"},
		{http.MethodGet, "/api/v1/workflows"},
		{http.MethodGet, list},
		{http.MethodPost, list},
		{http.MethodGet, list + "/x"},
		{http.MethodGet, profiles},
		{http.MethodPost, profiles},
		{http.MethodGet, profiles + "/x"},
		{http.MethodPatch, profiles + "/x"},
		{http.MethodDelete, profiles + "/x"},
	} {
		_, body := doRequest(t, client, route.method, testAPI+route.path)
		if strings.Contains(body, "no such route") ||
			strings.Contains(body, "this path takes another method") {
			t.Errorf("%s %s isn't a route of the API: %q", route.method, route.path, body)
		}

		got := browse(t, route.method, address, route.path)
		if got.status != http.StatusNotFound || got.body != "404 page not found\n" {
			t.Errorf("web %s %s = %d %q, want 404", route.method, route.path,
				got.status, got.body)
		}
	}
}

func TestNoWebListenerWithoutOrigin(t *testing.T) {
	t.Setenv("TMPDIR", "/tmp")

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	args := []string{"--data-dir=" + shortfoldertest.Data(t), testHealthFlag}
	logs, done := startServerWithLogs(ctx, t, args, defaultModules())

	cancel()

	if code := <-done; code != 0 {
		t.Fatalf("server exit = %d", code)
	}

	if text := logs(); strings.Contains(text, webListening) {
		t.Errorf("without an origin, the web UI listens: %s", text)
	}
}

func TestNoStartWithoutTheWebListener(t *testing.T) {
	t.Setenv("TMPDIR", "/tmp")

	var config net.ListenConfig

	taken, err := config.Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil || taken == nil {
		t.Fatal(err)

		return
	}

	t.Cleanup(func() { _ = taken.Close() })

	address := taken.Addr().String()

	_, port, err := net.SplitHostPort(address)
	if err != nil {
		t.Fatal(err)
	}

	dir := shortfoldertest.Data(t)
	args := []string{"--data-dir=" + dir, testHealthFlag, "--web-origin=" + testOrigin}

	for _, test := range []struct {
		args []string
		want []string
	}{
		{
			[]string{testWebAddress, "--web-port=" + port},
			[]string{"start web listener", address},
		},
		{[]string{"--web-address=0.0.0.0"}, []string{"unauthenticated-bind", "0.0.0.0"}},
	} {
		var stderr bytes.Buffer

		proc := newTestProcess(append(args, test.args...), io.Discard, &stderr, "test")

		status := run(t.Context(), proc, defaultModules())
		for _, want := range test.want {
			if status == 0 || !strings.Contains(stderr.String(), want) {
				t.Errorf("%v: status = %d, stderr = %q, want %q", test.args, status,
					stderr.String(), want)
			}
		}
	}

	// What had opened is closed, so another server can use the folder and its sockets.
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	_, done := startWebServer(ctx, t, dir)

	cancel()

	if code := <-done; code != 0 {
		t.Fatalf("server exit = %d", code)
	}
}

// The built program serves the web app with the origin from the file that
// AFAKT_NEXT_CONFIG names.
func TestProgramServesTheWebApp(t *testing.T) {
	t.Setenv("TMPDIR", "/tmp") // Unix sockets need a short path even under Bazel.

	binary := testutil.Binary(t, os.Getenv("AFAKT_SERVER_NEXT_TEST_BIN"))

	dir := shortfoldertest.Data(t)
	config := writeConfig(t,
		"[web]\norigin = '"+testOrigin+"'\naddresses = ['127.0.0.1']\nport = 0\n")
	stop := startProcess(t, dir, binary, "web.log", config)
	address := awaitWebLog(t, filepath.Join(dir, "web.log"))

	page := browse(t, http.MethodGet, address, "/")

	// Only the built app has a script. The page of a build without it has none.
	script := regexp.MustCompile(`src="(/assets/[^"]+\.js)"`).FindStringSubmatch(page.body)
	if page.status != http.StatusOK || webapptest.Built && len(script) == 0 {
		t.Fatalf("GET / = %d %q, want the web app", page.status, page.body)
	}

	if len(script) > 0 {
		if got := browse(t, http.MethodGet, address, script[1]); got.status != http.StatusOK {
			t.Errorf("GET %s = %d", script[1], got.status)
		}
	}

	version := browse(t, http.MethodGet, address, "/api/v1/system/version")
	if version.status != http.StatusOK || !strings.Contains(version.body, `"version":`) {
		t.Errorf("GET /api/v1/system/version = %d %q", version.status, version.body)
	}

	stop()
}

// awaitWebLog waits until the log file has where the web UI listens.
func awaitWebLog(t *testing.T, logFile string) string {
	t.Helper()

	ticker := time.NewTicker(25 * time.Millisecond)
	defer ticker.Stop()

	limit := time.After(processLimit)

	for {
		data, err := os.ReadFile(filepath.Clean(logFile))
		if err != nil {
			t.Fatal(err)
		}

		for line := range bytes.Lines(data) {
			if address := webLogAddress(line); address != "" {
				return address
			}
		}

		select {
		case <-ticker.C:
		case <-limit:
			t.Fatalf("the web UI didn't start: %s", data)
		}
	}
}
