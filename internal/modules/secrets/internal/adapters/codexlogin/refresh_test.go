// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package codexlogin_test

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/modules/secrets"
	"go.tbhb.dev/afakt/internal/modules/secrets/internal/adapters/codexlogin"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/programs"
	testkit "go.tbhb.dev/afakt/internal/platform/testutil"
)

const (
	marker, oldAcct = "made-up-7f3a", marker + "-acct"
	newVal, tempVal = "new", "temp"
	limit, oldUnix  = 32 << 10, int64(1893456000)
	wantCfg         = "cli_auth_credentials_store = \"file\"\ncheck_for_update_on_startup = false\n"
)

func authJSON(tag, acct string, exp int64, size int) string {
	claims := base64.RawURLEncoding.EncodeToString(fmt.Appendf(nil, `{"exp":%d}`, exp))
	base := fmt.Sprintf(`{"auth_mode":"chatgpt","tokens":{"access_token":"e30.%s.%s",`+
		`"account_id":%q,"refresh_token":"%s-r","id_token":"%s-i"},"pad":"`,
		claims, tag, acct, marker, marker)

	return base + strings.Repeat("x", max(0, size-len(base)-2)) + `"}`
}

// Every run takes each kind of file that the stand-in for Codex can leave behind, and
// draws only the rest.
func TestRefresh(t *testing.T) {
	t.Parallel()

	prov, old := fakeProvider(t), authJSON("old", oldAcct, oldUnix, 0)

	for kind := range strings.FieldsSeq("new keep remove cut bytes temp both link temp-link pipe") {
		t.Run(kind, func(t *testing.T) {
			t.Parallel()

			if kind == "pipe" && !unixPaths() {
				t.Skip("Windows keeps no named pipe in a folder")
			}

			root, runs := t.TempDir(), 0

			rapid.Check(t, func(gen *rapid.T) {
				runs++
				checkRefresh(gen, prov, filepath.Join(root, strconv.Itoa(runs)), old, kind)
			})
		})
	}
}

// checkRefresh draws a case of kind, and renews old in the new folder home.
func checkRefresh(gen *rapid.T, prov *codexlogin.Provider, home, old, kind string) {
	acct := rapid.SampledFrom([]string{oldAcct, marker + "-o"}).Draw(gen, "a")
	delta := rapid.SampledFrom([]int64{-3600, 0, 3600}).Draw(gen, "d")
	size := rapid.SampledFrom([]int{0, limit, limit + 1}).Draw(gen, "s")
	st := strconv.Itoa(rapid.SampledFrom([]int{0, 1, 137}).Draw(gen, "e"))
	spent := rapid.Bool().Draw(gen, "a new refresh token")
	mustWrite(gen, home, "status", st)

	content := authJSON(newVal, acct, oldUnix+delta, size)
	if spent {
		content = strings.Replace(content, marker+"-r", marker+"-2", 1) // As long as before.
	}

	taken := acct == oldAcct && delta > 0 && size <= limit
	want, exp := stage(gen, home, kind, content, taken, delta)
	res, err := prov.Refresh(gen.Context(), home, secrets.TextData("auth", old))
	code := failureOf(kind, size > limit || spent)

	if !okResult(want, code, exp, res, err) ||
		strings.Contains(fmt.Sprintf("%v %+v %#v", err, res, res), marker) ||
		read(home, "seen-auth") != old || read(home, "seen-config") != wantCfg ||
		read(home, "args") != "mcp\nlist\n--json\n" {
		gen.Fatalf("kind=%s err=%v exp=%s", kind, err, res.AccessExpires)
	}
}

