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
cp packs/docker.cpio.gz packs/kvm.cpio.gz
for cmdline in 'panic=1' 'panic=1 afakt.packs=none'; do
  echo "$cmdline" >proc/cmdline
  if sh "$src/load-modules.sh"; then exit 1; fi
  test ! -e loaded
  grep -qx 0 "$lock"
done
mv original packs/kvm.cpio.gz
echo panic=1 >proc/cmdline
if FAIL_MODULE=kvm sh "$src/load-modules.sh"; then exit 1; fi
grep -qx 0 "$lock"

for pair in vmx:intel svm:amd; do
  mv run "run-${pair%:*}"
  mkdir run
  echo 0 >"$lock"
  echo "${pair%:*}" >proc/cpuinfo
  : >loaded
  sh "$src/load-modules.sh"
  printf '%s\n' bridge veth kvm "kvm_${pair#*:}" >expected
  cmp expected loaded
  grep -qx 1 "$lock"
done

mv run run-vz
mkdir run
echo 0 >"$lock"
: >loaded
pack gpu virtio_gpu
sha256sum packs/docker.cpio.gz packs/gpu.cpio.gz >SHA256SUMS
sh "$src/load-modules.sh"
printf '%s\n' bridge veth virtio_gpu >expected
cmp expected loaded
grep -qx 1 "$lock"

# Lock after loading only the named packs. FUSE is built in.
for selection in 'none:' 'fuse:' 'docker:bridge veth' 'fuse,docker:bridge veth' 'gpu,docker:bridge veth virtio_gpu'; do
  rm -rf run
  mkdir run
  echo 0 >"$lock"
  : >loaded
  echo "afakt.packs=${selection%%:*} panic=1 afakt.work=1" >proc/cmdline
  sh "$src/load-modules.sh"
  : >expected
  if [ -n "${selection#*:}" ]; then
    printf '%s\n' "${selection#*:}" | tr ' ' '\n' >expected
  fi
  cmp expected loaded
  grep -qx 1 "$lock"
done

# Refuse invalid selections before inserting modules or setting the lock.
rm -rf run
mkdir run
echo 0 >"$lock"
: >loaded
for selection in none,docker docker,unknown fuse,none fuse,unknown; do
  echo "panic=1 afakt.packs=$selection" >proc/cmdline
  if sh "$src/load-modules.sh"; then exit 1; fi
  test ! -s loaded
  grep -qx 0 "$lock"
done
