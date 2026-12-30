#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

# Runs the pinned golangci-lint with this repository's .golangci.yml on a small
# module of its own, and compares every finding with the ones expected here.

set -euo pipefail

golangci_lint="$PWD/$1"
config="$PWD/.golangci.yml"

# golangci-lint resolves symlinks in the config's path but not in source paths,
# and the exclusions match the paths relative to the config.
tmp=$(cd "$TEST_TMPDIR" && pwd -P)
module="$tmp/module"
mkdir -p "$module" "$tmp/home" "$tmp/tmp"
cp -L "$config" "$module/.golangci.yml"

# file PATH: writes a Go file from stdin, in a package named after its folder.
file() {
  local dir=${1%/*}
  mkdir -p "$module/$dir"
  {
    printf 'package %s\n\n' "${dir##*/}"
    cat
  } >"$module/$1"
}

# client DIR: writes a Go file whose line 5 names http.Client.
client() {
  file "$1/client.go" <<<$'import "net/http"\n\nvar Client http.Client'
}

# local_time PATH: writes a Go file whose line 5 uses time.Local.
local_time() {
  file "$1" <<<$'import "time"\n\nvar Zone = time.Local'
}

# imports PATH IMPORT...: writes a Go file that imports each one, from line 4 on.
imports() {
  local path=$1
  shift
  {
    echo 'import ('
    printf '  _ "%s"\n' "$@"
    echo ')'
  } | file "$path"
}

retry='oras.land/oras-go/v2/registry/remote/retry'
registryhttp=internal/adapter/outbound/registryhttp
vmimagetest=internal/adapter/outbound/vmimage/vmimagetest
secretstoretest=adapter/outbound/secretstore/secretstoretest

# A stand-in for the registry library, so that the test needs no network.
cat >"$module/go.mod" <<'MOD'
module go.tbhb.dev/afakt

go 1.27

require (
  golang.org/x/sys v0.0.0
  golang.org/x/term v0.0.0
  oras.land/oras-go/v2 v2.0.0
)

replace (
  golang.org/x/sys => ./sys
  golang.org/x/term => ./term
  oras.land/oras-go/v2 => ./oras
)
MOD
file oras/registry/remote/remote.go </dev/null
file oras/registry/remote/retry/retry.go </dev/null
printf 'module oras.land/oras-go/v2\n\ngo 1.27\n' >"$module/oras/go.mod"
file sys/windows/windows.go <<<'func GetStdHandle() {}'
printf 'module golang.org/x/sys\n\ngo 1.27\n' >"$module/sys/go.mod"
file term/term.go <<<'func IsTerminal(int) bool { return false }'
printf 'module golang.org/x/term\n\ngo 1.27\n' >"$module/term/go.mod"

# Refused in a module's command and in a new program, which ask internal/platform.
module_command=internal/modules/m/internal/cli/afakt/show/show.go
imports $module_command golang.org/x/term
imports cmd/p-next/q/q.go golang.org/x/term

# Refused.
file "$registryhttp/retry.go" <<<"import _ \"$retry\""
file "$registryhttp/retry_test.go" <<<"import _ \"$retry\""
client internal/support/vmimagetest
client "$vmimagetest/other"
client "internal/other/$vmimagetest"
local_time internal/app/update/other.go
local_time internal/other/local.go
local_time internal/other/internal/app/update/update.go
for name in a a_unix export_unix internal_a internal_unix noninternal_unix; do
  file "internal/other/names/${name}_test.go" </dev/null
done

# Refused in one layer, whatever name the file gives the import.
file internal/domain/workload/bans.go <<'GO'
import (
  a "context"
  b "crypto/rand"
  c "database/sql"
  d "flag"
  e "net"
  f "net/http"
  g "os"
  h "os/exec"
)

var _ = []any{a.Cause, b.Text, c.Open, d.Parse, e.ParseIP, f.StatusText, g.Getpid, h.Command}
GO
imports internal/domain/typeid/id.go crypto/rand
afakt=go.tbhb.dev/afakt/internal
app_bans=(adapter/outbound/other driver/files config cmd/af/af bootstrap/server)
for ban in "${app_bans[@]}"; do
  file "internal/$ban/doc.go" </dev/null
done
imports internal/app/workload/bans.go "${app_bans[@]/#/$afakt/}"
file internal/domain/workload/calls.go <<'GO'
import (
  text "fmt"
  clock "time"
)

