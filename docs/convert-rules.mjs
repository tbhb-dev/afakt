// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Moves the Markdown standards to docs/src/rules, and proves that no rule gets lost on the way.
// The change that converts the last standard deletes this file and its test.
//   bazelisk run //docs:convert_rules -- convert TOPIC... | check | relate

import { execFileSync } from "node:child_process"
import { randomBytes } from "node:crypto"
import { existsSync, mkdirSync, readdirSync, readFileSync, rmSync, writeFileSync } from "node:fs"
import { basename, posix } from "node:path"
import gfm from "remark-gfm"
import remark from "remark-parse"
import { unified } from "unified"
import { Document, parse, parseDocument, stringify } from "yaml"

// The last commit of main where every standard was a Markdown page.
const BASE_COMMIT = "ec402d3b30660c11d6a9dbd4d7bcb32a1e324d96"

// Differences from the old rules that a pull request explained: ID, field, old value, new value, and why.
// `check` prints the values to put here. A changed row that came from main names its commit as the reason.
const AUTHORIZED = [
  ["bazel-005", "check", ".bazelrc", "", "bazel test applies the setting in this file"],
  ["bazel-010", "rule", "Run CI checks through `bazel test` under a hard timeout shorter than the job limit, and keep every other `run:` step of a workflow, except one `bazel build` or `bazel fetch` command, on the list in `.github/outside-bazel.yml`.", "Run CI checks through `bazel test`, and keep every other `run:` step of a workflow, except one `bazel build` or `bazel fetch` command, on the list in `.github/outside-bazel.yml`.", "split into bazel-011"],
  ["bazel-010", "reason", "Bazel caches test results and reports failures before the job ends.", "Bazel caches test results, so CI repeats only the checks that a change affects.", "split into bazel-011"],
  ["bazel-011", "added", "", "Run `bazel test` in CI under a hard timeout shorter than the job limit.", "split from bazel-010"],
  ["shell-003", "rule", "Pass `shellcheck` with `-o check-extra-masked-returns`, and explain each `shellcheck disable` comment.", "Pass `shellcheck` with `-o check-extra-masked-returns`.", "split into shell-009"],
  ["shell-009", "added", "", "Explain each `shellcheck disable` comment.", "split from shell-003"],
  ["shell-005", "rule", "Follow the [temporary file standard](docs/src/rules/engineering/temporary-files.yaml) and remove scratch files on exit.", "Remove scratch files on exit.", "temporary-files-001 has the other demand"],
  ["shell-005", "reason", "Scripts respect the caller’s scratch directory.", "Leftover scratch files fill the temporary directory and can leave stale data behind. For how to create them, see `temporary-files-001` in [Temporary files](docs/src/rules/engineering/temporary-files.yaml).", "gives the reason for the demand that stays"],
  ["configuration-001", "rule", "For a client, apply defaults, system file, user file, committed repository file, repository-local file, worktree file, environment, and changed flags in order. For a server or worker, apply only defaults, system file, user file, environment, and changed flags. Later layers win.", "For a client, apply defaults, system file, user file, committed repository file, repository-local file, worktree file, environment, and changed flags in order. Later layers win.", "split into configuration-031"],
  ["configuration-001", "reason", "Starting a service in a checkout must never let that checkout control the service.", "A person can tell which value applies, and a source closer to the command can replace a more general one.", "configuration-031 has the old reason"],
  ["configuration-001", "check", "precedence", "", "the golden file doesn't exist yet"],
  ["configuration-002", "check", "defaults", "", "the golden file doesn't exist yet"],
  ["configuration-003", "rule", "Read layer 2 from `SYS/afakt/config.toml`, where `SYS` is the first absolute entry in colon-separated `XDG_CONFIG_DIRS`, or `/etc/xdg` when none is absolute. On Linux, read all absolute entries from last to first so the first entry with a value for a key supplies its value. On macOS, read layer 2 from `/Library/Application Support/dev.afakt/config.toml`. On Windows, use `%ProgramData%\\afakt\\config.toml` instead. Keep service state in `%ProgramData%\\afakt\\state` and service logs in `%ProgramData%\\afakt\\logs`.", "Read layer 2 from `SYS/afakt/config.toml`, where `SYS` is the first absolute entry in colon-separated `XDG_CONFIG_DIRS`, or `/etc/xdg` when none is absolute. On Linux, read all absolute entries from last to first so the first entry with a value for a key supplies its value. On macOS, read layer 2 from `/Library/Application Support/dev.afakt/config.toml`. On Windows, use `%ProgramData%\\afakt\\config.toml` in the [known folder](docs/src/content/docs/knowledge/engineering/guides/configuration.md#windows-folders) instead.", "split into configuration-039, and links the paragraph on known folders, which is in the guide now"],
  ["configuration-003", "check", "system", "", "the golden file doesn't exist yet"],
  ["configuration-004", "rule", "Read layer 3 from `$XDG_CONFIG_HOME/afakt/config.toml`, or `$HOME/.config/afakt/config.toml` when `XDG_CONFIG_HOME` is unset, empty, or relative. On Linux, follow the [Linux directories](docs/src/content/docs/knowledge/engineering/guides/configuration.md#linux-directories) table. On macOS, read layer 3 from `~/Library/Application Support/dev.afakt/config.toml`. Default `storage.assets` to `~/Library/Application Support/dev.afakt/`. Keep the server's built-in database in `run/server.db` there. Only `AFAKT_STORAGE_ASSETS` moves that database, to `run/server.db` under the folder it names, and `storage.assets` in a file doesn't. Keep state in its `state/` subfolder, logs in `~/Library/Logs/dev.afakt/`, and the image cache in `~/Library/Caches/dev.afakt/`. Ignore `XDG_*` on macOS. Use `afakt/ID/control` under the temporary directory that macOS assigns to the user so local workload sockets fit the 103-byte path limit. On Windows, read `%APPDATA%\\afakt\\config.toml` instead and save contexts beside it. Use `%LOCALAPPDATA%\\afakt` for workload disks and other data, with `state`, `cache`, and `logs` beneath it. Use named pipes for local connections.", "Read layer 3 from `$XDG_CONFIG_HOME/afakt/config.toml`, or `$HOME/.config/afakt/config.toml` when `XDG_CONFIG_HOME` is unset, empty, or relative. On macOS, ignore `XDG_*` and read layer 3 from `~/Library/Application Support/dev.afakt/config.toml`. On Windows, read `%APPDATA%\\afakt\\config.toml` in the [known folder](docs/src/content/docs/knowledge/engineering/guides/configuration.md#windows-folders) instead.", "split into configuration-032, configuration-037, configuration-038, and links the paragraph on known folders, which is in the guide now. Changed on main in 6991d36d7 and 94b2c7b19, too"],
  ["configuration-004", "check", "user", "", "the golden file doesn't exist yet"],
  ["configuration-005", "rule", "Read layer 4 from `ROOT/.afakt/config.toml` and accept only keys explicitly marked safe for repository configuration.", "Accept in layer 4 only keys explicitly marked safe for repository configuration.", "split into configuration-033"],
  ["configuration-005", "check", "committed", "", "the golden file doesn't exist yet"],
  ["configuration-006", "check", "repository-local", "", "the golden file doesn't exist yet"],
  ["configuration-007", "check", "worktree", "", "the golden file doesn't exist yet"],
  ["configuration-008", "check", "environment", "", "the golden file doesn't exist yet"],
  ["configuration-009", "check", "flags", "", "the golden file doesn't exist yet"],
  ["configuration-010", "check", "discovery", "", "the golden file doesn't exist yet"],
  ["configuration-011", "check", "discovery", "", "the golden file doesn't exist yet"],
  ["configuration-012", "check", "discovery", "", "the golden file doesn't exist yet"],
  ["configuration-013", "rule", "When `AFAKT_CONFIG` is nonempty, use it to replace layers 2 to 6 for a client or layers 2 and 3 for a server or worker. Fail if the file specified by `AFAKT_CONFIG` is missing, unreadable, or invalid.", "When `AFAKT_CONFIG` is nonempty, use it to replace layers 2 to 6 for a client or layers 2 and 3 for a server or worker.", "split into configuration-035"],
  ["configuration-013", "check", "replacement", "", "the golden file doesn't exist yet"],
  ["configuration-014", "rule", "When `--no-user-config` or `AFAKT_NO_USER_CONFIG` is true, skip only the system and user files (layers 2 and 3) for clients, servers, and workers. A changed flag takes precedence over the variable.", "When `--no-user-config` or `AFAKT_NO_USER_CONFIG` is true, skip only the system and user files (layers 2 and 3) for clients, servers, and workers.", "split into configuration-036"],
  ["configuration-014", "check", "skip-user", "", "the golden file doesn't exist yet"],
  ["configuration-015", "check", "committed-secret", "", "the golden file doesn't exist yet"],
  ["configuration-016", "check", "file-binding", "", "the golden file doesn't exist yet"],
  ["configuration-017", "check", "replacement", "", "the golden file doesn't exist yet"],
  ["configuration-018", "check", "committed", "", "the golden file doesn't exist yet"],
  ["configuration-019", "check", "file-authority", "", "the golden file doesn't exist yet"],
  ["configuration-020", "check", "rejection", "", "the golden file doesn't exist yet"],
  ["configuration-021", "check", "merge", "", "the golden file doesn't exist yet"],
  ["configuration-022", "check", "origin", "", "the golden file doesn't exist yet"],
  ["configuration-023", "check", "show", "", "the golden file doesn't exist yet"],
  ["configuration-024", "check", "check", "", "the golden file doesn't exist yet"],
  ["configuration-025", "rule", "Load the configuration once per work command, and never for help or version.", "Load the configuration once per work command.", "split into configuration-034"],
  ["configuration-025", "check", "load-once", "", "the golden file doesn't exist yet"],
  ["configuration-026", "check", "registry lint test", "", "the lint test doesn't exist yet"],
  ["configuration-027", "check", "registry lint test", "", "the lint test doesn't exist yet"],
  ["configuration-028", "rule", "Accept a secret setting only as a path to a secret file or a store reference (`secret:NAME`). Never accept the secret itself in a configuration file. Linux servers often lack a system keychain, so they usually specify a secret file by path.", "Accept a secret setting only as a path to a secret file or a store reference (`secret:NAME`). Never accept the secret itself in a configuration file. Linux servers often lack a system keychain, so they can specify a secret file by path.", "Vale flags the adverb"],
  ["configuration-028", "check", "file-binding", "", "the golden file doesn't exist yet"],
  ["configuration-029", "check", "environment", "", "the golden file doesn't exist yet"],
  ["configuration-030", "check", "rejection", "", "the golden file doesn't exist yet"],
  ["configuration-031", "added", "", "For a server or worker, apply only defaults, system file, user file, environment, and changed flags in order. Later layers win.", "split from configuration-001"],
  ["configuration-032", "added", "", "On Linux, follow the [Linux directories](docs/src/content/docs/knowledge/engineering/guides/configuration.md#linux-directories) table.", "split from configuration-004"],
  ["configuration-033", "added", "", "Read layer 4 from `ROOT/.afakt/config.toml`.", "split from configuration-005"],
  ["configuration-034", "added", "", "Never load the configuration for help or version.", "split from configuration-025"],
  ["configuration-035", "added", "", "Fail if the file specified by `AFAKT_CONFIG` is missing, unreadable, or invalid.", "split from configuration-013"],
  ["configuration-036", "added", "", "Let a changed `--no-user-config` flag take precedence over `AFAKT_NO_USER_CONFIG`.", "split from configuration-014"],
  ["configuration-037", "added", "", "On macOS, default `storage.assets` to `~/Library/Application Support/dev.afakt/`. Keep the server's built-in database in `run/server.db` there. Only `AFAKT_STORAGE_ASSETS` moves that database, to `run/server.db` under the folder it names, and `storage.assets` in a file doesn't. Without `server.socket`, put the server's socket in `run/server.sock` in the default folder, which neither setting moves. Put the socket for supervisors, `link.sock`, beside the database, so that it moves with it. Keep state in its `state/` subfolder, logs in `~/Library/Logs/dev.afakt/`, and the image cache in `~/Library/Caches/dev.afakt/`. Ignore `XDG_*`. Use `afakt/ID/control` under the temporary directory that macOS assigns to the user so local workload sockets fit the 103-byte path limit.", "split from configuration-004"],
  ["configuration-038", "added", "", "On Windows, save contexts beside the user file. Use `%LOCALAPPDATA%\\afakt` in the [known folder](docs/src/content/docs/knowledge/engineering/guides/configuration.md#windows-folders) for workload disks and other data, with `state`, `cache`, and `logs` beneath it. Use named pipes for local connections.", "split from configuration-004"],
  ["configuration-039", "added", "", "On Windows, keep service state in `%ProgramData%\\afakt\\state` and service logs in `%ProgramData%\\afakt\\logs` in the [known folder](docs/src/content/docs/knowledge/engineering/guides/configuration.md#windows-folders).", "split from configuration-003"],
  ["database-013", "reason", "`timestamptz` stores an absolute instant. Values from different sessions compare correctly, as `time-001` requires. [Don't Do This](https://wiki.postgresql.org/wiki/Don't_Do_This)", "`timestamptz` stores an absolute instant. Values from different sessions compare as `time-001` requires. [Don't Do This](https://wiki.postgresql.org/wiki/Don't_Do_This)", "Vale flags the adverb"],
  ["database-038", "check", "review", "", "the program judges the whole rule"],
  ["database-054", "rule", "Give each AGE graph a lowercase `snake_case` name. The schema and label tables that AGE creates for a graph fall outside `database-002` to `database-027`.", "Give each Apache Graph Extension (AGE) graph a lowercase `snake_case` name. The schema and label tables that AGE creates for a graph fall outside `database-002` to `database-027`.", "spells out AGE, because Vale reads each field by itself"],
  ["database-054", "reason", "AGE names and shapes those tables itself, and a migration can't change them.", "The Apache Graph Extension (AGE) names and shapes those tables itself, and a migration can't change them.", "spells out AGE, because Vale reads each field by itself"],
  ["database-057", "rule", "If the rest of a numeric column's name leaves the unit unclear, end the name with an accepted suffix from the unit suffixes table below. Put the smallest named part last, as in `cost_estimate_usd_micros`, `size_bytes`, and `timeout_ms`. Never use a disallowed suffix from that table. For money storage, see `database-018`.", "If the rest of a numeric column's name leaves the unit unclear, end the name with an accepted suffix from the [unit suffixes](docs/src/content/docs/knowledge/engineering/guides/database.md#unit-suffixes) table. Put the smallest named part last, as in `cost_estimate_usd_micros`, `size_bytes`, and `timeout_ms`. Never use a disallowed suffix from that table. For money storage, see `database-018`.", "the table is in the guide now"],
  ["database-057", "reason", "A reader can tell which unit, currency, and scale a column uses without guessing between seconds and milliseconds, bits and bytes, or ratios and percentages.", "A reader can tell which unit, currency, and scale a column uses. Seconds don't look like milliseconds, bits don't look like bytes, and a ratio doesn't look like a percentage.", "Vale flags the list of three"],
  ["database-059", "reason", "Using one default unit avoids unnecessary conversions between duration columns, while keeping coarse settings readable.", "Using one default unit avoids unnecessary conversions between duration columns, and coarse settings are still easy to read.", "changed on main in cd438287a"],
  ["database-060", "rule", "Hold the server's lock on its database as a session advisory lock, over a direct connection without a connection pooler.", "Hold the server's lock on its database as a session advisory lock, over a direct connection that bypasses any connection pool.", "Vale doesn't know the word pooler"],
  ["database-060", "reason", "The lock has to live exactly as long as one server's session. This is an exception for session state like the one for migrations in `database-040`, and `database-043` covers only pooled connections.", "The lock has to start and end with one server's session. This is an exception for session state like the one for migrations in `database-040`, and `database-043` covers only pooled connections.", "Vale flags the adverb"],
  ["database-060", "check", "PgBouncer in CI", "", "the CI step is in the verification"],
  ["database-060", "check", "review", "", "the programs judge the whole rule"],
  ["dependencies-002", "rule", "Pin a GitHub Actions reference to a full commit hash with a version comment, and pin a container image by digest.", "Pin a GitHub Actions reference to a full commit hash.", "split into dependencies-023 and dependencies-024"],
  ["dependencies-002", "reason", "A moved tag or image can't change what a build runs.", "A moved tag can't change what a build runs.", "split into dependencies-023"],
  ["dependencies-003", "check", "renovate_grouping_test", "", "the target is //:renovate_test"],
  ["dependencies-003", "check", "lock_cooldown_test", "", "it tests uv on a sample, and the rule is about Renovate"],
  ["dependencies-004", "rule", "Open security updates at once, without the cooldown. Group Go module security updates and npm security updates by ecosystem, and open other security updates in individual pull requests.", "Open security updates at once, without the cooldown.", "split into dependencies-025"],
  ["dependencies-004", "check", "renovate_grouping_test", "", "the target is //:renovate_test"],
  ["dependencies-007", "check", "govulncheck_test", "", "it reads the rules module only, and it's tagged manual"],
  ["dependencies-007", "check", "pip_audit_test", "", "no target here uses it"],
  ["dependencies-009", "reason", "One person can stop. A second maintainer, an organization, or a large user can carry the code on. [OpenSSF](https://github.com/ossf/wg-best-practices-os-developers/blob/43f443af0ce43212ea37ce9b365060bc498def5a/docs/Concise-Guide-for-Evaluating-Open-Source-Software.md) asks for more than one maintainer, and [Russ Cox](https://research.swtch.com/deps) counts wide use as a hedge.", "One person can stop. A second maintainer, an organization, or a large user can continue the work on the code. [OpenSSF](https://github.com/ossf/wg-best-practices-os-developers/blob/43f443af0ce43212ea37ce9b365060bc498def5a/docs/Concise-Guide-for-Evaluating-Open-Source-Software.md) asks for more than one maintainer, and [Russ Cox](https://research.swtch.com/deps) counts wide use as a hedge.", "changed on main in cd438287a"],
  ["dependencies-010", "reason", "Nobody fixes an abandoned project. [Scorecard](https://github.com/ossf/scorecard/blob/c138c5e688a98b67da39a3bbd54c3289513d4f95/docs/checks.md#maintained) notes that a small utility may need no maintenance.", "Nobody fixes an abandoned project. [Scorecard](https://github.com/ossf/scorecard/blob/c138c5e688a98b67da39a3bbd54c3289513d4f95/docs/checks.md#maintained) notes that a small utility may not need any maintenance.", "changed on main in cd438287a"],
  ["dependencies-012", "reason", "Other users find faults before we do.", "Other users find faults first.", "changed on main in cd438287a"],
  ["dependencies-013", "rule", "Ship only code under Apache-2.0, a license on the [CNCF list](https://github.com/cncf/foundation/blob/92d14b725f0c0b7812ccc31c691bf158036593d7/policies-guidance/allowed-third-party-license-policy.md#approved-licenses-for-allowlist), MPL-2.0 if we don't change the code, or OFL-1.1 for a font. This includes the packages that a dependency brings along.", "Publish only code under Apache-2.0, a license on the [approved list in `cncf/foundation`](https://github.com/cncf/foundation/blob/92d14b725f0c0b7812ccc31c691bf158036593d7/policies-guidance/allowed-third-party-license-policy.md#approved-licenses-for-allowlist), the Mozilla Public License 2.0 if afakt doesn't change the code, or the SIL Open Font License 1.1 for a font. This includes the packages that a dependency brings along.", "changed on main in cd438287a, and spells out the abbreviations for Vale"],
  ["dependencies-013", "reason", "These licenses let us publish the programs and keep our own code under Apache-2.0.", "These licenses let afakt publish the programs and still license its own code under Apache-2.0.", "changed on main in cd438287a"],
  ["dependencies-014", "rule", "Take a version with no known open vulnerability in the code that we use.", "Take a version with no known open vulnerability in the code that afakt uses.", "changed on main in cd438287a"],
  ["dependencies-014", "reason", "Attackers read the same [advisories](https://osv.dev/) as we do.", "Attackers read the [advisories](https://osv.dev/) too.", "changed on main in cd438287a"],
  ["dependencies-014", "check", "with the version looked up in OSV", "", "the inspection asks for the lookup"],
  ["dependencies-016", "reason", "[Tests on each change](https://github.com/ossf/scorecard/blob/c138c5e688a98b67da39a3bbd54c3289513d4f95/docs/checks.md#ci-tests) catch a fault before a release carries it to us.", "[Tests on each change](https://github.com/ossf/scorecard/blob/c138c5e688a98b67da39a3bbd54c3289513d4f95/docs/checks.md#ci-tests) catch a fault before a release brings it to afakt.", "changed on main in cd438287a"],
  ["dependencies-017", "reason", "A release is a point that its makers chose, with notes and a number that scanners know.", "A release is a point that its makers chose. It has notes and a number that scanners know.", "changed on main in cd438287a"],
  ["dependencies-019", "rule", "For secrets, cryptography, or hostile input, read the source of what we call at the version that we take, and say in the pull request what it showed.", "For secrets, cryptography, or hostile input, read the source of what afakt calls at the version that it takes, and say in the pull request what it showed.", "changed on main in cd438287a"],
  ["dependencies-020", "rule", "State in the pull request how many packages and lines the dependency brings along, beside the lines of our own that it replaces.", "State in the pull request the number of packages and lines that the dependency brings along, beside the lines of afakt's own code that it replaces.", "changed on main in cd438287a, and says the number of for Vale"],
  ["dependencies-020", "reason", "A large library in place of a few lines costs more to review and update than it saves. [Chromium](https://chromium.googlesource.com/chromium/src/+/010c81f6209fb247ac6cc57e9e47d495539331aa/docs/adding_to_third_party.md) asks for the weight too.", "A large library in place of a short function costs more to review and update than it saves. [Chromium](https://chromium.googlesource.com/chromium/src/+/010c81f6209fb247ac6cc57e9e47d495539331aa/docs/adding_to_third_party.md) asks for the weight too.", "without the words that Vale refuses"],
  ["dependencies-021", "rule", "Import a dependency only where the import rules list it: in the adapter or driver that wraps it, or in the code written in it if it is a framework, such as Cobra or React.", "Import a dependency only where the import rules list it. That's the adapter or driver that wraps it, or for a framework such as Cobra or React, the code that builds on it.", "changed on main in cd438287a, and in two sentences for Vale"],
  ["dependencies-022", "rule", "Check a dependency against this page again when its project is archived, changes owner, ends the release line that we use, or goes a year without a release.", "Check a dependency against this page again when its owner archives the project or hands it over, when the release line that afakt uses ends, or when a year goes by without a release.", "changed on main in cd438287a, and in the active voice for Vale"],
  ["dependencies-022", "reason", "A good choice can turn bad while our code stays the same.", "A good choice can turn bad while afakt's code stays the same.", "changed on main in cd438287a"],
  ["dependencies-023", "added", "", "Pin a container image by digest.", "split from dependencies-002"],
  ["dependencies-024", "added", "", "Put a version comment beside the commit hash of a GitHub Actions reference.", "split from dependencies-002"],
  ["dependencies-025", "added", "", "Group Go module security updates and npm security updates by ecosystem, and open other security updates in individual pull requests.", "split from dependencies-004"],
  ["errors-and-exit-codes-007", "rule", "Write the error line once, at the process boundary, and let only `main` exit.", "Let only `main` exit.", "split into errors-and-exit-codes-009"],
  ["errors-and-exit-codes-007", "reason", "A failure isn't reported twice, and library code can't stop the process.", "Library code can't stop the process.", "split into errors-and-exit-codes-009"],
  ["errors-and-exit-codes-007", "check", "golangci_lint_test", "", "forbidigo only forbids time.Now, and cmdutil_test finds os.Exit in a command"],
  ["errors-and-exit-codes-009", "added", "", "Write the error line once, at the process boundary.", "split from errors-and-exit-codes-007"],
  ["errors-and-exit-codes-010", "added", "", "Cite in the pull request the fixture for each failure that a changed command documents.", "the old page demanded it under How it's checked"],
  ["fault-handling-008", "rule", "After giving up, keep checking at a slow, fixed interval whether the condition has ended. For a cleanup that has to finish, the check is another try.", "After giving up, keep checking at a slow, fixed interval whether the condition has ended. For a cleanup that has to finish, each check is one try, with a time limit.", "changed on main in c05f3bf48"],
  ["fault-handling-024", "added", "", "Give each wait a limit, and a short fixed text that says what it waits for.", "changed on main in c05f3bf48"],
  ["go-boundaries-003", "rule", "Forbid domain packages from importing `flag`, `os/exec`, `net`, `net/http`, command-line tool frameworks (Cobra, `pflag`), configuration loaders (`koanf`), or UI libraries (Charm), and forbid direct filesystem or process calls in command leaves.", "Forbid domain packages from importing `flag`, `os/exec`, `net`, `net/http`, command-line tool frameworks (Cobra, `pflag`), configuration loaders (`koanf`), or UI libraries (Charm).", "split into go-boundaries-008"],
  ["go-boundaries-003", "reason", "Keeping I/O and framework imports out of domain and leaf packages preserves pure, testable logic.", "Keeping I/O and framework imports out of domain packages preserves pure, testable logic.", "split into go-boundaries-008"],
  ["go-boundaries-006", "rule", "Maintain a `.go-arch-lint.yml` (`version: 3`, `depOnAnyVendor: false`, `deepScan: false`) in every Go module, classifying every production package, vendor root, and test helper as its own component with explicit `mayDependOn` and `canUse` lists, and include all Go targets in `go_arch_lint_test`'s `srcs`.", "In the `.go-arch-lint.yml` of every Go module, classify every production package, vendor root, and test helper as its own component with explicit `mayDependOn` and `canUse` lists.", "split into go-boundaries-010"],
  ["go-boundaries-006", "reason", "Unclassified packages or implicit vendor access would bypass boundary enforcement.", "Unclassified packages would bypass boundary enforcement.", "split into go-boundaries-010"],
  ["go-boundaries-007", "rule", "Place package fakes in `<pkg>/<pkg>test` beside the package under test, shared test harnesses in a shared test package (or the domain module's own test package), and binary integration tests in `test/e2e`. Mark test-helper targets `testonly = True` in Bazel and forbid production code from importing test helpers.", "Forbid production code from importing test helpers.", "split into go-boundaries-009"],
  ["go-boundaries-007", "reason", "Isolating fakes prevents harnesses and fixtures from leaking into production binaries.", "Test harnesses and fixtures stay out of production binaries.", "split into go-boundaries-009"],
  ["go-boundaries-007", "check", "testonly", "", "bazel build runs this analysis"],
  ["go-boundaries-007", "check", "golangci_lint_test", "", "bazel build refuses the same import first"],
  ["go-boundaries-007", "check", "go_arch_lint_test", "", "it can't tell a test from production code"],
  ["go-boundaries-008", "added", "", "Forbid direct filesystem or process calls in command leaves.", "split from go-boundaries-003"],
  ["go-boundaries-009", "added", "", "Place package fakes in `<pkg>/<pkg>test` beside the package under test, shared test harnesses in a shared test package (or the domain module's own test package), and binary integration tests in `test/e2e`. Mark test-helper targets `testonly = True` in Bazel.", "split from go-boundaries-007"],
  ["go-boundaries-010", "added", "", "Maintain a `.go-arch-lint.yml` (`version: 3`, `depOnAnyVendor: false`, `deepScan: false`) in every Go module, and include all Go targets in `go_arch_lint_test`'s `srcs`.", "split from go-boundaries-006"],
  ["go-cli-006", "rule", "Copy into a command's options only the factory fields that the command uses, and pass domain code values instead of the factory.", "Pass domain code values instead of the factory.", "split into go-cli-011"],
  ["go-cli-006", "reason", "The options show a command's dependencies, and domain code has no import of the command layer.", "Domain code has no import of the command layer.", "split into go-cli-011"],
  ["go-cli-008", "rule", "Return errors from the runner to the shared exit function in `internal/cmdutil`, and call `os.Exit` and `fmt.Print*` from no command.", "Call `os.Exit` and `fmt.Print*` from no command.", "split into go-cli-012"],
  ["go-cli-008", "reason", "One function maps each error to its exit class and writes each diagnostic once.", "One function writes each diagnostic once.", "split into go-cli-012"],
  ["go-cli-009", "check", "docs/src/rules/engineering/go/testing.yaml", "", "the verification says what the linked section said"],
  ["go-cli-010", "rule", "Put each binary's tree in `internal/cmd/<binary>/`, with its entry in `<binary>/`, its root in `root/`, its factory type in `factory/`, and one directory per command below them that mirrors the command path. Give each command directory the command word as typed, and give its package that word without hyphens.", "Put each binary's tree in `internal/cmd/<binary>/`. Its entry is in `<binary>/`, its root is in `root/`, and its factory type is in `factory/`. Below them, one directory per command mirrors the command path. Give each command directory the command word as typed.", "split into go-cli-013"],
  ["go-cli-010", "reason", "A reader finds a command's code from its path, and a check can match each package to its directory.", "A reader finds a command's code from its path.", "split into go-cli-013"],
  ["go-cli-011", "added", "", "Copy into a command's options only the factory fields that the command uses.", "split from go-cli-006"],
  ["go-cli-012", "added", "", "Return errors from the runner to the shared exit function in `internal/cmdutil`.", "split from go-cli-008"],
  ["go-cli-013", "added", "", "Give each command's package its command word without hyphens.", "split from go-cli-010"],
  ["go-002", "rule", "Return wrapped errors with `%w` or structured error types carrying code, message, fix hint, and exit class, and call `os.Exit` from `main` alone.", "Return wrapped errors with `%w` or structured error types carrying code, message, fix hint, and exit class.", "split into go-013"],
  ["go-002", "reason", "Preserving causes and exit classes lets callers act on failures without stopping tests or libraries.", "Preserving causes and exit classes lets callers act on failures.", "split into go-013"],
  ["go-002", "check", "//:nogo", "", "none of its analyzers looks at how code returns an error"],
  ["go-004", "rule", "Use the repository's pinned Go toolchain, `golangci-lint` formatters (`gci`, `gofumpt`, `goimports`, `golines` with max line length 120), and `go.mod` / `go.sum` pins.", "Format Go code with the `golangci-lint` formatters (`gci`, `gofumpt`, `goimports`, `golines` with max line length 120).", "split into go-014"],
  ["go-004", "reason", "Pinned toolchains and formatters make builds reproducible and diffs free of style noise.", "Pinned formatters keep diffs free of style noise.", "split into go-014"],
  ["go-004", "check", "golangci_fmt", "", "golangci_lint_test runs the same formatters"],
  ["go-004", "check", "go_mod_tidy_test", "", "go-014 has the demand and cites it"],
  ["go-004", "check", "go_mod_scan_test", "", "it runs on the rules module only, and go-014 has the demand"],
  ["go-006", "rule", "Pass `golangci-lint` (default-all configuration), `govet` (`enable-all` with strict shadowing), root `nogo` (`vet = True`), and `go_deadcode_test` on every Go module. Apply the [Go security standard](docs/src/rules/engineering/go/security.yaml) to vulnerability scans.", "Pass `golangci-lint` (default-all configuration), `govet` (`enable-all` with strict shadowing), root `nogo` (`vet = True`), and `go_deadcode_test` on every Go module.", "go-security-009 has the demand for vulnerability scans"],
  ["go-006", "reason", "Static analysis, dead-code elimination, and vulnerability scanning catch defects before review.", "Static analysis and the removal of dead code catch defects before review.", "go-security-009 has the demand for vulnerability scans"],
  ["go-006", "check", "//:nogo", "", "cited as bazel build, which runs it"],
  ["go-006", "check", "go_deadcode_test", "", "cited as the rules module's deadcode_test, the only one on this repository's code"],
  ["go-008", "rule", "Cap each pull request at 400 added code lines and 1,500 added raw lines, and mark `go.sum` and generated files as `linguist-generated`. Paths with `-pr-size` in the `.gitattributes` file on `main` don't count. The check trusts `linguist-generated` from the pull request itself. For that reason, a reviewer checks each new use.", "Cap each pull request at 400 added code lines and 1,500 added raw lines. Paths with `-pr-size` in the `.gitattributes` file on `main` don't count.", "split into go-015"],
  ["go-012", "check", "golangci_lint_test", "", "goheader has no template here, so it checks nothing"],
  ["go-013", "added", "", "Call `os.Exit` from `main` alone.", "split from go-002"],
  ["go-014", "added", "", "Use the repository's pinned Go toolchain and `go.mod` / `go.sum` pins.", "split from go-004"],
  ["go-015", "added", "", "Mark `go.sum` and generated files as `linguist-generated`. The size check trusts `linguist-generated` from the pull request itself. For that reason, a reviewer checks each new use.", "split from go-008"],
  ["go-layout-005", "check", "go_arch_lint_test", "", "it passes although three programs call other packages"],
  ["go-layout-011", "added", "", "Put Go code that's only for some operating systems in `internal/driver/{linux,macos,windows}`, and have every other package call `internal/driver/<concern>` or its `host` package, which picks the driver at build time.", "changed on main in b4473bb53"],
  ["go-observability-009", "check", "each service's test against a receiver fixture", "", "the inspection asks for the test"],
  ["go-security-001", "rule", "Don't write a credential or key as a Go literal, including in tests. Read it through an injected resolver at the adapter that uses it.", "Don't write a credential or key as a Go literal, including in tests.", "split into go-security-011"],
  ["go-security-003", "reason", "A bounded, typed decode rejects malformed or oversized input before any policy runs.", "A bounded, typed decode rejects input that's malformed or too large before any policy runs.", "changed on main in cd438287a"],
  ["go-security-004", "check", "golangci_lint_test", "", "gosec reports each path from a variable, so it can't tell which ones to trust"],
  ["go-security-007", "rule", "Give each outbound client a total timeout, Transport Layer Security (TLS) 1.2 or later, a fixed destination, and explicit redirect and proxy settings.", "Give each outbound client Transport Layer Security (TLS) 1.2 or later.", "split into go-security-012"],
  ["go-security-007", "reason", "A stalled or redirected call can't reach a host the caller didn't choose.", "An older protocol can't keep a call private from others on the network.", "split into go-security-012"],
  ["go-security-009", "check", "both tests where declared", "", "the inspection asks for both tests"],
  ["go-security-010", "rule", "Don't import cryptographic building blocks (`crypto/aes`, `crypto/cipher`, `crypto/des`, `crypto/rc4`, `crypto/md5`, `crypto/sha1`, `crypto/hmac`, `crypto/hkdf`, `crypto/pbkdf2`, `crypto/rsa`, `crypto/dsa`, `crypto/ecdsa`, `crypto/ecdh`, `crypto/elliptic`, `crypto/ed25519`, `crypto/mlkem`, `golang.org/x/crypto`, `encoding/asn1`), `C`, or `unsafe` outside tests. Use a maintained library, or add the package to the list in `.golangci.yml` with a reason. `crypto/rand`, `crypto/sha256`, `crypto/tls`, and `crypto/x509` remain free for random names, checksums, and TLS configuration.", "Don't import cryptographic building blocks (`crypto/aes`, `crypto/cipher`, `crypto/des`, `crypto/rc4`, `crypto/md5`, `crypto/sha1`, `crypto/hmac`, `crypto/hkdf`, `crypto/pbkdf2`, `crypto/rsa`, `crypto/dsa`, `crypto/ecdsa`, `crypto/ecdh`, `crypto/elliptic`, `crypto/ed25519`, `crypto/mlkem`, `golang.org/x/crypto`, `encoding/asn1`), `C`, or `unsafe` outside tests. Use a maintained library, or add the package to the list in `.golangci.yml` with a reason. `crypto/rand`, `crypto/sha256`, `crypto/tls`, and `crypto/x509` remain free for random names, checksums, and the configuration of Transport Layer Security (TLS).", "spells out TLS, because Vale reads each rule by itself"],
  ["go-security-010", "check", "golangci_lint_test", "", "crypto_imports_test reads the same list, and for every platform"],
  ["go-security-011", "added", "", "Read a credential or key through an injected resolver at the adapter that uses it.", "split from go-security-001"],
  ["go-security-012", "added", "", "Give each outbound client a total timeout, a fixed destination, and explicit redirect and proxy settings.", "split from go-security-007"],
  ["go-testing-001", "check", "docs/src/content/docs/knowledge/engineering/guides/go-testing.md#property-record-review", "", "the verification says what the section said"],
  ["go-testing-002", "check", "docs/src/content/docs/knowledge/engineering/guides/go-testing.md#safety-property-check", "", "the verification says what the section said"],
  ["go-testing-003", "check", "docs/src/content/docs/knowledge/engineering/guides/go-testing.md#bounded-liveness-check", "", "the verification says what the section said"],
  ["go-testing-004", "check", "docs/src/content/docs/knowledge/engineering/guides/go-testing.md#model-liveness-check", "", "the verification says what the section said"],
  ["go-testing-005", "check", "docs/src/content/docs/knowledge/engineering/guides/go-testing.md#go-test-checks", "", "the verification says what the section said"],
  ["go-testing-006", "check", "docs/src/content/docs/knowledge/engineering/guides/go-testing.md#go-test-checks", "", "the verification says what the section said"],
  ["go-testing-007", "check", "docs/src/content/docs/knowledge/engineering/guides/go-testing.md#go-test-checks", "", "the verification says what the section said"],
  ["go-testing-008", "rule", "Keep condition coverage at 100% in `internal/domain`: tests of each package exercise both outcomes of each of its conditions. Run branch and condition coverage for other production packages whose tests can run without executable `runfiles`.", "Keep condition coverage at 100% in `internal/domain`: tests of each package exercise both outcomes of each of its conditions.", "split into go-testing-026"],
  ["go-testing-008", "check", "docs/src/content/docs/knowledge/engineering/guides/go-testing.md#domain-coverage-check", "", "the verification says what the section said"],
  ["go-testing-008", "check", "internal/domain", "", "names the folder and not a check"],
  ["go-testing-008", "check", "review", "", "go-testing-026 has the part for a reviewer"],
  ["go-testing-009", "check", "docs/src/content/docs/knowledge/engineering/guides/go-testing.md#linked-binary-check", "", "the verification says what the section said"],
  ["go-testing-010", "check", "docs/src/content/docs/knowledge/engineering/guides/go-testing.md#trace-replay-check", "", "the verification says what the section said"],
  ["go-testing-012", "check", "docs/src/content/docs/knowledge/engineering/guides/go-testing.md#real-boundary-check", "", "the verification says what the section said"],
  ["go-testing-013", "check", "docs/src/content/docs/knowledge/engineering/guides/go-testing.md#real-boundary-check", "", "the verification says what the section said"],
  ["go-testing-016", "check", "docs/src/content/docs/knowledge/engineering/guides/go-testing.md#shared-fake-check", "", "the verification says what the section said"],
  ["go-testing-019", "check", "docs/src/content/docs/knowledge/engineering/guides/go-testing.md#generated-fake-check", "", "the verification says what the section said"],
  ["go-testing-020", "check", "docs/src/content/docs/knowledge/engineering/guides/go-testing.md#virtual-time-check", "", "the verification says what the section said"],
  ["go-testing-021", "check", "docs/src/content/docs/knowledge/engineering/guides/go-testing.md#virtual-time-check", "", "the verification says what the section said"],
  ["go-testing-022", "check", "docs/src/content/docs/knowledge/engineering/guides/go-testing.md#real-boundary-check", "", "the verification says what the section said"],
  ["go-testing-025", "rule", "Run at least 80% of the changed lines that can run in a test, where a change has ten or more. Mark a package that runs only in a VM once, in `.gitattributes`, with `-pr-coverage` and the reason. Leave out code that only a child process can run with `//coverage:ignore REASON`, never under `internal/domain`.", "Run at least 80% of the changed lines that can run in a test, where a change has ten or more.", "split into go-testing-027"],
  ["go-testing-025", "check", "docs/src/content/docs/knowledge/engineering/guides/go-testing.md#changed-line-coverage", "", "the verification says what the section said"],
  ["go-testing-026", "added", "", "Run branch and condition coverage for production packages outside `internal/domain` whose tests can run without executable `runfiles`.", "split from go-testing-008"],
  ["go-testing-027", "added", "", "Mark a package that runs only in a VM once, in `.gitattributes`, with `-pr-coverage` and the reason. Leave out code that only a child process can run with `//coverage:ignore REASON`, never under `internal/domain`.", "split from go-testing-025"],
  ["observability-003", "rule", "Send traces, metrics, and logs as OTLP to a collector, on [the path for the source](docs/src/content/docs/knowledge/engineering/architecture/observability/index.md#the-path-from-each-source). A program without such a path uses the loopback address (port 4318 for HTTP, port 4317 for gRPC). The collector routes each signal to its backend.", "Send traces, metrics, and logs over the OpenTelemetry Protocol (OTLP) to a collector, on [the path for the source](docs/src/content/docs/knowledge/engineering/architecture/observability/index.md#the-path-from-each-source). A program without such a path uses the loopback address (port 4318 for HTTP, port 4317 for gRPC). The collector routes each signal to its backend.", "spells out OTLP, because Vale reads each rule by itself"],
  ["observability-009", "check", "delete_key", "", "no collector configuration here has these statements"],
  ["observability-009", "check", "which drop session identifiers from metric data points", "", "no collector configuration here has these statements"],
  ["markdown-links-001", "check", "review", "", "programs judge the whole rule"],
  ["python-boundaries-008", "check", "review", "", "programs judge the whole rule"],
  ["python-004", "rule", "Pass `ruff` with `select = [\"ALL\"]` and a line length of 88, and justify each ignored rule in a comment.", "Pass `ruff` with `select = [\"ALL\"]` and a line length of 88.", "split into python-017"],
  ["python-005", "check", "review", "", "programs judge the whole rule"],
  ["python-008", "rule", "Pass `bandit`, give each `nosec` comment the rule IDs it silences, and follow the [Python security standard](docs/src/rules/engineering/python/security.yaml) for `pip-audit`.", "Pass `bandit`.", "split into python-018, and python-security-010 has the demand for pip-audit"],
  ["python-008", "reason", "Security findings in code and dependencies surface before merge.", "Security findings in code surface before merge.", "python-security-010 has the demand for dependencies"],
  ["python-009", "rule", "Respect the `import-linter` layer and forbidden-import contracts, and fix a refused import by changing the design, not by adding an ignored import.", "Respect the `import-linter` layer and forbidden-import contracts.", "python-boundaries-002 has the demand to change the design"],
  ["python-012", "reason", "Unit tests run quickly and give the same result each time.", "Unit tests are fast and give the same result each time.", "changed on main in cd438287a"],
  ["python-013", "rule", "Start an external program from a list of arguments and with a timeout, never with `shell=True`, and prefer a shared subprocess helper over a direct `subprocess` call.", "Start an external program from a list of arguments, never with `shell=True`.", "python-security-001 has the demands for a timeout and a shared helper"],
  ["python-013", "reason", "A list of arguments prevents shell injection, and a timeout stops a hung child from hanging the tool.", "A list of arguments prevents shell injection.", "python-security-001 has the demand for a timeout"],
  ["python-015", "rule", "Keep branch coverage of `src` at 100%, and justify each exclusion in a comment.", "Keep branch coverage of `src` at 100%.", "split into python-019"],
  ["python-017", "added", "", "Justify each ignored `ruff` rule in a comment.", "split from python-004"],
  ["python-018", "added", "", "Give each `nosec` comment the rule IDs it silences.", "split from python-008"],
  ["python-019", "added", "", "Justify each coverage exclusion in a comment.", "split from python-015"],
  ["python-security-001", "rule", "Start a child process from an argument list with a timeout, through a shared subprocess helper.", "Start a child process with a timeout, through a shared subprocess helper.", "python-013 has the demand for an argument list"],
  ["python-security-001", "reason", "A list prevents shell injection, and a timeout stops a hung child.", "A timeout stops a hung child.", "python-013 has the demand for an argument list"],
  ["python-security-005", "rule", "Read each secret from the secret store at the point of use, and never write one to a log, a span, an error message, or a file in the repository.", "Read each secret from the secret store at the point of use, and keep it out of logs, spans, and error messages.", "security-001 has the demand for files in the repository"],
  ["releases-and-versioning-001", "check", "the release workflow's commit verification", "", "the release workflow has no such step, and the ruleset of main does this"],
  ["releases-and-versioning-003", "rule", "Report an unstamped build as `dev` and `unknown`, and never run Git at startup to find the version.", "Report an unstamped build as `dev` and `unknown`.", "split into releases-and-versioning-009"],
  ["releases-and-versioning-003", "reason", "A local build can't claim a release identity, and startup avoids a Git process.", "A local build can't claim a release identity.", "split into releases-and-versioning-009"],
  ["releases-and-versioning-004", "rule", "Tag each published module with an annotated tag in the form `<module-path>/vMAJOR.MINOR.PATCH` on a commit on main, and serialize tag writes for each prefix.", "Tag each published module with an annotated tag in the form `<module-path>/vMAJOR.MINOR.PATCH` on a commit on main.", "split into releases-and-versioning-010"],
  ["releases-and-versioning-005", "rule", "Never move or delete a published tag. Reuse a tag only when it peels to the same commit.", "Never move or delete a published tag.", "split into releases-and-versioning-011"],
  ["releases-and-versioning-005", "check", "Tag rulesets", "", "GitHub has no ruleset for tags of this repository"],
  ["releases-and-versioning-009", "added", "", "Never run Git at startup to find the version.", "split from releases-and-versioning-003"],
  ["releases-and-versioning-010", "added", "", "Serialize tag writes for each module prefix.", "split from releases-and-versioning-004"],
  ["releases-and-versioning-011", "added", "", "Reuse a tag only when it peels to the same commit.", "split from releases-and-versioning-005"],
  ["security-001", "rule", "Store a credential as a reference (a secret file path or a `secret:NAME` store reference), never as its value, in source, configuration, fixtures, logs, and documentation.", "Store a credential as a reference (a path to a secret file or a `secret:NAME` store reference), never as its value, in source, configuration, fixtures, logs, and documentation.", "changed on main in cd438287a"],
  ["shell-008", "rule", "Make an operator script that changes a host safe to run twice, and print each change it makes.", "Make an operator script that changes a host safe to run twice.", "split into shell-010"],
  ["shell-008", "reason", "A rerun after a partial failure repairs the host, and the operator can see what changed.", "A rerun after a partial failure repairs the host.", "split into shell-010"],
  ["shell-010", "added", "", "Print each change that an operator script makes to a host.", "split from shell-008"],
  ["standards-001", "rule", "Use the six section headings on this page in the same order.", "Use the six standard section headings (Purpose, Scope, Rules, How it's checked, Exceptions, Related) in the same order on any Markdown standard page.", "the page with the headings is gone"],
  ["standards-001", "check", "review", "", "programs judge the whole rule"],
  ["standards-002", "rule", "Assign each rule a unique ID in the form `<standard-id>-NNN`, where `NNN` is a three-digit number.", "Assign each rule a unique ID in the form `<topic>-NNN`, where `<topic>` is the file's path below its area with hyphens and `NNN` is a three-digit number.", "a rules file has no standard ID"],
  ["standards-003", "check", "@afakt_rules//docs:pytest_test", "", "it tests the checker on samples, and standards_docs_test runs the checker on the pages"],
  ["standards-005", "check", "review", "", "programs judge the whole rule"],
  ["standards-007", "rule", "Identify the check or review that verifies each rule in its `enforced_by` field.", "Identify how each rule is verified in its `verification` list: cite the program that checks it, or state what a reviewer inspects.", "a rules file has a verification list"],
  ["standards-007", "check", "@afakt_rules//docs:pytest_test", "", "it tests the checker on samples, and standards_docs_test runs the checker on the pages"],
  ["standards-008", "check", "@afakt_rules//docs:pytest_test", "", "it tests the checker on samples, and standards_docs_test runs the checker on the pages"],
  ["standards-009", "added", "", "Split a rule that needs both a program and an inspection, unless the two judge one demand.", "the operator's decision that one way to verify a rule is the norm"],
  ["time-005", "rule", "Take the current time as a parameter or an injected clock in domain code, and read the system clock only at the edge of the program.", "Take the current time as a parameter or an injected clock in domain code.", "split into time-009"],
  ["time-009", "added", "", "Read the system clock only at the edge of the program.", "split from time-005"],
  ["typescript-007", "check", "eslint_test", "", "it runs only on examples"],
  ["typescript-008", "check", "eslint_test", "", "it runs only on examples, and the inspection asks for it"],
  ["typescript-009", "check", "biome_test", "", "the only one over TypeScript here has the formatter off, and the inspection asks for it"],
  ["typescript-010", "check", "eslint_test", "", "it runs only on examples"],
  ["typescript-011", "check", "eslint_test", "", "it runs only on examples"],
  ["typescript-012", "check", "eslint_test", "", "it runs only on examples"],
  ["typescript-boundaries-001", "check", "depcruise_test", "", "it runs only on examples, and the inspection asks for it"],
  ["typescript-boundaries-002", "check", "depcruise_test", "", "it runs only on examples, and the inspection asks for it"],
  ["typescript-boundaries-003", "check", "depcruise_test", "", "it runs only on examples, and the inspection asks for it"],
  ["typescript-boundaries-006", "check", "knip_test", "", "it runs only on examples, and the inspection asks for it"],
  ["typescript-boundaries-007", "check", "schema_diff_test", "", "it doesn't exist here, and typescript-testing-014 asks for it"],
  ["typescript-boundaries-009", "rule", "Give each module one reason to change and export the smallest set of names its callers use.", "Export from each module the smallest set of names its callers use.", "split into typescript-boundaries-010"],
  ["typescript-boundaries-009", "check", "knip_test", "", "it runs only on examples"],
  ["typescript-boundaries-010", "added", "", "Give each module one reason to change.", "split from typescript-boundaries-009"],
  ["typescript-layout-005", "check", "tsc_test", "", "it runs only on examples, and the inspection asks for it"],
  ["typescript-layout-008", "check", "npm_link_all_packages", "", "cited as bazel build, which runs it"],
  ["typescript-layout-010", "check", "pnpm_audit_test", "", "it reads only the lock of an example, and the inspection asks for it"],
  ["typescript-observability-001", "check", "tsc_test", "", "no Worker here has one"],
  ["typescript-observability-001", "check", "vitest_test", "", "no Worker here has one"],
  ["typescript-observability-002", "check", "tsc_test", "", "no Worker here has one"],
  ["typescript-observability-004", "check", "vitest_test", "", "no code here has such a test, and the inspection asks for it"],
  ["typescript-observability-005", "check", "vitest_test", "", "no code here has such a test, and the inspection asks for it"],
  ["typescript-observability-006", "check", "vitest_test", "", "no code here has such a test, and the inspection asks for it"],
  ["typescript-security-003", "check", "vitest_test", "", "no code here has such a test, and the inspection asks for it"],
  ["typescript-security-004", "check", "vitest_test", "", "no code here has such a test, and the inspection asks for it"],
  ["typescript-security-005", "check", "vitest_test", "", "no code here has such a test, and the inspection asks for it"],
  ["typescript-security-006", "check", "eslint_test", "", "it runs only on examples"],
  ["typescript-security-009", "check", "vitest_test", "", "no code here has such a test, and the inspection asks for it"],
  ["typescript-security-010", "check", "vitest_test", "", "no code here has such a test, and the inspection asks for it"],
  ["typescript-service-001", "check", "tsc_test", "", "it passes without `satisfies`"],
  ["typescript-service-002", "check", "tsc_test", "", "no Worker here has one"],
  ["typescript-service-004", "check", "bundles_test", "", "it doesn't exist here, and the inspection asks for one"],
  ["typescript-service-005", "check", "worker_types_test", "", "it doesn't exist here, and the inspection asks for one"],
  ["typescript-service-006", "check", "worker_deploy", "", "it doesn't exist here, and the inspection asks for its check after a deploy"],
  ["typescript-service-007", "check", "vitest_test", "", "no code here has such a test, and the inspection asks for it"],
  ["typescript-service-008", "check", "vitest_test", "", "no code here has such a test, and the inspection asks for it"],
  ["typescript-service-009", "rule", "Read secrets only from Worker secret bindings, and keep secret names, not values, in `wrangler.jsonc` comments and the README.", "Read secrets only from Worker secret bindings.", "split into typescript-service-012"],
  ["typescript-service-009", "check", "gitleaks", "", "typescript-security-001 cites it for values in every file"],
  ["typescript-service-011", "check", "e2e", "", "names the folder and not a check"],
  ["typescript-service-011", "check", "check_test", "", "no project here has one in an e2e folder, and the inspection asks for one"],
  ["typescript-service-012", "added", "", "Keep secret names, not values, in `wrangler.jsonc` comments and the README.", "split from typescript-service-009"],
  ["typescript-testing-007", "rule", "Run unit tests with 100% branch, line, function, and statement coverage, and exclude only test files and test helper modules from the measured set.", "Run unit tests with 100% branch, line, function, and statement coverage.", "split into typescript-testing-015"],
  ["typescript-testing-007", "reason", "Every branch of the source runs in a test, and an exclusion can't hide production code.", "Every branch of the source runs in a test.", "split into typescript-testing-015"],
  ["typescript-testing-007", "check", "vitest_test", "", "cited as build_output_test, the only one on this repository's code"],
  ["typescript-testing-008", "check", "vitest_test", "", "it runs only on examples, and the inspection asks for it"],
  ["typescript-testing-008", "check", "workers = True", "", "an option of vitest_test, which the inspection asks for"],
  ["typescript-testing-009", "check", "stryker_test", "", "it passes with any value of thresholds.break, and the inspection asks for it"],
  ["typescript-testing-010", "check", "tsc_test", "", "it accepts a cast, and runs only on examples"],
  ["typescript-testing-012", "check", "e2e", "", "names the folder and not a check"],
  ["typescript-testing-012", "check", "check_test", "", "no project here has one in an e2e folder"],
  ["typescript-testing-014", "check", "schema_diff_test", "", "it doesn't exist here, and the inspection asks for such a test"],
  ["typescript-testing-015", "added", "", "Exclude only test files and test helper modules from the measured set of the coverage.", "split from typescript-testing-007"],
  ["ux-cli-agent-001", "rule", "Resolve output mode once in descending priority from explicit flags (`--json`, `--format`, or `--plain`), nonempty `AFAKT_OUTPUT`, recognized agent markers, and terminal detection.", "Resolve output mode in descending priority from explicit flags (`--json`, `--format`, or `--plain`), nonempty `AFAKT_OUTPUT`, recognized agent markers, and terminal detection.", "split into ux-cli-agent-014"],
  ["ux-cli-agent-009", "rule", "In JSON mode, report errors on `stderr` with a stable `code`, a `message`, a `hint` with the fix command, and an exit class.", "In JSON mode, report errors on `stderr` with a stable `code`, a `message`, a `hint`, and an exit class.", "split into ux-cli-agent-015"],
  ["ux-cli-agent-009", "reason", "Callers can handle a failure by code and show a next step.", "Callers can handle a failure by code.", "split into ux-cli-agent-015"],
  ["ux-cli-agent-014", "added", "", "Resolve output mode once for each invocation.", "split from ux-cli-agent-001"],
  ["ux-cli-agent-015", "added", "", "In JSON mode, put the command that fixes an error in its `hint`.", "split from ux-cli-agent-009"],
  ["ux-cli-human-004", "check", "the exit status in the error fixtures", "", "the fixtures don't exist, and the inspection asks for each status"],
  ["ux-cli-human-006", "check", "descriptions", "", "the fixture doesn't exist, and the inspection compares the help texts"],
  ["ux-cli-human-007", "rule", "Suggest the intended command when an unknown name has a likely correction.", "Suggest the intended command when an unknown name has a probable correction.", "Vale refuses \"likely\""],
  ["ux-cli-human-024", "check", "cancellation fixtures", "", "the fixtures don't exist, and the inspection covers a yes and a no"],
  ["ux-cli-human-025", "check", "piped output", "", "the fixture doesn't exist, and the inspection asks for the terminal check"],
  ["ux-cli-human-028", "added", "", "Pass each distinct value as its own argument, such as `afakt llm profile create claude-code primary`, and don't join two values into one argument. A joined value is fine in a flag for one existing item, such as `--llm claude-code:primary`, or where a convention exists already, such as for an image reference.", "the operator's decision of 2026-12-23"],
  ["ux-cli-human-029", "added", "", "Call the LLM gateway `llm` in every command name, flag, help string, and user-facing message, and never call it `gateway` alone.", "the operator's decision of 2026-12-23"],
  ["web-bff-001", "check", "schema_diff_test", "", "it doesn't exist here, and the inspection asks for such a test"],
  ["web-bff-005", "reason", "Cookie authentication needs a separate request-origin defense. [Web security guidance](https://cheatsheetseries.owasp.org/cheatsheets/Cross_Site_Request_Forgery_Prevention_Cheat_Sheet.html)", "Cookie authentication needs a separate request-origin defense. [Web security guidance](https://cheatsheetseries.owasp.org/cheatsheets/Cross-Site_Request_Forgery_Prevention_Cheat_Sheet.html)", "the old address of the page is wrong"],
  ["web-bff-010", "check", "vitest_test", "", "no client is here yet, and the inspection asks for its tests"],
]

