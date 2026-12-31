#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns
set -euo pipefail

inputs=${1:?prepared guest inputs}
supervisor=${2:?signed supervisor}
tests=${3:?provider test binary}
local_tests=${4:?local workload test binary}
cli=${5:?afakt command-line tool}
console=${6:?supervisor that keeps the console}
# Go runs a test from its package directory. TestRepeatedDial builds its guest
# helper from a path below that one, with the `go` on PATH.
root=$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)
# shellcheck source=images/vm-base/run-tests.sh disable=SC1091
source "$root/images/vm-base/run-tests.sh"
# Unix sockets have a 104-byte path limit on macOS. Keep the state root short.
dir=$(mktemp -d /tmp/vz-supervisor.XXXXXX)
dir=$(cd "$dir" && pwd -P)
volume=$dir/volume

# Print the PIDs of the processes that run one executable of this directory.
running() {
  ps -axww -o pid= -o command= | awk -v path="$dir/$1" '$2 == path {print $1}'
}

# Print how many KiB the disk of a folder has free.
free() {
  df -k "$1" | awk 'NR == 2 {print $4}'
}

# Detach the test's own volume, if it's there. A mounted one is another device
# than the folder that holds it.
detach() {
  local attempt inside outside
  [[ -d $volume ]] || return 0
  for ((attempt = 0; attempt < 10; attempt++)); do
    inside=$(/usr/bin/stat -f %d "$volume")
    outside=$(/usr/bin/stat -f %d "$dir")
    [[ $inside != "$outside" ]] || return 0
    if ((attempt < 5)); then
      hdiutil detach -quiet "$volume" || true
    else
      hdiutil detach -quiet -force "$volume" || true
    fi
    sleep 0.5
  done
  echo "cannot detach $volume" >&2
  return 1
}

