---
base: main
---

# docs(rules): convert the fault and security rules to YAML

## Why

For most rules on fault handling, security, and known vulnerabilities, the old pages only asked for a review, and nobody could tell what to look at. Each rule now says what a reviewer reads and what settles the verdict, or cites a program. This is one step of tbhb-dev/afakt#670.

## Behavior change

- `fault-handling.yaml`, `security.yaml`, and `vulnerabilities.yaml` in `docs/src/rules/engineering/` replace the three pages, without a redirect. All 45 rules keep their ID, level, text, and reason.
- A reviewer alone checks 43 of them, and programs alone check `security-004`. `security-001` has both.
- What the old pages explain beyond the rules is in new guides. `guides/fault-handling.md` lists the planned checks. `guides/security.md` says what the scans for secrets read, and `guides/vulnerabilities.md` has the deadlines with their source.
- `SECURITY.md` and the other pages link to the new places.

## Decisions

No rule needed a split. Only `security-001` keeps programs and a review. It makes one demand, and no program can find a credential that doesn't look like one.

- `security-011` no longer cites `//:zizmor_test`. It runs offline, and finds unsafe patterns but no known vulnerabilities.
- Go linters check a part of `security-008`, `security-010`, and `fault-handling-019`. The Go rules cite them already, so these three stay with a reviewer.

### The modules below `rules/`

```text
RULE          APPLIES  WHAT COVERS IT THERE
security-001  yes      //:gitleaks_test reads all files below rules/, //:gitleaks_history_test all commits, and the review covers every folder
security-004  yes      the same two programs
```

## Deviations from the task

- The guide on secrets wasn't in the task. It has the text that tbhb-dev/afakt#1318 added to the old page, and a command to scan a branch.
- The guides on faults and vulnerabilities stay `draft`, like the pages that they come from. In the plan, guides are `approved`.
- The converter's list also has two changes from main: `configuration-004` and `go-layout-011`. Without them, its check fails.

## Needs human judgment

- `security-007` forbids a health check that anyone may call, by its wording.
- `security-009` repeats `fault-handling-003` and `fault-handling-004`, and `security-011` repeats `vulnerabilities-001`.
- `security.yaml` doesn't record an exception, although main breaks at least three of its rules.

## Verification

At `ab004f5bc`, with main at `1389f9b4f` merged:

```console
# cspell:words kbquery llmprofile bundlefetch hostconn httpapi newsecret registryhttp releasebundle vendortool vmimage vmprovider localworkload
$ bazelisk test //:vale_test --nocache_test_results    # three times
//:vale_test    PASSED

$ bazelisk test //docs:records_test //docs:links_test //docs:sidebar_test //docs:rules_page_test //docs:requirements_test //docs:kb_check_test //docs:pinned_links_test //docs:theme_test //docs:status_test //docs:markdown_test //docs:convert_rules_test //docs/src/content/docs/knowledge/engineering/rules:all //:gitleaks_test
Executed 10 out of 13 tests: 13 tests pass.
$ bazelisk test //docs:cue_test
//docs:cue_test    PASSED
$ bazelisk test //docs:check_test
//docs:check_test    PASSED

$ bazelisk run //:gazelle_go -- -mode=diff    # no output

$ bazelisk run //docs:convert_rules -- check    # the lines for this change
configuration-004 rule: changed on main in 6991d36d7 and 94b2c7b19
fault-handling-008 rule: changed on main in c05f3bf48
fault-handling-024 added: changed on main in c05f3bf48
go-layout-011 added: changed on main in b4473bb53
security-001 rule: changed on main in cd438287a
security-011 check //:zizmor_test: it runs offline and finds unsafe patterns, not known vulnerabilities
Compared 55 topics and 624 rules. 0 problems.

$ bazelisk query "set($(grep -rhoP '^ +(- )?program: "?\K[^" ]+' docs/src/rules | grep // | sort -u | tr '\n' ' '))"
//:crypto_imports_test
//:gazelle_go
//:gitleaks_history_test
//:gitleaks_test
//:go_arch_lint_test
//:golangci_lint_test
//:reuse_test
//:shellcheck_test
//:shfmt_test
//docs:records_test
//docs/src/content/docs/knowledge/design/rules:standards_docs_test
//docs/src/content/docs/knowledge/engineering/rules:standards_docs_test
//internal/cmd/af/root:root_test
//internal/cmd/afakt/root:root_test
//internal/cmd/afaktup/root:root_test
//internal/cmdutil:cmdutil_test
//internal/domain:go_targets
//internal/domain:gobco_packages_test
//internal/domain:kb_gobco_test
//internal/domain:kblint_gobco_test
//internal/domain:kblint_rules_gobco_test
//internal/domain:kbquery_gobco_test
//internal/domain:llmprofile_gobco_test
//internal/domain:port_gobco_test
//internal/domain:repo_files
//internal/domain:secret_gobco_test
//internal/domain:typeid_gobco_test
//internal/domain:watchdog_gobco_test
//internal/domain:workload_gobco_test
//test/e2e/afakt:afakt_test
//test/systems:systems_test
@afakt_rules_go//:format_test
@afakt_rules_go//:gitleaks_test
@afakt_rules_go//tests/self:deadcode_test
@afakt_rules_go//tests/self:go_mod_tidy_test
@afakt_rules_go//tests/self:go_test_sleep_test
@afakt_rules_go//tests/self:golangci_lint_test

$ .bazel-bin/cmd/af/af_/af pr size "$base" HEAD
{"code_limit":400,"code_lines":3,"raw_limit":1500,"raw_lines":3,"schema_version":"v1"}
$ .bazel-bin/cmd/af/af_/af pr coverage "$base" "$cover"    # no Go file changed, so the profile is empty
{"schema_version":"v1","covered_lines":0,"runnable_lines":0,"details":null}

$ bazelisk test //:gitleaks_history_test --test_env=GITLEAKS_HISTORY_RANGE="$base..$(git rev-parse HEAD)" --test_output=all    # the command from the guide
11 commits scanned.
no leaks found
//:gitleaks_history_test    PASSED

$ bazelisk test @afakt_rules//lint/tests:proof_history_range_test_removed_secret --test_output=all    # a key that the next commit removes has to fail
RuleID:      aws-access-token
leaks found: 1

$ grep -r '^description:' docs/src/rules | grep vulnerabilities.yaml    # how an agent finds a topic
docs/src/rules/engineering/vulnerabilities.yaml:description: Deadlines for fixing known vulnerabilities, and what to do without a fix.
```

