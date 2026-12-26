// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package codexlogin_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/adapter/outbound/secretprovider/codexlogin"
	"go.tbhb.dev/afakt/internal/domain/port"
)

const (
	marker, oldAcct = "made-up-7f3a", marker + "-acct"
	newVal, tempVal = "new", "temp"
	limit, oldUnix  = 32 << 10, int64(1893456000)
	wantCfg         = "cli_auth_credentials_store = \"file\"\ncheck_for_update_on_startup = false\n" +
		"chatgpt_base_url = \"https://chatgpt.invalid/backend-api\"\n" +
		"openai_base_url = \"https://chatgpt.invalid/v1\"\n\n[analytics]\nenabled = false\n\n" +
		"[features]\napps = false\nplugins = false\nhooks = false\n" +
		"daemon_updates = false\nstatsig_gates = false\n"
)

func authJSON(tag, acct string, exp int64, size int) string {
	claims := base64.RawURLEncoding.EncodeToString(fmt.Appendf(nil, `{"exp":%d}`, exp))
	base := fmt.Sprintf(`{"auth_mode":"chatgpt","tokens":{"access_token":"e30.%s.%s",`+
		`"account_id":%q,"refresh_token":"%s-r","id_token":"%s-i"},"pad":"`,
		claims, tag, acct, marker, marker)

	return base + strings.Repeat("x", max(0, size-len(base)-2)) + `"}`
}

//nolint:paralleltest // Captures slog default logger.
func TestRefresh(t *testing.T) {
	var logs bytes.Buffer

	prev := slog.Default()

	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })

	prov, root, old, runs := fakeProvider(t), t.TempDir(), authJSON("old", oldAcct, oldUnix, 0), 0
	kinds := strings.Fields("new keep remove cut bytes temp both link temp-link")
	accts, deltas := []string{oldAcct, marker + "-o"}, []int64{-3600, 0, 3600}
	sizes := []int{0, limit, limit + 1}

	rapid.Check(t, func(gen *rapid.T) {
		runs++
		home := filepath.Join(root, strconv.Itoa(runs))
		kind := rapid.SampledFrom(kinds).Draw(gen, "k")
		acct := rapid.SampledFrom(accts).Draw(gen, "a")
		delta := rapid.SampledFrom(deltas).Draw(gen, "d")
		size := rapid.SampledFrom(sizes).Draw(gen, "s")
		st := strconv.Itoa(rapid.SampledFrom([]int{0, 1, 137}).Draw(gen, "e"))
		mustWrite(gen, home, "status", st)
		want, exp := stage(gen, home, kind, acct, delta, size)
		res, err := prov.Refresh(gen.Context(), home, port.NewSecretValue([]byte(old)))

		if !okResult(want, exp, res, err) ||
			strings.Contains(fmt.Sprintf("%v %+v %#v %s", err, res, res, &logs), marker) ||
			read(home, "seen-auth") != old || read(home, "seen-config") != wantCfg ||
			read(home, "args") != "mcp\nlist\n--json\n" {
			gen.Fatalf("kind=%s err=%v exp=%s", kind, err, res.AccessExpires)
		}
	})
}

func stage(gen *rapid.T, home, kind, acct string, delta int64, size int) (string, time.Time) {
	content := authJSON(newVal, acct, oldUnix+delta, size)

	switch kind {
	case newVal, tempVal:
		mustWrite(gen, home, map[string]string{newVal: "after", tempVal: tempVal}[kind], content)

		if acct == oldAcct && delta > 0 && size <= limit {
			return content, time.Unix(oldUnix+delta, 0).UTC()
		}
	case "both":
		newer := authJSON("n2", oldAcct, oldUnix+7200, 0)

		mustWrite(gen, home, "after", content)
		mustWrite(gen, home, tempVal, newer)

		return newer, time.Unix(oldUnix+7200, 0).UTC()
	case "cut":
		mustWrite(gen, home, "after", content[:len(content)/2])
	case "bytes":
		mustWrite(gen, home, "after", string(rapid.SliceOf(rapid.Byte()).Draw(gen, "b")))
	case "link", "temp-link":
		mustWrite(gen, home, "target", authJSON(newVal, oldAcct, oldUnix+3600, 0))
		mustWrite(gen, home, kind, "1")
	case "remove":
		mustWrite(gen, home, "remove", "1")
	}

	return "", time.Time{}
}

func TestRefreshEnds(t *testing.T) {
	t.Parallel()

	home, old := t.TempDir(), authJSON("old", oldAcct, oldUnix, 0)
	fresh := authJSON(newVal, oldAcct, oldUnix+3600, 0)

	mustWrite(t, home, "sleep", "1")
	mustWrite(t, home, "after", fresh)

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()

	res, err := fakeProvider(t).Refresh(ctx, home, port.NewSecretValue([]byte(old)))
	if ctx.Err() != nil || read(home, "args") == "" ||
		!okResult(fresh, time.Unix(oldUnix+3600, 0).UTC(), res, err) {
		t.Fatalf("err=%v ctx=%v", err, ctx.Err())
	}
}

func fakeProvider(t *testing.T) *codexlogin.Provider {
	t.Helper()

	path := filepath.Join(t.TempDir(), "codex")

	script, err := os.ReadFile("testdata/codex.sh")
	if err != nil {
		t.Fatal(err)
	}

	err = os.WriteFile(path, script, 0o700) //nolint:gosec // Test tool.
	if err != nil {
		t.Fatal(err)
	}

	vendor := codexlogin.Codex("")
	vendor.Folders, vendor.Requirement = []string{filepath.Dir(path)}, ""

	return codexlogin.New(vendor)
}

func okResult(want string, wantExp time.Time, res port.SecretResult, err error) bool {
	if want == "" {
		failed, ok := errors.AsType[*port.SecretError](err)

		return ok && failed.Code == port.SecretToolFailed &&
			!strings.Contains(err.Error(), marker) &&
			string(res.Value.Reveal()) == "" && res.AccessExpires.IsZero()
	}

	return err == nil && string(res.Value.Reveal()) == want &&
		res.AccessExpires.Equal(wantExp) && res.Expires.IsZero()
}

func mustWrite(out interface{ Fatalf(f string, a ...any) }, home, name, val string) {
	dst := filepath.Join(home, name)

	err := errors.Join(os.MkdirAll(filepath.Dir(dst), 0o700), os.WriteFile(dst, []byte(val), 0o600))
	if err != nil {
		out.Fatalf("write %s: %v", name, err)
	}
}

func read(home, name string) string {
	data, _ := os.ReadFile(filepath.Join(home, name)) //nolint:gosec // Test folder.

	return string(data)
}