// Each limit on a new sign-in is tried on both of its sides in every run, whatever
// TestRefresh draws.
func TestRefreshLimits(t *testing.T) {
	t.Parallel()

	prov, old := fakeProvider(t), authJSON("old", oldAcct, oldUnix, 0)
	later := oldUnix + 1

	for name, test := range map[string]struct {
		content string
		code    secrets.Code // Empty for a sign-in that's taken.
	}{
		"just later and as large as allowed": {authJSON(newVal, oldAcct, later, limit), ""},
		"one byte too large": {
			authJSON(newVal, oldAcct, later, limit+1), secrets.SignInUnusable,
		},
		// A JSON reader would take it, and data could keep it only if something repaired it.
		"not UTF-8": {
			strings.Replace(authJSON(newVal, oldAcct, later, 0), marker+"-r", marker+"-\xff", 1),
			secrets.SignInUnusable,
		},
		"the same end":    {authJSON(newVal, oldAcct, oldUnix, 0), secrets.ToolFailed},
		"another account": {authJSON(newVal, marker+"-o", later, 0), secrets.ToolFailed},
	} {
		home := t.TempDir()
		mustWrite(t, home, "after", test.content)

		want, exp := "", time.Time{}
		if test.code == "" {
			want, exp = test.content, time.Unix(later, 0).UTC()
		}

		res, err := prov.Refresh(t.Context(), home, secrets.TextData("auth", old))
		if !okResult(want, test.code, exp, res, err) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// failureOf is the code of a Refresh that takes nothing. A sign-in that Codex wrote is its
// own failure if it's too large, or has another refresh token, which means that Codex has
// spent the saved one.
func failureOf(kind string, spent bool) secrets.Code {
	if spent && (kind == newVal || kind == tempVal) {
		return secrets.SignInUnusable
	}

	return secrets.ToolFailed
}

func stage(
	gen *rapid.T, home, kind, content string, taken bool, delta int64,
) (string, time.Time) {
	switch kind {
	case newVal, tempVal:
		mustWrite(gen, home, map[string]string{newVal: "after", tempVal: tempVal}[kind], content)

		if taken {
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
	case "remove", "pipe":
		mustWrite(gen, home, kind, "1")
	}

	return "", time.Time{}
}

func TestRefreshEnds(t *testing.T) {
	t.Parallel()

	home, old := t.TempDir(), authJSON("old", oldAcct, oldUnix, 0)
	fresh := authJSON(newVal, oldAcct, oldUnix+3600, 0)

	mustWrite(t, home, "sleep", "1")
	mustWrite(t, home, "after", fresh)

	// A new program can be slow to start for the first time, as on Windows.
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()

	res, err := fakeProvider(t).Refresh(ctx, home, secrets.TextData("auth", old))
	if ctx.Err() != nil || read(home, "args") == "" ||
		!okResult(fresh, "", time.Unix(oldUnix+3600, 0).UTC(), res, err) {
		t.Fatalf("err=%v ctx=%v", err, ctx.Err())
	}
}

// Codex doesn't run for either: its arguments would be in the home.
func TestRefreshRefuses(t *testing.T) {
	t.Parallel()

	for saved, want := range map[string]secrets.Code{
		marker:                               secrets.ValueInvalid,
		authJSON("old", oldAcct, oldUnix, 0): secrets.ToolFailed, // The home has a sign-in already.
	} {
		home := t.TempDir()
		mustWrite(t, home, ".codex/auth.json", marker)

		_, err := fakeProvider(t).Refresh(t.Context(), home, secrets.TextData("auth", saved))

		failed, ok := errors.AsType[*secrets.Error](err)
		if !ok || failed.Code != want || strings.Contains(err.Error(), marker) ||
			read(home, "args") != "" || read(home, ".codex/auth.json") != marker {
			t.Errorf("want %s, got %v", want, err)
		}
	}
}

func fakeProvider(t *testing.T) *codexlogin.Provider {
	t.Helper()

	file := programs.New().Executable(standIn)
	dir, target := t.TempDir(), filepath.Join(t.TempDir(), file)
	testkit.CopyTestProgram(t, target)

	err := os.Symlink(target, filepath.Join(dir, file))
	if err != nil {
		t.Fatal(err)
	}

	vendor := codexlogin.Codex("")
	vendor.Folders = []string{dir}

	return codexlogin.New(vendor)
}

func okResult(
	want string, code secrets.Code, wantExp time.Time, res secrets.Result, err error,
) bool {
	if want == "" {
		failed, ok := errors.AsType[*secrets.Error](err)

		return ok && failed.Code == code &&
			!strings.Contains(err.Error(), marker) &&
			res.Data.Text("auth") == "" && res.AccessExpires.IsZero()
	}

	return err == nil && res.Data.Text("auth") == want &&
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
	root, err := os.OpenRoot(home)
	if err != nil {
		return ""
	}
	defer func() { _ = root.Close() }()

	data, _ := root.ReadFile(name)

	return string(data)
}