cleanup() {
  # TestRestart starts a second test process and deliberately leaves a
  # supervisor running across its exit. Stop both before deleting the assets.
  # Match the executable paths in this private directory only.
  local name pids pid attempt status=$?
  for name in provider_test afakt afakt-workload console/afakt console/afakt-workload \
    bin/localworkload_test bin/afakt-workload built/afakt-workload; do
    for ((attempt = 0; attempt < 50; attempt++)); do
      pids=$(running "$name")
      [[ -n $pids ]] || break
      while read -r pid; do
        kill -KILL "$pid" 2>/dev/null || true
      done <<<"$pids"
      sleep 0.1
    done
    pids=$(running "$name")
    if [[ -n $pids ]]; then
      echo "cannot stop $name: PID ${pids//$'\n'/ }" >&2
      status=1
    fi
  done
  # A file, not a pipe: a surviving supervisor inherits stderr and would hold a
  # pipe open. Print it here so an interrupted run shows it too.
  cat "$dir/test.log" 2>/dev/null || true
  # The volume's image is in this directory, so it has to be detached first.
  if detach; then rm -rf "$dir"; else status=1; fi
  exit "$status"
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

# Fill a folder with all that a workload boots from, and with the VM image in a
# file of the inputs. People boot the pinned one too.
prepare() {
  local oci=${3:-oci} digest
  tar -C "$1" -xf "$inputs/$2"
  (cd "$1" && shasum -a 256 -c SHA256SUMS)
  cp "$inputs/workspace.ext4" "$1/workspace.ext4"
  cp -R "$inputs/$oci" "$1/oci"
  mkfile -n 2g "$1/scratch"
  # crane writes the selected platform manifest into the OCI layout index.
  digest=$(jq -er '.manifests | select(length == 1) | .[0].digest' "$1/oci/index.json")
  [[ $digest =~ ^sha256:[0-9a-f]{64}$ ]]
  test -f "$1/oci/blobs/sha256/${digest#sha256:}"
  printf '%s\n' "$digest" >"$1/digest"
}
prepare "$dir" pinned.tar
cp "$supervisor" "$dir/afakt-workload"
codesign --verify --strict "$dir/afakt-workload"
cp "$tests" "$dir/provider_test"
# The local workload tests write the supervisor beside their own executable and
# remove it afterward, so they need a directory apart from the one above.
mkdir "$dir/bin"
cp "$local_tests" "$dir/bin/localworkload_test"
cp "$cli" "$dir/afakt"
# The guests that panic run under a supervisor that keeps their console, so that
# a case that runs too long can show it. The tool finds it beside itself.
mkdir "$dir/console"
cp "$cli" "$dir/console/afakt"
cp "$console" "$dir/console/afakt-workload"
chmod u+w "$dir/console/afakt-workload"
codesign -f -s - --entitlements "$root/images/vm-base/vz.plist" "$dir/console/afakt-workload"

status=0
assets=$dir

# Run a command in a new workload with the command-line tool, and compare its
# exit status, output and errors. The tool finds the supervisor beside itself,
# and the digest file makes it use the images in this folder.
workload() {
  local got=0 out err
  AFAKT_STORAGE_ASSETS=$assets "$dir/afakt" workload run --local --rm -- sh -c "$1" \
    </dev/null >"$dir/out" 2>"$dir/err" &
  wait "$!" || got=$?
  out=$(<"$dir/out")
  err=$(<"$dir/err")
  if [[ $got != "$2" || $out != "$3" || $err != "$4" ]]; then
    printf 'afakt workload run "%s": status %s, output "%s", errors "%s"\n' \
      "$1" "$got" "$out" "$err" >&2
    status=1
    return
  fi
  echo "afakt workload run \"$1\": status $got"
}

# --rm deletes the workload and ends its supervisor, which can take a moment.
# A workload that didn't start leaves its log behind, which is meant to stay.
cleaned() {
  local folder=${1:-$assets/local} attempt left
  for ((attempt = 0; attempt < 50; attempt++)); do
    left=$(find "$folder" -mindepth 1 -maxdepth 1 \! -name '*.failed.log' || true)
    left+=$(running afakt-workload)
    left+=$(running console/afakt-workload)
    [[ -n $left ]] || return 0
    sleep 0.1
  done
  echo "afakt left $left in $folder" >&2
  status=1
}
# afakt refuses to start a workload below 10 GiB, so show what this Mac has.
df -k "$dir"
workload 'id -u' 0 1000 ''
workload 'echo hi; echo err >&2; exit 7' 7 hi err
workload 'exit 137' 137 '' \
  'error: child-exit: child exited with status 137: if nobody killed the command, the workload may have run out of memory'
# Standard input passes through -i when it closes before the VM finishes booting.
got=0
echo hi | AFAKT_STORAGE_ASSETS=$assets "$dir/afakt" workload run --local -i --rm -- cat \
  >"$dir/out" 2>"$dir/err" || got=$?
if [[ $got != 0 || $(<"$dir/out") != hi || -s $dir/err ]]; then
  printf 'afakt workload run -i cat: status %s, output "%s", errors "%s"\n' \
    "$got" "$(<"$dir/out")" "$(<"$dir/err")" >&2
  status=1
fi
echo 'afakt workload run -i cat: status 0'
cleaned

# Keep the main process alive until the exec command has started.
main_ends_first() (
  export AFAKT_STORAGE_ASSETS=$assets
  local id got=0 err
  id=$("$dir/afakt" workload create --local -- sh -c \
    'while [ ! -f /workspace/go ]; do sleep 0.1; done') || return
  "$dir/afakt" workload exec --local "$id" -- sh -c 'touch /workspace/go && exec sleep 60' \
    </dev/null >"$dir/out" 2>"$dir/err" || got=$?
  err=$(<"$dir/err")
  "$dir/afakt" workload delete --local "$id" || return

  printf 'afakt workload exec after the main process ends: status %s, errors "%s"\n' "$got" "$err"
  [[ $got == 137 && $err == "error: main-process-ends-first: the workload's main process ended with status 0, and that ends every command in the workload" ]]
)
main_ends_first || status=1
cleaned

# exec starts in /workspace. The guest and view each report the custom disk sizes.
# afakt never grows a disk that has a file system, so this folder has no
# workspace disk, and create makes an empty one, as on a new Mac.
sized=$dir/sized
mkdir "$sized"
prepare "$sized" pinned.tar
rm "$sized/workspace.ext4"
starts_in_workspace() (
  export AFAKT_STORAGE_ASSETS=$sized
  local id folder=
  if ! id=$("$dir/afakt" workload create --local --disk workspace=64GiB --disk scratch=32GiB \
    </dev/null 2>"$dir/err"); then
    echo "afakt workload create: $(<"$dir/err")" >&2
    return 1
  fi
  folder=$("$dir/afakt" workload exec --local "$id" -- pwd \
    </dev/null 2>"$dir/err") || status=1
  if [[ $folder != /workspace ]]; then
    echo "afakt workload exec started in \"$folder\", errors \"$(<"$dir/err")\"" >&2
    status=1
  fi
  "$dir/afakt" workload exec --local "$id" -- df -k /workspace /tmp </dev/null |
    tee "$dir/df" | awk 'NR == 2 { work = $2 } NR == 3 { scratch = $2 }
      END { exit !(work > 60*1024*1024 && work <= 64*1024*1024 &&
        scratch > 30*1024*1024 && scratch <= 32*1024*1024) }' || status=1
  "$dir/afakt" workload view --local --json "$id" </dev/null |
    tee "$dir/view" | jq -e '
      (.workload.disks | map(.name) | sort) == ["scratch", "workspace"] and
      any(.workload.disks[]; .name == "scratch" and .size_bytes == 34359738368) and
      any(.workload.disks[]; .name == "workspace" and .size_bytes == 68719476736)
    ' >/dev/null || status=1
  "$dir/afakt" workload delete --local "$id" </dev/null || status=1
  printf 'afakt workload exec pwd: %s\n%s\n%s\n' "$folder" "$(<"$dir/df")" "$(<"$dir/view")"
  return "$status"
)
starts_in_workspace || status=1
cleaned "$sized/local"

# Print each file of a folder, with its mode, time, link target and content.
snapshot() (
  cd "$1"
  find . -print0 | sort -z | xargs -0 /usr/bin/stat -f '%N %Sp %m %Y'
  find . -type f -print0 | sort -z | xargs -0 shasum -a 256
)

# create --repo copies the checked-out commit into a real workload. Boot both
# cases from prepared assets, with an empty HOME and config file to keep this
# Mac's settings out: oci-git is the default image, and oci (golang on Alpine)
# has sh and no Git.
copies_repository() {
  local -x HOME=$dir/home XDG_CONFIG_HOME='' AFAKT_STORAGE_ASSETS=$dir/with-git AFAKT_CONFIG=$dir/config.toml
  local repo=$dir/home/repo state=$dir/with-git/local
  local id got=0 before after out want changed
  mkdir -p "$repo/nested/deeper" "$AFAKT_STORAGE_ASSETS"
  prepare "$AFAKT_STORAGE_ASSETS" pinned.tar oci-git
  : >"$AFAKT_CONFIG"
  echo committed >"$repo/nested/deeper/file"
  printf '#!/bin/sh\necho ran\n' >"$repo/program"
  chmod +x "$repo/program"
  ln -s nested/deeper/file "$repo/link"
  git init -q "$repo"
  git -C "$repo" add .
  git -C "$repo" -c user.name=test -c user.email=test@afakt.internal commit -qm files
  echo secret >"$repo/nested/uncommitted"
  before=$(snapshot "$repo")

  if ! id=$(cd "$repo/nested" && "$dir/afakt" workload create --local --repo . \
    </dev/null 2>"$dir/err"); then
    echo "afakt workload create --repo: $(<"$dir/err")" >&2
    status=1
    return
  fi
  want=$'/workspace\n./link\n./nested/deeper/file\n./program\ncommitted\nran'
  out=$("$dir/afakt" workload exec --local "$id" -- sh -c \
    'pwd && find . -path ./.git -prune -o ! -type d -print | sort && cat link && ./program' \
    </dev/null 2>"$dir/err") || got=$?
  if [[ $got != 0 || $out != "$want" ]]; then
    printf 'in the copy: status %s, output "%s", errors "%s"\n' "$got" "$out" "$(<"$dir/err")" >&2
    status=1
  fi
  "$dir/afakt" workload exec --local "$id" -- sh -c \
    'echo changed >nested/deeper/file && rm program' </dev/null || status=1
  changed=$("$dir/afakt" workload exec --local "$id" -- sh -c 'cat link && ls' </dev/null) || status=1
  if [[ $changed != $'changed\nlink\nnested' ]]; then
    echo "after a change in the copy: \"$changed\"" >&2
    status=1
  fi
  after=$(snapshot "$repo")
  if ! diff <(echo "$before") <(echo "$after") >&2; then
    echo 'create --repo changed the repository' >&2
    status=1
  fi
  "$dir/afakt" workload delete --local "$id" </dev/null || status=1
  [[ -d $state ]] || status=1
  cleaned "$state"
  echo 'afakt workload create --repo: copied'

  got=0
  (cd "$repo" && exec env AFAKT_STORAGE_ASSETS="$assets" \
    "$dir/afakt" workload create --local --repo .) \
    </dev/null >"$dir/out" 2>"$dir/err" || got=$?
  out=$(<"$dir/out")
  if [[ $got != 1 || -n $out || $(<"$dir/err") != *'--repo needs an image with sh and git'* ]]; then
    printf 'afakt workload create --repo without git: status %s, output "%s", errors "%s"\n' \
      "$got" "$out" "$(<"$dir/err")" >&2
    status=1
    # A workload that was made after all mustn't keep running.
    [[ -z $out ]] || env AFAKT_STORAGE_ASSETS="$assets" \
      "$dir/afakt" workload delete --local "$out" </dev/null || true
  fi
  cleaned "$assets/local"
  echo "afakt workload create --repo without git: status $got"
}
copies_repository

# Put one more step in front of the init's last one, as boot.sh does.
change_init() (
  cd "$1"
  mkdir overlay
  gzip -dc initrd | (cd overlay && cpio -idm init)
  STEP=$2 awk '/^exec switch_root / { print ENVIRON["STEP"]; found = 1 } { print } END { exit !found }' \
    overlay/init >overlay/new
  mv overlay/new overlay/init
  chmod 755 overlay/init
  (cd overlay && printf '%s\n' init | cpio -o -H newc | gzip -1) >>initrd
  rm -r overlay
)

# Print when a file came to be, as a stage of a boot.
born() {
  local at=never
  [[ ! -e $2 ]] || at=$(/usr/bin/stat -f %SB -t %T "$2")
  printf '  %s  %s\n' "$at" "$1"
}

# Print the goroutines of a Go stack dump that run afakt's code, one line for each
# of its frames. Leave out arguments and registers, which can hold parts of a key.
stacks() {
  awk 'BEGIN { RS = ""; FS = "\n" }
    $1 ~ /^goroutine / && /\n(go\.tbhb\.dev|main\.)/ {
      header = $1
      sub(/ gp=.*\[/, " [", header)
      print header
      for (i = 2; i < NF; i += 2) {
        name = $i
        place = $(i + 1)
        # The top frame says where it waits. Then only afakt'"'"'s own count.
        if (i > 2 && (name !~ /^(go\.tbhb\.dev|main\.)/ || name ~ /\/vendor\//)) continue
        sub(/\([^()]*\)$/, "", name)
        sub(/^go\.tbhb\.dev\/afakt\/(internal\/)?/, "", name)
        sub(/ \+0x.*/, "", place)
        sub(/.*\//, "", place)
        print "  " name "  " place
      }
    }' "$1" | head -n 60
}

# Wait up to 10 seconds for a process to end.
ended() {
  local attempt
  for ((attempt = 0; attempt < 100; attempt++)); do
    kill -0 "$1" 2>/dev/null || return 0
    sleep 0.1
  done
  echo "PID $1 didn't end" >&2
}

# Say what a case that's still running has done, and then take the stacks of its
# programs, which ends them. This job's log is public. So print the names and
# sizes of the workload's files, and never their contents: the boot record and the
# initramfs have keys.
report() {
  local phase=$1 folder=$2 pid=$3 began=$4
  local workload log first lines supervisors supervisor list now load boots

  workload=$(find "$folder/local" -mindepth 1 -maxdepth 1 -type d 2>/dev/null | head -n 1)
  log=$workload/supervisor.log
  now=$(date +%T)
  echo "--- what panicked $phase did until $now, by this Mac's clock"
  echo "stages:"
  echo "  $began  the command started"
  born 'the image is in place' "$workload/image.json"
  born 'the supervisor runs' "$workload/pid"
  first=$(head -n 1 "$workload/console.log" 2>/dev/null | cut -c1-12)
  echo "  ${first:-never}  the first console line"
  echo '  The sign-in limit ends a boot a minute after the VM has started.'
  grep -E '^[0-9:.]+ (starting the VM|the VM |ending the VM|the workload ended)' "$log" |
    cut -c1-300 | sed 's/^/  /'

  echo "the workload's files, with their sizes:"
  (cd "$workload" && find . -type f -exec /usr/bin/stat -f '  %z %N' {} +)
  echo "afakt workload list:"
  AFAKT_STORAGE_ASSETS=$folder "$dir/console/afakt" workload list --local \
    </dev/null >"$folder/list" 2>&1 &
  list=$!
  ended "$list"
  kill -KILL "$list" 2>/dev/null
  sed 's/^/  /' "$folder/list"
  load=$(uptime)
  echo "$load, and these programs of the test and of macOS's VMs:"
  # shellcheck disable=SC2009 # pgrep can't print these columns.
  ps -axww -o pid=,ppid=,etime=,%cpu=,stat=,command= |
    grep -F -e "$dir/" -e com.apple.Virtualization.VirtualMachine | grep -v -F grep | cut -c1-200
  echo "the busiest programs:"
  ps -axr -o %cpu=,comm= | head -n 5 | sed 's|/.*/||'

  if [[ -f $workload/console.log ]]; then
    tr -d '\r' <"$workload/console.log" | cut -c1-200 >"$folder/console.txt"
    lines=$(wc -l <"$folder/console.txt")
    # Each boot starts the init once. A vz console starts too late for more.
    boots=$(grep -c 'Run /init' "$folder/console.txt")
    echo "guest console: $boots boots, $((lines)) lines"
    if ((lines > 70)); then
      head -n 30 "$folder/console.txt"
      echo '[...]'
      tail -n 40 "$folder/console.txt"
    else
      cat "$folder/console.txt"
    fi
  else
    echo 'guest console: none'
  fi

  echo "supervisor's log:"
  tail -n 30 "$log" | cut -c1-300

  # One signal for both at once, so that neither reacts to the other's end
  # before it has its stacks. A supervisor that sees its tool end removes the
  # folder and its log, so this can't take them one after the other.
  cp "$dir/err" "$folder/errors"
  supervisors=$(running console/afakt-workload)
  # shellcheck disable=SC2086 # One PID a line, or none.
  kill -QUIT "$pid" $supervisors
  ended "$pid"
  echo "stacks of the command-line tool, PID $pid:"
  stacks "$dir/err"
  cp "$folder/errors" "$dir/err"
  for supervisor in $supervisors; do
    ended "$supervisor"
    echo "stacks of the supervisor, PID $supervisor:"
    stacks "$log"
  done
  [[ -n $supervisors ]] || echo 'no supervisor runs'
  echo "--- end of panicked $phase"
}

# Run a command in a workload whose guest's kernel panics, and expect its output,
# status 125 and an error. The limit starts anew at the first output, which a
# command prints before it brings the panic about.
panicked() {
  local phase=$1 limit=$2 output=$3 pattern=$4 command=$5 step=$6
  local folder=$dir/$phase got=0 out err pid began since clock printed=
  mkdir "$folder"
  prepare "$folder" pinned.tar
  change_init "$folder" "$step"

  : >"$dir/out"
  began=$SECONDS
  since=$began
  clock=$(date +%T)
  AFAKT_STORAGE_ASSETS=$folder "$dir/console/afakt" workload run --local --rm -- sh -c "$command" \
    </dev/null >"$dir/out" 2>"$dir/err" &
  pid=$!
  # A connection that stays open mustn't hold up the tests after this one.
  while kill -0 "$pid" 2>/dev/null; do
    if [[ -z $printed && -s $dir/out ]]; then
      printed=1
      since=$SECONDS
    fi
    if ((SECONDS - since >= limit)); then
      echo "panicked $phase: still running after ${limit}s" >&2
      report "$phase" "$folder" "$pid" "$clock" || true
      kill -KILL "$pid" 2>/dev/null || true
      break
    fi
    sleep 0.1
  done
  wait "$pid" || got=$?
  out=$(<"$dir/out")
  err=$(<"$dir/err")
  printf 'panicked %s: status %s after %ss, %ss of them under the %ss limit, output "%s", errors "%s"\n' \
    "$phase" "$got" "$((SECONDS - began))" "$((SECONDS - since))" "$limit" "$out" "$err"
  if [[ $got != 125 || $out != "$output" || ! $err =~ $pattern ]]; then
    status=1
  fi
  cleaned "$folder/local"
}

# The end of process 1 panics the guest's kernel. Early, it ends before the guest
# program runs, at each boot. Late, the guest program ends once a command asks.
# The kernel then restarts, but the boot files are gone by then, so macOS reports
# that the VM failed. If the connection breaks first, the error names a crash.
# The process that waits for the command has to run from /new before switch_root
# deletes its programs, so the init waits for that.
panicked early 90 '' 'no sign-in from the guest within a minute:.*kernel may have crashed' \
  true 'exec /bin/false'
panicked late 30 panicking \
  'ended: (the VM failed:.*kernel.*may have crashed|guest connection lost:.*kernel or its own program may have crashed)' \
  'echo panicking; sleep 1; touch /workspace/panic; sleep 100' \
  "chroot /new /bin/busybox sh -c ': >/tmp/waiting; until [ -f /work/workspace/panic ]; do sleep 0.1; done; kill -QUIT 1' &
until [ -f /new/tmp/waiting ]; do sleep 0.1; done"

# Start a workload on the full volume, and expect the refusal and nothing else.
refused() {
  local want=$1 got=0 out err
  local message='^error: mac-disk-full: the disk for workloads has [0-9]\.[0-9] GiB free, and '
  message+='starting one needs 10 GiB\. Free some space first\. To see your workloads, '
  message+='run afakt workload list --local$'
  shift
  AFAKT_STORAGE_ASSETS=$assets "$dir/afakt" workload "$@" </dev/null >"$dir/out" 2>"$dir/err" &
  wait "$!" || got=$?
  out=$(<"$dir/out")
  err=$(<"$dir/err")
  if [[ $got != "$want" || -n $out || ! $err =~ $message ]]; then
    printf 'on a full disk, afakt workload %s: status %s, output "%s", errors "%s"\n' \
      "$*" "$got" "$out" "$err" >&2
    status=1
    return
  fi
  echo "afakt workload $*: status $got, $err"
}

# Wait until the volume has at least $1 and less than $2 GiB free. APFS can take a
# moment to count a file that came or went.
settle() {
  local attempt kib
  for ((attempt = 0; attempt < 100; attempt++)); do
    kib=$(free "$volume")
    if ((kib >= $1 * gib && kib < $2 * gib)); then return 0; fi
    sleep 0.1
  done
  echo "the volume has $kib KiB free, not $1 to $2 GiB" >&2
  return 1
}

# Fill a volume of the test's own, so the rest of this Mac keeps its space. The
# image takes only what's in it.
gib=$((1 << 20)) # In KiB.
mkdir "$volume"
hdiutil create -quiet -size 16g -type SPARSE -fs APFS -volname afakt-full "$dir/full"
hdiutil attach -quiet -nobrowse -mountpoint "$volume" "$dir/full.sparseimage"
assets=$volume/assets
mkdir "$assets"
prepare "$assets" pinned.tar
settle 11 16
kib=$(free "$volume")
mkfile "$((kib - 9 * gib))k" "$volume/filler"
settle 8 10
df -k "$volume"
refused 1 create --local
refused 125 run --local -- true
refused 125 run --local --rm -- true
cleaned
rm -f "$volume/filler"
settle 10 16
workload 'echo space' 0 space ''
cleaned
detach
rm -f "$dir/full.sparseimage"

assets=$dir
df -k "$dir"
# TestShutdownWhileWriting and TestEmptyInput boot another image, further below.
run internal/adapter/outbound/vmprovider/boottest "$dir/provider_test" except \
  TestShutdownWhileWriting TestEmptyInput
# TestUnsupported is for systems without local workloads, and skips itself on a Mac.
run internal/bootstrap/localworkload "$dir/bin/localworkload_test" except \
  TestUnsupported

# Both tests need the guest program of this commit, which confirms a save and the
# end of an input, so they boot its image. The two runs are for the first test:
# one workload ends on TERM, and the other one ignores it.
assets=$dir/built
mkdir "$assets"
prepare "$assets" arm64.tar
cp "$supervisor" "$assets/afakt-workload"
export AFAKT_SAVE_RUNS=2
run internal/adapter/outbound/vmprovider/boottest "$dir/provider_test" only \
  TestShutdownWhileWriting TestEmptyInput
((status == 0))