func calls() {
  now := clock.Now()
  text.Println(now)
}
GO
file internal/cmd/af/kb/calls.go <<'GO'
import process "os"

var (
  _ = process.Args
  _ = process.Stdin
  _ = process.Getenv
  _ = process.LookupEnv
)
GO
# A command writes to the factory's streams and returns its errors.
file internal/cmd/af/kb/print.go <<'GO'
import (
  . "fmt"
  text "fmt"
  logger "log/slog"
  process "os"
  sys "syscall"
)

func show() {
  Println()
  text.Print()
  text.Printf("")
  text.Println()
  print()
  println()
  text.Fprintln(process.Stderr)
  text.Fprintln(process.Stdout)
  _ = process.NewFile
  process.Exit(1)
  logger.Info("")
  logger.ErrorContext(nil, "")
  _ = logger.Default
  sys.Exit(1)
  _, _ = sys.Write(2, nil)
  _ = sys.Stderr
}
GO
file internal/cmd/af/kb/handle.go <<<$'import "golang.org/x/sys/windows"\n\nvar _ = windows.GetStdHandle'
file internal/cmdutil/print.go <<<$'import "fmt"\n\nfunc Show() { fmt.Println() }'
imports internal/cmd/af/kb/log.go log
# Nobody can tell from these errors what failed.
file internal/adapter/outbound/copy/copy.go <<'GO'
import (
  "cmp"
  "context"
  "encoding/json"
  "fmt"
  "io"
  "io/fs"
  "os"
  "strconv"
  "time"
)

func fill(w io.Writer, r io.Reader) error {
  _, err := io.Copy(w, r)

  return err
}

func pipe() (*os.File, *os.File, error) { return os.Pipe() }

func number(text string) (int, error) { return strconv.Atoi(text) }

func scan(text string, n *int) (int, error) { return fmt.Sscanf(text, "%d", n) }

func find(files fs.FS, pattern string) ([]string, error) { return fs.Glob(files, pattern) }

func walk(files fs.FS, visit fs.WalkDirFunc) error { return fs.WalkDir(files, ".", visit) }

func limit(file *os.File) error { return file.SetReadDeadline(time.Time{}) }

func show(value any) ([]byte, error) { return json.MarshalIndent(value, "", " ") }

// The error can come from the other stream, or from whoever made it.
func save(file *os.File, r io.Reader) (int64, error) { return file.ReadFrom(r) }

func drain(file *os.File, w io.Writer) (int64, error) { return file.WriteTo(w) }

func feed(pipe *io.PipeWriter, b []byte) (int, error) { return pipe.Write(b) }

func load(files fs.FS, name string) ([]byte, error) { return fs.ReadFile(files, name) }

func why(ctx context.Context) error { return context.Cause(ctx) }

func encode(value any) ([]byte, error) { return json.Marshal(value) }

func first(one, two error) error { return cmp.Or(one, two) }
GO

# Accepted.
imports internal/platform/cli/q.go golang.org/x/term
imports internal/domain/workload/values.go net/netip net/url
file "internal/$secretstoretest/doc.go" </dev/null
imports internal/app/secrets/fake_test.go "$afakt/$secretstoretest"
imports internal/app/secrets/context.go context net/http
file internal/cmd/af/af/af.go <<<$'import "os"\n\nvar _ = os.Args'
file "$registryhttp/remote.go" <<<'import _ "oras.land/oras-go/v2/registry/remote"'
client "$vmimagetest"
for name in export internal a_internal a_internal_unix; do
  file "internal/other/names/${name}_test.go" </dev/null
done
file internal/app/update/update.go <<<$'import "time"\n\nfunc Local(t time.Time) string { return t.Local().Format(time.TimeOnly) }'

# A test can print and exit, and so can code outside the command folders.
say=$'import (\n  "fmt"\n  "os"\n)\n\nfunc say() {\n  fmt.Println(os.Stdout)\n  os.Exit(1)\n}'
file internal/cmd/af/kb/say_internal_test.go <<<"$say"
file internal/support/say/say.go <<<"$say"

# These errors say enough, or their caller compares them.
file internal/support/inside/inside.go <<<$'import "os"\n\nfunc Open() (*os.File, error) { return os.Open("name") }'
file internal/adapter/outbound/bare/bare.go <<'GO'
import (
  "context"
  "fmt"
  "io"
  "net"
  "os"

  "go.tbhb.dev/afakt/internal/support/inside"
)