The author put a made-up credential into scratch files, and removed them again:

```text
BROKEN BY                                                             //:gitleaks_test
a GitHub token in docs/, rules/go, rules/python, and rules/lint       fail, with all four files
the same token in vendor/                                             doesn't list it
a password that looks like ordinary text                              doesn't list it
```

The author tried each inspection on main with its sentence alone, and didn't fix the violations. Line numbers are from `ab004f5bc`. Reviewer, please try one.

```text
KEPT
fault-handling-001  internal/bootstrap/localworkload/space.go:38
fault-handling-006  internal/workflow/activities/create.go:132
fault-handling-008  internal/workflow/workload.go:47, once the pause has grown to a minute
fault-handling-010  internal/adapter/outbound/vmprovider/discover.go:107
fault-handling-016  internal/adapter/outbound/vmprovider/discover.go:80
fault-handling-019  internal/adapter/outbound/releasebundle/trust.go:27
fault-handling-020  internal/adapter/outbound/registryhttp/registry.go:123, with two hours in all in workload.go:28. For a local command, the author found no limit for all of it
fault-handling-023  docs/src/content/docs/knowledge/engineering/faults/cached-image-damaged.md
security-001        internal/bootstrap/server/run.go:49
security-002        internal/bootstrap/server/run.go:49
security-003        internal/domain/port/secretprovider.go:105, internal/guest/hostconn/calls.go:345
security-005        .gitleaks.toml, the entry for go.sum
security-006        internal/adapter/inbound/httpapi/newsecret.go:103
security-007        internal/adapter/inbound/httpapi/secrets.go:46
security-008        .github/previews/comment.py:27, through the time limit of its job
security-010        internal/adapter/outbound/vmprovider/provider.go:779

BROKEN
fault-handling-001, -002  internal/adapter/outbound/vmprovider/main_darwin.go:210 only writes a log line
fault-handling-003  internal/adapter/control/control.go:47 has no limit
fault-handling-004  internal/adapter/outbound/vendortool/homes.go:48 always waits 25 ms
fault-handling-005  internal/adapter/outbound/vmimage/fetch.go:81 tries again inside the attempts of internal/workflow/workload.go:35
fault-handling-011  internal/adapter/outbound/vmprovider/provider.go:232, which only tests reach (tbhb-dev/afakt#1222)
fault-handling-012  run-client-disconnects.md says what stops, and not why
fault-handling-014  25 of 55 fault pages list no test
fault-handling-017, -024  internal/adapter/outbound/vmprovider/lost.go:145 waits for a lock without a limit
fault-handling-018  internal/workflow/workload.go:47 has no limit of tries, no total time, and no fault
fault-handling-021  internal/adapter/outbound/vmimage/fetch.go:81 has neither number
fault-handling-022  internal/adapter/outbound/releasebundle/trust.go:49 takes the saved copy and links no decision
fault-handling-023  supervisor-hangs.md has neither a repair nor a reason
security-007        internal/adapter/inbound/httpapi/health.go:39 answers anyone
security-008        images/base-alpine/update-lock.sh:28 calls curl without a limit, and people run it by hand
security-009        internal/adapter/outbound/vendortool/homes.go:48 always waits 25 ms
security-012        security.yaml has no entry for the three above
security-011, vulnerabilities-001  Renovate looks every hour, but the author found no scheduled scan of the guest's kernel and system packages. The one for containerd (images/vm-base/containerd_osv_test.go) runs by hand

NOTHING ON MAIN TO JUDGE YET
fault-handling-007, -009  only tests call Retry, which reports these states
fault-handling-013, -015  there's no fault manager and no Detector
vulnerabilities-005  no accepted risk
vulnerabilities-006  no such scan in a pull request
vulnerabilities-009  the author found no entry that turns off an alert

NOT JUDGED
vulnerabilities-002, -003, -004, -007, -008  they need the issues and releases on GitHub, and this run may not read those in bulk
```

Issue: tbhb-dev/afakt#670