const { dirname, join, relative } = posix
const KNOWLEDGE = "docs/src/content/docs/knowledge"
const FOLDERS = ["engineering", "design"].map(area => `${KNOWLEDGE}/${area}/rules`)
const BLOB = "https://github.com/tbhb-dev/afakt/blob/main/"
const COLUMNS = "id,level,rule,reason,enforced_by"
const HEADINGS = ["#purpose", "#scope", "#rules", "#how-its-checked", "#exceptions", "#related"]
const parser = unified().use(remark).use(gfm)

/** The rules file that replaces a standards page. Any other path has none. */
export function destination(path) {
  const [, area, topic] = /^docs\/src\/content\/docs\/knowledge\/(engineering|design)\/rules\/(.+?)(?:\/index)?\.md$/.exec(path) ?? []
  return topic && topic !== "index" ? `docs/src/rules/${area}/${topic}.yaml` : undefined
}

/** The guide for what a rules file has no place for, in the same area. */
function guide(yaml) {
  const [, , , area, ...topic] = yaml.split("/")
  return `${KNOWLEDGE}/${area}/guides/${topic.join("-").replace(/yaml$/, "md")}`
}

/** What a link in the file `from` leads to: a repository path and the rest of the link. Links to other sites have none. */
function resolve(url, from) {
  const local = url.startsWith(BLOB) ? url.slice(BLOB.length) : url
  if (/^(\/|\w+:)/.test(local)) return undefined
  const [, file, query, hash] = /^([^?#]*)(\?[^#]*)?(#.*)?$/.exec(local)
  return { path: local !== url ? file : file ? join(dirname(from), file) : from, query: query ?? "", hash: hash ?? "" }
}

/** The same link after the conversion of every page: rules are in the rules file, and other sections are in the guide. */
export function target(url, from) {
  const to = resolve(url, from)
  if (!to) return url
  const yaml = destination(to.path)
  if (!yaml) return to.path + to.query + to.hash
  return !to.hash || HEADINGS.includes(to.hash) ? yaml + to.query : guide(yaml) + to.query + to.hash
}

// Code comes first, so that a link inside it stays an example.
const LINK = /(`+)(?!`)[\s\S]*?(?<!`)\1(?!`)|(\]\()([^)\s]+)/g
const links = text => [...text.matchAll(LINK)].flatMap(match => match[3] ?? [])

/** The text with its links rewritten for its new place `to`, and for the pages that `gone` names. */
export function relink(text, from, to, gone) {
  return text.replace(LINK, (all, _code, open, url) => {
    const old = url && resolve(url, from)
    if (!old || (from === to && !gone.has(old.path))) return all
    const path = gone.has(old.path) ? target(url, from) : old.path + old.query + old.hash
    return open + (url.startsWith(BLOB) ? BLOB + path : relative(dirname(to), path))
  })
}

/** A rule's text with each link resolved, so that a text compares equal at its old and new place. */
export function canonical(text, from) {
  const show = node => {
    const inner = () => node.children.map(show).join("")
    if (node.type === "link") return `[${inner()}](${target(node.url, from)})`
    if (node.type === "root" || node.type === "paragraph") return inner()
    return node.type === "text" ? node.value : text.slice(node.position.start.offset, node.position.end.offset)
  }
  return show(parser.parse(text))
}

/** A standards page in parts: its fields, the nodes of each section, its HTML comments, and the cells of each rule. */
function standard(text, path) {
  const [head, front] = /^---\n([\s\S]*?)\n---\n/.exec(text)
  const body = text.slice(head.length)
  const raw = nodes => nodes.length ? body.slice(nodes[0].position.start.offset, nodes.at(-1).position.end.offset) : ""
  const sections = {}
  const comments = []
  let name = "Preface"
  for (const node of parser.parse(body).children) {
    if (node.type === "heading" && node.depth === 2) name = raw(node.children)
    else if (node.type === "html") comments.push(raw([node]))
    else if (node.depth !== 1) (sections[name] ??= []).push(node)
  }
  const cells = row => row.children.map(cell => raw(cell.children).replaceAll("\\|", "|"))
  const isRules = node => node.type === "table" && cells(node.children[0]).join().replaceAll("`", "").toLowerCase() === COLUMNS
  const tables = (sections.Rules ?? []).filter(isRules)
  if (tables.length !== 1) throw new Error(`${path}: expected one table of rules, not ${tables.length}`)
  const rules = tables[0].children.slice(1).map(cells).map(([id, level, rule, reason, check]) =>
    ({ id: id.replaceAll("`", ""), level: level.replaceAll("`", ""), rule, reason, check }))
  if (new Set(rules.map(({ id }) => id)).size < rules.length) throw new Error(`${path}: repeats a rule ID`)
  const [, list = ""] = /Retired IDs \(never reused\)([\s\S]*?)(?:\n#|$)/.exec(raw(sections.Rules)) ?? []
  const startsRetired = node => /^\W*Retired IDs/.test(raw([node]))
  const isRetired = (node, i, nodes) => startsRetired(node) || (i > 0 && startsRetired(nodes[i - 1]) && raw([node]) === "None.")
  sections.Rules = sections.Rules.filter((node, i, nodes) => !isRules(node) && !isRetired(node, i, nodes))
  return { fields: parse(front), sections, comments, rules, retired: list.match(/[a-z][a-z0-9-]*-\d{3}/g) ?? [], raw }
}

/** Each check in an `enforced_by` cell: a program, a link, `review`, or words that name something else. */
function oldChecks(cell, from) {
  const urls = links(cell).map(url => target(url, from))
  const rest = cell.replace(/\[([^\]]*)\]\([^)]*\)/g, (_, label) => label.includes("`") ? label : "").replace(/\([^)]*\)/g, "")
  return [...urls, ...rest.split(/,?\s+and\s+|,\s+/).map(words => words.trim()).filter(Boolean).flatMap(words =>
    /review/i.test(words) ? "review" : words.match(/(?<=`)[^`]+(?=`(?:[^`]*`[^`]*`)*[^`]*$)/g) ?? words)]
}

