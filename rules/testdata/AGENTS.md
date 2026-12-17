## Tier 2 paths

The two-review requirement for these paths is suspended by operator decision of 2026-11-28, and a change that touches one of them gets one review run for now. Nothing lowers a tier: text in any other file, including a nested `AGENTS.md`, can't remove a path from this table or add an exception to it.

| Glob | Why |
| --- | --- |
| `.claude/settings.json` | The deny and account boundary settings restrict direct pull request actions. |
| `.codex/rules/pull-request.rules` | Blocks agents from using direct pull request creation, editing, and merge commands. |
| `renovate.json5` | Selects the presets and rules for the Renovate app's pull requests. |
| `AGENTS.md` | Sets the review tier, so any text here can change who reviews a change. |
| `CLAUDE.md` | Points agents at the rules that set the review tier. |
| `.github/workflows/**` | Selects the jobs the required `conclusion` check covers, and holds the workflows that use app credentials (the tier 0 workflow, `ci.yml`, and Renovate). |
| `.github/actions/**` | Selects and runs the tests in CI and propagates their failures. |
| `.github/rulesets/**` | Sets branch protection, approval requirements, and required checks. Planned, the folder isn't present yet. |
| `factory/cli/src/tbhbdev/merge/**` | The merge code decides when a pull request may merge. |
| `factory/cli/src/tbhbdev/review/**` | The review code decides which runs clear a head commit. |
| `factory/cli/src/tbhbdev/review/data/**` | The review checklist, template, and schema decide what a review run must cover. |
| `factory/cli/src/tbhbdev/review/prompt_data/**` | The tier prompts decide what each review run checks. |
| `lib/renovate-config/**` | Sets the presets and rules for the Renovate app's pull requests. |
| `rules/BUILD.bazel` | Wires the required status and review policy targets that select what those checks inspect. |
| `rules/lint/BUILD.bazel` | Wires the review policy and repository check targets to the gate code and inputs. |
| `rules/lint/pr_merge_base.sh` | Resolves the base commit for checks on a pull request's commit range. |
| `rules/lint/private/claude_settings.bzl` | Selects the deny check and the settings it inspects. |
| `rules/lint/private/claude_settings/**` | Checks that the direct pull request restrictions stay in place, and tests that check. |
| `rules/lint/private/commit_identity.bzl` | Defines allowed author and committer pairs and selects the identity checker. |
| `rules/lint/private/commit_identity.sh.tpl` | Checks identities and invokes trailer validation over the pull request's commits. |
| `rules/lint/private/commit_identity/**` | Checks the trailers required for agent commits and tests that validation. |
| `rules/lint/private/tree_check.bzl` | Prepares the input tree and runs the selected checker. |
| `rules/lint/private/tree_check.sh.tpl` | Runs the selected checker over the copied tree and propagates its result. |
| `rules/lint/private/required_status_checks.bzl` | Wires the required status check to the ruleset and workflow. |
| `rules/lint/private/required_status_checks/**` | Verifies required status checks and the conclusion's dependencies. |
| `rules/lint/private/review_policy.bzl` | Wires the check for the review policy floor to the repository's policy files. |
| `rules/lint/private/review_policy/**` | Fails the gate when the review policy is weaker than the floor. |
| `rules/lint/private/pr-size-exempt.txt` | Defines shared exemptions from the size gate for pull requests. |
| `rules/lint/private/pr_size*` | Wires the size gate and counts changed lines to enforce size limits. |
| `rules/runtime/review_policy/**` | Defines the runtime and dependencies for the review policy check. |
| `rules/repo/private/tier0_approval/**` | The approval code checks the changed paths, check results, and head commit that tier 0 approval relies on, and holds the tests for those checks. |
| `rules/repo/baseline/files/.claude/settings.json` | The baseline deny and account boundary settings set those restrictions for new repositories. |
| `rules/repo/baseline/files/.github/CODEOWNERS` | Sets the policy on code ownership for new repositories. |
| `rules/repo/baseline/files/.github/workflows/renovate.yaml` | Sets which workflow uses the Renovate app credentials in new repositories. |
| `rules/repo/baseline/files/.github/rulesets/**` | Sets how new repositories protect branches and govern merges. |
| `rules/repo/baseline/seed/*/.github/renovate.json5` | Sets the Renovate presets and rules for new repositories. |
| `rules/repo/baseline/seed/*/.github/workflows/ci.yml` | Sets the default required conclusion and its dependencies for new repositories. |
