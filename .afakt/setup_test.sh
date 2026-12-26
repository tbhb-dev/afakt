#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

# Runs setup.sh in repositories of its own, with a stand-in for mise that logs
# its arguments.
set -euo pipefail

script=${PWD}/$1
hooks=${PWD}/$2
cd "${TEST_TMPDIR}"
root=$(pwd -P)
export HOME=${root}/home GIT_CONFIG_NOSYSTEM=1 MISE_LOG=${root}/mise.log
config=${HOME}/.config/mise/config.toml

mkdir -p "${HOME}" bin
cat >bin/mise <<'EOF'
#!/usr/bin/env bash
echo "$*" >>"$MISE_LOG"
[[ $1 != "${MISE_FAIL:-}" ]]
EOF
chmod +x bin/mise
export PATH=${root}/bin:${PATH}

fail() {
  echo "$*" >&2
  exit 1
}

# new NAME: a repository like a workload's, with one commit on `copy`.
new() {
  git init -q -b copy "${root}/$1"
  cd "${root}/$1"
  git config user.name test
  git config user.email test@example.com
  mkdir .afakt
  cp "${script}" .afakt/setup.sh
  git add .afakt
  git commit -qm copy
  : >"${MISE_LOG}"
}

# Everything that a second run has to leave alone.
state() {
  git symbolic-ref HEAD
  git rev-parse HEAD
  git show-ref
  git status --porcelain
  git config --list --local
  cat "${config}"
}

new twice
bash .afakt/setup.sh
printf -v want '[settings]\nexec_auto_install = false\ntrusted_config_paths = ["%s"]' "${root}/twice"
got=$(cat "${config}")
[[ ${got} == "${want}" ]] || fail "wrong mise config: ${got}"
head=$(git rev-parse HEAD)
main=$(git rev-parse refs/remotes/origin/main)
[[ ${main} == "${head}" ]] || fail "origin/main isn't the copy's commit"

# No tool gets a version, and nothing else calls mise.
calls=$(cat "${MISE_LOG}")
[[ ${calls} != *@* ]] || fail "a tool got a version: ${calls}"
[[ ${calls} == "install "*$'\nexec -- prek install' ]] || fail "wrong calls: ${calls}"
installed=" $(sed -n 's/^install //p' "${MISE_LOG}") "

# The agent works, changes a setting, and runs the script again from a subfolder.
echo work >work
git add work
git commit -qm work
echo '# mine' >>"${config}"
before=$(state)
(cd .afakt && bash setup.sh)
after=$(state)
[[ ${after} == "${before}" ]] || fail "a second run changed: ${before} -> ${after}"

# Every tool of a commit hook is installed. A hook that runs only before a push
# doesn't count, and env is no tool.
called=$(awk '
  function hook() { if (text !~ /stages: \[pre-push\]/) print text; text = "" }
  /^ *- id: / { hook() }
  !/^ *#/ { text = text " " $0 }
  END { hook() }
' "${hooks}" | sed 's/env "[^"]*"//g' |
  awk '{ for (i = 1; i + 2 <= NF; i++) if ($i ~ /mise$/ && $(i + 1) == "exec" && $(i + 2) == "--") print $(i + 3) }' |
  sort -u)
# These two show that the parser reads a folded entry and one with env.
for tool in actionlint bazelisk; do
  [[ $'\n'${called}$'\n' == *$'\n'${tool}$'\n'* ]] || fail "found no hook that calls ${tool}"
done
while read -r tool; do
  [[ ${tool} != ryl ]] || tool=github:owenlamont/ryl
  [[ ${installed} == *" ${tool} "* ]] || fail "a commit hook calls ${tool}, which isn't installed"
done <<<"${called}"

# A failed install ends the script, and no hooks come after it.
new broken
if MISE_FAIL=install bash .afakt/setup.sh; then
  fail "a failed install passed"
fi
calls=$(cat "${MISE_LOG}")
[[ ${calls} == "install "* && ${calls} != *$'\n'* ]] || fail "went on after a failure: ${calls}"

# A missing program ends the script, which names it and the image.
dirname=$(command -v dirname)
git=$(command -v git)
for missing in git mise; do
  mkdir "${root}/without-${missing}"
  ln -s "${dirname}" "${root}/without-${missing}/dirname"
  [[ ${missing} == git ]] || ln -s "${git}" "${root}/without-${missing}/git"
  [[ ${missing} == mise ]] || ln -s "${root}/bin/mise" "${root}/without-${missing}/mise"
  status=0
  output=$(PATH=${root}/without-${missing} "${BASH}" .afakt/setup.sh 2>&1) || status=$?
  [[ ${status} == 1 && ${output} == *"${missing} is missing"*"agents' image"* ]] ||
    fail "without ${missing}: status ${status}, ${output}"
done