func open() (*os.File, error)                    { return inside.Open() }
func read(r io.Reader, b []byte) (int, error)    { return r.Read(b) }
func accept(l net.Listener) (net.Conn, error)    { return l.Accept() }
func ended(ctx context.Context) error            { return ctx.Err() }
func remove(root *os.Root, name string) error    { return root.Remove(name) }
func say(w io.Writer, text string) (int, error)  { return fmt.Fprintln(w, text) }
func write(f *os.File, b []byte) (int, error)    { return f.Write(b) }
GO

no_term="import 'golang.org/x/term' is not allowed from list 'terminal library of a module's commands': use internal/platform/cli or internal/platform/cliprompt (depguard)"
no_retry="import '$retry' is not allowed from list 'all files': use faults.Retry (fault-handling-005) (depguard)"
no_client="use of \`http.Client\` forbidden because \"use faults.NewHTTPClient inside faults.Call or faults.Retry\" (forbidigo)"
no_context="error returned from external package is unwrapped: sig: func"
no_local="usage of time.Local (gosmopolitan)"
# banned PATH LINE LIST IMPORT [DESCRIPTION]: prints depguard's finding.
banned() {
  echo "internal/$1:$2: import '$4' is not allowed from list '$3'${5:+: $5} (depguard)"
}
# inside PATH...: prints testpackage's finding for a test in the package that it tests.
inside() {
  local path package
  for path in "$@"; do
    package=$(basename "${path%/*}")
    echo "$path:1: package should be \`${package}_test\` instead of \`$package\` (testpackage)"
  done
}
bans=domain/workload/bans.go app=app/workload/bans.go
beside="declare the interface that the use case needs beside it"
no_output="forbidden because \"Return errors, and write to the factory's streams\" (forbidigo)"
# refused LINE MESSAGE NAME...: prints a finding in the command that shows.
refused() {
  local line=$1 message=$2 name
  shift 2
  for name in "$@"; do
    echo "internal/cmd/af/kb/print.go:$line: use of \`$name\` $message"
  done
}
no_state="forbidden because \"Take it from the command's factory\" (forbidigo)"
{
  inside internal/other/names/{a,a_unix,export_unix,internal_a,internal_unix,noninternal_unix}_test.go internal/app/secrets/fake_test.go "$registryhttp/retry_test.go"
  banned $bans 4 'domain i/o' context
  banned $bans 5 domain crypto/rand
  banned $bans 6 domain database/sql
  banned $bans 7 domain flag
  banned $bans 8 'domain i/o' net
  banned $bans 9 domain net/http
  banned $bans 10 domain os
  banned $bans 11 domain os/exec
  banned domain/typeid/id.go 4 domain crypto/rand
  banned cmd/af/kb/log.go 4 'non-main files' log "Use log/slog instead"
  refused 12 "$no_output" Println
  refused 13 "$no_output" text.Print
  refused 14 "$no_output" text.Printf
  refused 15 "$no_output" text.Println
  refused 16 "$no_output" print
  refused 17 "$no_output" println
  refused 18 "$no_output" process.Stderr
  refused 19 "$no_output" process.Stdout
  refused 20 "$no_output" process.NewFile
  refused 21 "$no_output" process.Exit
  refused 22 "$no_output" logger.Info
  refused 23 "$no_output" logger.ErrorContext
  refused 24 "$no_output" logger.Default
  refused 25 "$no_output" sys.Exit
  refused 26 "$no_output" sys.Write
  refused 27 "$no_output" sys.Stderr
  banned $app 4 application "$afakt/${app_bans[0]}" "$beside"
  banned $app 5 application "$afakt/${app_bans[1]}" "$beside"
  banned $app 6 application "$afakt/${app_bans[2]}" "take the values that the use case needs"
  banned $app 7 application "$afakt/${app_bans[3]}" "a command calls the use case"
  banned $app 8 application "$afakt/${app_bans[4]}" "a composition root wires the use case"
  cat <<EXPECTED
cmd/p-next/q/q.go:4: $no_term
$module_command:4: $no_term
$registryhttp/retry.go:3: $no_retry
$registryhttp/retry_test.go:3: $no_retry
internal/adapter/outbound/copy/copy.go:18: $no_context io.Copy(dst io.Writer, src io.Reader) (written int64, err error) (wrapcheck)
internal/adapter/outbound/copy/copy.go:21: $no_context os.Pipe() (r *os.File, w *os.File, err error) (wrapcheck)
internal/adapter/outbound/copy/copy.go:23: $no_context strconv.Atoi(s string) (int, error) (wrapcheck)
internal/adapter/outbound/copy/copy.go:25: $no_context fmt.Sscanf(str string, format string, a ...any) (n int, err error) (wrapcheck)
internal/adapter/outbound/copy/copy.go:27: $no_context io/fs.Glob(fsys io/fs.FS, pattern string) (matches []string, err error) (wrapcheck)
internal/adapter/outbound/copy/copy.go:29: $no_context io/fs.WalkDir(fsys io/fs.FS, root string, fn io/fs.WalkDirFunc) error (wrapcheck)
internal/adapter/outbound/copy/copy.go:31: $no_context (*os.File).SetReadDeadline(t time.Time) error (wrapcheck)
internal/adapter/outbound/copy/copy.go:33: $no_context encoding/json.MarshalIndent(v any, prefix string, indent string) ([]byte, error) (wrapcheck)
internal/adapter/outbound/copy/copy.go:36: $no_context (*os.File).ReadFrom(r io.Reader) (n int64, err error) (wrapcheck)
internal/adapter/outbound/copy/copy.go:38: $no_context (*os.File).WriteTo(w io.Writer) (n int64, err error) (wrapcheck)
internal/adapter/outbound/copy/copy.go:40: $no_context (*io.PipeWriter).Write(data []byte) (n int, err error) (wrapcheck)
internal/adapter/outbound/copy/copy.go:42: $no_context io/fs.ReadFile(fsys io/fs.FS, name string) ([]byte, error) (wrapcheck)
internal/adapter/outbound/copy/copy.go:44: $no_context context.Cause(c context.Context) error (wrapcheck)
internal/adapter/outbound/copy/copy.go:46: $no_context encoding/json.Marshal(v any) ([]byte, error) (wrapcheck)
internal/adapter/outbound/copy/copy.go:48: $no_context cmp.Or[T comparable](vals ...T) T (wrapcheck)
internal/support/vmimagetest/client.go:5: $no_client
$vmimagetest/other/client.go:5: $no_client
internal/other/$vmimagetest/client.go:5: $no_client
internal/app/update/other.go:5: $no_local
internal/other/local.go:5: $no_local
internal/other/internal/app/update/update.go:5: $no_local
internal/domain/workload/calls.go:9: use of \`clock.Now\` forbidden because "Pass the clock into domain code" (forbidigo)
internal/domain/workload/calls.go:10: use of \`text.Println\` forbidden because "Return the text from domain code" (forbidigo)
internal/cmd/af/kb/handle.go:5: use of \`windows.GetStdHandle\` $no_output
internal/cmdutil/print.go:5: use of \`fmt.Println\` $no_output
internal/cmd/af/kb/calls.go:6: use of \`process.Args\` $no_state
internal/cmd/af/kb/calls.go:7: use of \`process.Stdin\` $no_state
internal/cmd/af/kb/calls.go:8: use of \`process.Getenv\` $no_state
internal/cmd/af/kb/calls.go:9: use of \`process.LookupEnv\` $no_state
EXPECTED
} | LC_ALL=C sort >"$tmp/expected"

# golangci-lint keeps its lock in TMPDIR, where another run could hold it, and
# without the two limits it leaves out repeated findings.
status=0
(
  cd "$module"
  export HOME="$tmp/home" TMPDIR="$tmp/tmp" GOFLAGS=-mod=mod GOWORK=off CGO_ENABLED=0
  "$golangci_lint" run --config "$module/.golangci.yml" --enable-only depguard,forbidigo,gosmopolitan,testpackage,wrapcheck \
    --max-issues-per-linter=0 --max-same-issues=0 \
    --show-stats=false --output.text.print-issued-lines=false ./...
) >"$tmp/output" 2>"$tmp/log" || status=$?

# Leave out the column.
sed -E 's/^([^:]+:[0-9]+):[0-9]+: /\1: /' "$tmp/output" | LC_ALL=C sort >"$tmp/found"
same=true
diff "$tmp/expected" "$tmp/found" || same=false
if [[ $status != 1 || $same != true ]]; then
  echo "golangci-lint exited with $status. Expected 1, and the findings marked < but not the ones marked >." >&2
  cat "$tmp/log" >&2
  exit 1
fi