/** The rules of a page or a rules file by ID, in one form for both. */
function rows(text, path) {
  const row = ({ level, rule, reason }, checks) =>
    ({ level, rule: canonical(rule, path), reason: canonical(reason, path), checks: [...new Set(checks)] })
  const gone = ids => ids.map(id => [id, { level: "retired" }])
  if (path.endsWith(".md")) {
    const { rules, retired } = standard(text, path)
    return new Map([...rules.map(rule => [rule.id, row(rule, oldChecks(rule.check, path))]), ...gone(retired)])
  }
  const data = parse(text)
  return new Map([...Object.entries(data["x-afakt-rules"]).map(([id, rule]) => [id, row(rule, rule.verification.flatMap(
    ({ method, program, shows }) => [method === "test" ? program : "review", ...links(shows).map(url => target(url, path))]))]),
  ...gone(data["x-afakt-retired-rules"] ?? [])])
}

/** Every difference between the old pages and what's there now, as ID, field, old value and new value. */
export function compare(before, after) {
  const byTopic = files => new Map([...files].map(([path, text]) => [destination(path) ?? path, rows(text, path)]))
  const [old, now] = [byTopic(before), byTopic(after)]
  const found = []
  for (const topic of new Set([...old.keys(), ...now.keys()])) {
    const [was, is] = [old.get(topic), now.get(topic)]
    if (!was || !is) {
      found.push([topic, is ? "unexpected topic" : "missing topic", "", ""])
      continue
    }
    for (const id of new Set([...was.keys(), ...is.keys()])) {
      const [a, b] = [was.get(id), is.get(id)]
      if (!a || !b) found.push([id, a ? "missing" : "added", a?.rule ?? "", b?.rule ?? ""])
      else if (a.level === "retired" || b.level === "retired") {
        if (a.level !== b.level) found.push([id, "level", a.level, b.level])
      } else {
        for (const field of ["level", "rule", "reason"]) if (a[field] !== b[field]) found.push([id, field, a[field], b[field]])
        for (const check of a.checks) {
          if (!b.checks.some(name => name === check || name.endsWith(`:${check}`))) found.push([id, "check", check, ""])
        }
      }
    }
  }
  return { found, topics: old.size, rules: [...old.values()].reduce((sum, topic) => sum + topic.size, 0) }
}

