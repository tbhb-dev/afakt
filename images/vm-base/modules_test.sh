#!/bin/sh
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns
set -eu

src=$PWD/images/vm-base
cd "$TEST_TMPDIR"
sh "$src/services.sh" services
grep -qx oneshot services/modules/type
grep -Fxq 'cd / /bin/sh /load-modules.sh' services/modules/up
test -f services/guest-ready/dependencies.d/modules
grep -Fxq '/bin/grep -qx 1 /proc/sys/kernel/modules_disabled' services/guest-ready/up
grep -Fxq 's6-rc -u change guest-ready' "$src/init"

mkdir -p proc/sys/kernel run packs sbin
lock=proc/sys/kernel/modules_disabled
echo 0 >"$lock"
cat >sbin/modprobe <<'SH'
#!/bin/sh
set -eu
test "$(cat proc/sys/kernel/modules_disabled)" = 0
test -f "$2/lib/modules/$(uname -r)/modules.dep.bin"
echo "$3" >>loaded
test "$3" != "${FAIL_MODULE:-}"
SH
chmod +x sbin/modprobe
release=$(uname -r)
pack() {
  name=$1
  shift
  tree=lib/modules/$release/afakt-pack/$name
  mkdir -p "$tree"
  printf '%s\n' "$@" >"$tree/list"
  touch "$tree/modules.dep.bin"
  find "$tree" >files
  cpio -o -H newc <files >archive
  gzip -c archive >"packs/$name.cpio.gz"
}
pack docker bridge veth
pack fuse fuse
pack kvm kvm kvm_intel kvm_amd
sha256sum packs/* >SHA256SUMS
echo vmx >proc/cpuinfo
echo panic=1 >proc/cmdline

cp SHA256SUMS manifest
: >SHA256SUMS
if sh "$src/load-modules.sh"; then exit 1; fi
test ! -e loaded
grep -qx 0 "$lock"
mv manifest SHA256SUMS

# A bad last pack must prevent even the first insertion.
cp packs/kvm.cpio.gz original
cp packs/fuse.cpio.gz packs/kvm.cpio.gz
if sh "$src/load-modules.sh"; then exit 1; fi
test ! -e loaded
grep -qx 0 "$lock"
mv original packs/kvm.cpio.gz
if FAIL_MODULE=fuse sh "$src/load-modules.sh"; then exit 1; fi
grep -qx 0 "$lock"

for pair in vmx:intel svm:amd; do
  mv run "run-${pair%:*}"
  mkdir run
  echo 0 >"$lock"
  echo "${pair%:*}" >proc/cpuinfo
  : >loaded
  sh "$src/load-modules.sh"
  printf '%s\n' bridge veth fuse kvm "kvm_${pair#*:}" >expected
  cmp expected loaded
  grep -qx 1 "$lock"
done

mv run run-vz
mkdir run
echo 0 >"$lock"
: >loaded
pack gpu virtio_gpu
sha256sum packs/docker.cpio.gz packs/fuse.cpio.gz packs/gpu.cpio.gz >SHA256SUMS
sh "$src/load-modules.sh"
printf '%s\n' bridge veth fuse virtio_gpu >expected
cmp expected loaded
grep -qx 1 "$lock"

# Load only the packs that the host names, and fail when one is missing.
for case in 'fuse:fuse' 'fuse,docker:bridge veth fuse' 'fuse,none:'; do
  rm -rf run
  mkdir run
  echo 0 >"$lock"
  : >loaded
  echo "panic=1 afakt.packs=${case%%:*} afakt.work=1" >proc/cmdline
  if [ -z "${case#*:}" ]; then
    if sh "$src/load-modules.sh"; then exit 1; fi
    grep -qx 0 "$lock"
    continue
  fi
  sh "$src/load-modules.sh"
  echo "${case#*:}" | tr ' ' '\n' >expected
  cmp expected loaded
  grep -qx 1 "$lock"
done
