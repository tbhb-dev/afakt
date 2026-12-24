---
base: main
---

# fix(rules/go): declare the memory of golangci-lint

## Why

Bazel assumed 250 MB for each lint action and started one for every job. One action used up to 2.4 GB, so linting filled the memory and swap of small build machines. [tbhb-dev/afakt#467](https://github.com/tbhb-dev/afakt/issues/467)

## Behavior change

Each lint action now reserves 0.15 MB of memory for each of its inputs: about 900 MB for a small package and 2.5 GB for the largest. Bazel starts another one only if it fits. The linters, their settings, and the reports are unchanged, and Bazel still uses cached reports.

## Decisions

- Chose a value for each input over one value, because memory follows the inputs. One value of 2.5 GB would run one action at a time on a small machine.
- Chose no declaration for processor cores, because no action used more than 1.03. The runner sets `GOMAXPROCS=1`.
- Chose a unit test of the function plus a source check that the action uses it. Neither Starlark nor a Bazel action query shows an action's `resource_set`.

## Needs human judgment

- Of the 241 targets, `store/sqlite` and its test use more than they reserve, up to 1,518 MB with 1,046 MB reserved. A factor that covers them would make the largest packages reserve 3.7 GB.
- The comparison with CI's settings still runs. This text gets both times.

## Risk

Small packages reserve about twice what they use, so a machine with little memory for its cores runs fewer at once. The measurement is from Linux only.

## Verification

At `dbf3b7fcc`, 76 of 76 tests pass in the lint rule's packages and the root lint, format, spelling, and license checks. The tests fail without the declaration, and with 250 MB. The size is 68 code lines, and no Go line changed.

Peak memory of the process tree, with golangci-lint's own cache empty:

```text
package                               inputs    peak  reserved
internal/cmd/release-list/factory      5,961  313 MB    894 MB
test of the outbound Markdown adapter    6,055  398 MB    908 MB
cmd/afakt                             16,804 2440 MB   2520 MB
```

All lint actions again, uncached, with 4,200 MB for actions:

```console
$ bazelisk test --modify_execution_info=GolangciLint=+no-cache --local_resources=memory=4200 //:golangci_lint_test
Executed 0 out of 1 test: 1 test passes.
```

```text
measured beside it: 334 lint actions in 57 minutes, at most 4 at once
peak memory: 2.8 GB for the lint actions, 6.1 GB with the Bazel server
```

Other actions without declared memory, for a later change:

```text
GoDeadcode   797 MB and about 3.5 cores, for the Go code in rules/go
Gobco        not measured
Gomutants    not measured; it can declare cores, but not memory
Astro build  1,614 MB (//docs:dist, in rules/astro)
```

Issue: tbhb-dev/afakt#467