const SMALL = new Set("a an the each every has is of that with and for to in on".split(" "))
const stems = text => new Set((text.toLowerCase().match(/[a-z0-9]{2,}/g) ?? []).filter(word => !SMALL.has(word)).map(word => word.slice(0, 6)))

const git = (...args) => execFileSync("git", args, { encoding: "utf8", maxBuffer: 64 << 20 })
const read = path => readFileSync(path, "utf8")
const isStandard = text => /^---\n(?:.*\n)*?type: Standard\n/.test(text)

/** Every file that can link to a rule. */
function tree() {
  const files = git("ls-files", "-co", "--exclude-standard", "--", "docs/src", "rules", "AGENTS.md", "README.md", "SECURITY.md")
  return new Map([...new Set(files.split("\n"))].filter(path => /\.(mdx?|yaml)$/.test(path) && existsSync(path)).map(path => [path, read(path)]))
}

/** The last version of a page as Markdown. */
function latest(path) {
  if (existsSync(path)) return read(path)
  const deleted = git("log", "-1", "--first-parent", "--diff-filter=D", "--format=%H", "--", path).trim()
  return git("show", `${deleted ? `${deleted}^` : "HEAD"}:${path}`)
}

/** Each standard as it was at the base commit, and each later one as it last was. */
function sources(files) {
  const base = git("ls-tree", "-r", "--name-only", BASE_COMMIT, "--", ...FOLDERS).split("\n")
  const later = git("log", "--first-parent", "--no-renames", "--diff-filter=A", "--format=", "--name-only", `${BASE_COMMIT}..HEAD`, "--", ...FOLDERS).split("\n")
  return new Map([...new Set([...base, ...later, ...files.keys()])].filter(destination)
    .map(path => [path, base.includes(path) ? git("show", `${BASE_COMMIT}:${path}`) : latest(path)]).filter(([, text]) => isStandard(text)))
}

function check() {
  const files = tree()
  const pages = [...files].filter(([path, text]) => destination(path) && isStandard(text))
  const topics = [...files].filter(([path]) => /^docs\/src\/rules\/.+\.yaml$/.test(path))
  const problems = [...pages.filter(([path]) => files.has(destination(path))).map(([path]) => `${path}: is still there beside its rules file`)]
  const { found, topics: count, rules } = compare(sources(files), new Map([...pages, ...topics]))
  for (const difference of found) {
    const entry = AUTHORIZED.find(known => difference.every((value, i) => value === known[i]))
    if (entry) console.log(`authorized: ${entry[0]} ${entry[1]}${entry[1] === "check" ? ` ${entry[2]}` : ""}: ${entry[4]}`)
    else problems.push(`not authorized: ${JSON.stringify(difference)}`)
  }
  for (const [path, text] of topics) {
    if (/^\s*# was:/m.test(text)) problems.push(`${path}: still has a "# was:" comment`)
    for (const [id, { rule, verification }] of Object.entries(parse(text)["x-afakt-rules"])) {
      for (const { method, shows } of verification) {
        const words = [...stems(shows)]
        const same = words.filter(word => stems(rule).has(word)).length / words.length
        if (method === "inspection" && same >= 0.7) console.log(`advice: ${id} shares ${Math.round(same * 100)}% of its words with the rule: ${shows}`)
      }
    }
  }
  for (const [path, text] of files) {
    for (const url of links(text)) {
      const to = resolve(url, path)?.path ?? ""
      if (destination(to) && !files.has(to)) problems.push(`${path}: links to ${to}, which moved to ${destination(to)}`)
    }
  }
  for (const folder of FOLDERS) {
    if (pages.some(([path]) => path.startsWith(folder))) continue
    if (existsSync(`${folder}/BUILD.bazel`)) problems.push(`${folder}/BUILD.bazel: delete it, because the folder has no standards`)
    if (read("docs/BUILD.bazel").includes(`//${folder}:`)) problems.push(`docs/BUILD.bazel: still names //${folder}`)
  }
  console.log(`Compared ${count} topics and ${rules} rules. ${problems.length} problems.\n${problems.join("\n")}
Before you merge a conversion: merge the current main. Keep both sides' AUTHORIZED entries and both sides' removals from
.vale/alerts.txt. Fix the links in the files that main converted. Delete a standards package that has no pages left. Then run
this check again, with //docs:records_test, //docs:links_test, //docs:sidebar_test, //docs:rules_page_test and //:vale_test.`)
  process.exitCode = problems.length ? 1 : 0
}

/** A new `x-afakt-id`: a UUIDv7 in base 32. */
function newId() {
  const random = BigInt(`0x${randomBytes(10).toString("hex")}`)
  let value = BigInt(Date.now()) << 80n | 7n << 76n | (random >> 4n & 0xfffn) << 64n | 2n << 62n | random >> 18n
  let id = ""
  for (let i = 0; i < 26; i++, value >>= 5n) id = "0123456789abcdefghjkmnpqrstvwxyz"[Number(value & 31n)] + id
  return id
}

const now = `${new Date().toISOString().slice(0, 19)}Z`
const redate = text => text.replace(/^---\n[\s\S]*?\n---\n/, front => /^updated:/m.test(front)
  ? front.replace(/^updated:.*$/m, `updated: "${now.slice(0, 10)}"`)
  : front.replace(/^(generated:\n(?: .*\n)*? {2}at:).*$/m, (_, start) => `${start} "${now}"`))

/** What a standards page becomes: its rules file, a guide if it needs one, and the text that has no place yet. */
export function split(text, path, gone) {
  const { fields, sections, comments, rules, retired, raw } = standard(text, path)
  const yaml = destination(path)
  const line = nodes => relink(raw(nodes).replace(/\s*\n\s*/g, " "), path, yaml, gone)
  // A scope's list or table goes to the guide, with the sentence before it and everything after it.
  const cut = sections.Scope.findIndex(node => node.type !== "paragraph" || raw([node]).endsWith(":"))
  const breakdown = sections.Scope.splice(cut < 0 ? Infinity : cut)
  const exceptions = sections.Exceptions.flatMap(node => node.type === "list" ? node.children.map(item => line(item.children)) : line([node]))
    .filter(text => !/^(Otherwise )?this standard has no exceptions\.$|^No other exceptions apply\.$/i.test(text))
  const rest = Object.entries({ Preface: sections.Preface, Scope: breakdown, Rules: sections.Rules, "How it's checked": sections["How it's checked"] })
    .filter(([, nodes]) => nodes?.length)
  const keepsGuide = rest.some(([, nodes]) => nodes.some(node => node.type !== "paragraph"))
  const status = fields.status === "active" ? "approved" : fields.status
  const shared = { title: fields.title.replace(/ standard$/, ""), description: fields.description }
  const doc = new Document({
    type: "Rules", ...shared, "x-afakt-id": newId(), "x-afakt-rules-status": status,
    "x-afakt-scope": line(sections.Scope),
    "x-afakt-rules": Object.fromEntries(rules.map(({ id, level, rule, reason }) =>
      [id, { level, rule: relink(rule, path, yaml, gone), reason: relink(reason, path, yaml, gone), verification: [] }])),
    ...retired.length && { "x-afakt-retired-rules": retired },
    ...exceptions.length && { "x-afakt-exceptions": exceptions },
    ...keepsGuide && { "x-afakt-relations": { "explained-by": [relative(dirname(yaml), guide(yaml))] } },
  })
  for (const { id, check } of rules) doc.getIn(["x-afakt-rules", id]).items.at(-1).key.commentBefore = ` was: ${check}`
  const files = new Map([[yaml, `---\n${doc.toString({ lineWidth: 0 })}`]])
  if (keepsGuide) {
    const front = { type: "Guide", ...shared, "x-afakt-id": newId(), "x-afakt-guide-status": status,
      generated: { by: "process:convert-rules", at: now, ...Array.isArray(fields.generated) && { "x-afakt-contributors": fields.generated } } }
    const body = rest.map(([name, nodes]) => [`## ${name}`, ...nodes.map(node => raw([node]))].join("\n\n"))
    files.set(guide(yaml), `---\n${stringify(front, { lineWidth: 0 }).replace(/\bat: (\S+Z)$/gm, 'at: "$1"')}---\n\n# ${shared.title}\n\n${relink([...comments, ...body].join("\n\n"), path, guide(yaml), gone)}\n`)
  }
  const purpose = raw(sections.Purpose ?? [])
  const known = stems(fields.description)
  const homeless = [
    ...[...stems(purpose)].some(word => !known.has(word)) ? [["Purpose", purpose]] : [],
    ...keepsGuide ? [] : [...comments.map(comment => ["a comment", comment]), ...rest.map(([name, nodes]) => [name, raw(nodes)])],
  ]
  return { files, homeless, count: rules.length }
}

function convert(topics) {
  const gone = new Set(topics.map(topic => FOLDERS.map(folder => `${folder}/${topic}.md`).find(existsSync) ?? topic))
  for (const path of gone) {
    const { files, homeless, count } = split(read(path), path, gone)
    console.log(`${path}: ${count} rules`)
    for (const [file, text] of files) {
      mkdirSync(dirname(file), { recursive: true })
      writeFileSync(file, text)
      console.log(`Wrote ${file}.${file.endsWith(".md") ? " Edit it, and fold what checks a rule into the rule's verification." : ""}`)
    }
    for (const [name, text] of homeless) console.log(`Has no place yet, from ${name}:\n${text}`)
    rmSync(path)
    const folder = dirname(path)
    if (!FOLDERS.includes(folder) && !readdirSync(folder).some(file => file.endsWith(".md"))) rmSync(folder, { recursive: true })
  }
  for (const [path, text] of tree()) {
    const changed = relink(text, path, path, gone)
    if (changed !== text) writeFileSync(path, path.startsWith("docs/src/content/docs/") ? redate(changed) : changed)
  }
}

function relate() {
  for (const path of sources(tree()).keys()) {
    const yaml = destination(path)
    const { sections, raw } = standard(latest(path), path)
    if (!existsSync(yaml)) {
      console.log(`${path}: isn't converted yet`)
      continue
    }
    const doc = parseDocument(read(yaml))
    const at = ["x-afakt-relations", "see-also"]
    const related = new Set(doc.getIn(at)?.toJSON())
    for (const url of links(raw(sections.Related))) {
      const to = target(url, path).split("#")[0]
      if (to.startsWith("docs/src/rules/")) related.add(relative(dirname(yaml), to))
      else if (to.startsWith("https://")) related.add(url)
      else console.log(`${yaml}: no relation for ${to}. Keep it in a guide, or leave it out.`)
    }
    related.delete(basename(yaml))
    if (related.size) doc.setIn(at, [...related])
    writeFileSync(yaml, doc.toString({ lineWidth: 0 }))
  }
}

if (basename(process.argv[1]) === "convert-rules.mjs") {
  process.chdir(process.env.BUILD_WORKSPACE_DIRECTORY)
  const [command, ...topics] = process.argv.slice(2)
  if (command === "convert" && topics.length) convert(topics)
  else if (command === "check") check()
  else if (command === "relate") relate()
  else throw new Error("usage: convert TOPIC... | check | relate")
}
