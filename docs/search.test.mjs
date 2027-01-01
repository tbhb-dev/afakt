// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import assert from "node:assert/strict"
import { existsSync, globSync, readFileSync } from "node:fs"
import { basename, resolve } from "node:path"
import { fold } from "./src/records/filter.ts"
import { pathToFileURL } from "node:url"
import { text } from "./src/records/text.ts"
import { folder, read } from "./terms.mjs"

// Pagefind expects a browser.
globalThis.fetch = async url => new Response(readFileSync(new URL(String(url).split("?")[0])))
globalThis.document = { currentScript: null, querySelector: () => ({ getAttribute: () => "en" }) }
const basePath = pathToFileURL(resolve("docs/dist/pagefind")).href + "/"
const { destroy, options, search } = await import(basePath + "pagefind.js")

const command = name => `/manual/reference/commands/afakt/${name}/`
const term = name => `/knowledge/terms/${name}/`
const rule = name => `/knowledge/engineering/rules/${name}/`
const requirement = name => `/knowledge/engineering/requirements/${name}/`
const [start, exec, run, config] = ["afakt-server-start.1", "afakt-workload-exec.1", "afakt-workload-run.1", "afakt.toml.5"].map(command)

// Typical searches, each with the pages that answer it.
const AUDIT = {
  "secret-store-locked": ["/knowledge/engineering/architecture/secrets/failures/", command("afakt-secret-create.1")],
  "AFAKT_STORAGE_ASSETS": [start, config, command("afakt-workload.1"), "/manual/explanation/workloads/storage/"],
  "park": [term("workspace-suspension")],
  "SVID": [term("spiffe-verifiable-identity-document")],
  "commit message": [rule("commit-identity")],
  "egress": ["/knowledge/engineering/architecture/workloads/network-egress/", term("egress-mediator"), term("egress-floor")],
  "exec": [exec],
  "exec -i": [exec],
  "--rm": [run],
  "--json": ["afakt-workload-list.1", "afakt-workload-view.1", "afakt-secret-list.1", "afakt-secret-view.1", "afakt-next-worker-join.1", "afakt-next-worker-token-create.1", "afakt-next-worker-token-list.1", "afakt-next-worker-token-delete.1"].map(command),
  "125": [exec, run],
  "126": [exec, run],
  "exit code 126": [exec, run],
  "run a command": [exec, run],
  "--image": [run, command("afakt-workload-create.1")],
  "server-lock-lost": [start],
  "where is the database": [start],
  "postgres": [start],
  "db": [start],
  "config file": [config, command("afakt-config.1")],
  "door": [term("model-endpoint")],
  "supervisor link": [term("supervisor-server-connection")],
  "ACP": [term("agent-client-protocol")],
  "CA": [term("workload-certificate-authority")],
  "guest image": [term("vm-image")],
  "install": ["/manual/reference/commands/afaktup/afaktup.1/"],
  "table name": [rule("database")],
  "naming tables": [rule("database")],
  "troubleshoot": ["/knowledge/engineering/faults/"],
}
const RULES = {
  "exit codes": "errors-and-exit-codes",
  "frontmatter": "frontmatter",
  "temporary files": "temporary-files",
  "shell-005": "shell",
  "shellcheck": "shell",
  "database migration": "database",
  "go layout": "go/layout",
  "markdown links": "markdown-links",
  "naming": "naming",
  "review severity": "review-severity",
  "go-cli-003": "go/cli",
}

// The place of the first right page among the first ten, or Infinity.
async function place(text, pages) {
  for (const page of pages) {
    assert.ok(existsSync(`docs/dist${page}index.html`), `The site has no ${page}. Name the page that answers the search "${text}" now.`)
  }
  await options({ basePath, baseUrl: "/" })
  const { results } = await search(text)
  const found = await Promise.all(results.slice(0, 10).map(result => result.data()))
  for (const { url, meta } of found) assert.ok(meta.section, `${url} has no section in the search for "${text}"`)
  const at = found.findIndex(({ url }) => pages.includes(url))
  return at < 0 ? Infinity : at + 1
}
// Scores change with the parts of the index that Pagefind has loaded, so start again without any.
async function fresh(text, pages) {
  await destroy()
  return place(text, pages)
}

const audit = new Map()
for (const [text, pages] of Object.entries(AUDIT)) audit.set(text, await fresh(text, pages))
console.log("Place of the right page:", Object.fromEntries(audit))
const answered = [...audit.values()].filter(at => at <= 3).length
console.log(`Audit: ${answered} of ${audit.size} in the first three`)
assert.equal(audit.size, 29)
assert.ok(answered >= 22, `Only ${answered} of 29 audit searches have a right page in the first three`)
for (const text of ["--rm", "--json", "exec -i", "exit code 126", "troubleshoot"]) assert.ok(audit.get(text) <= 3, `${text}: place ${audit.get(text)}`)

for (const [text, name] of Object.entries(RULES)) {
  const at = await fresh(text, [rule(name)])
  assert.ok(at <= 3, `The rule ${name} has place ${at} in the search for "${text}"`)
}

const load = pattern => globSync(pattern).map(file => read(file, readFileSync(file, "utf8")))
const names = load(`${folder}*.md`).flatMap(({ file, data }) => {
  const of = data.type === "Term Alias" ? data["x-afakt-relations"]["alias-of"][0] : file
  return [data.title, ...(data["x-afakt-synonyms"] ?? []).map(({ label }) => label)].map(name => [name, term(basename(of, ".md"))])
})
assert.ok(names.length > 0)
const lost = []
for (const [name, page] of names) {
  const at = await fresh(name, [page])
  if (at !== 1) lost.push(`${name}: ${page} has place ${at}`)
}
assert.deepEqual(lost, [], "A search for a name of a term lists its page first")
console.log(`Terms: ${names.length} names first`)

const requirements = load("docs/src/requirements/**/*.yaml").map(({ file, data }) => {
  const id = file.replaceAll("\\", "/").replace(/^docs\/src\/requirements\/|\.yaml$/g, "")
  return { page: requirement(id), id: basename(id), title: text("Requirement", data).replaceAll("`", "") }
})
assert.ok(requirements.length > 0)
for (const key of ["title", "id"]) {
  const missing = []
  for (const each of requirements) if (await place(each[key], [each.page]) > 5) missing.push(each.page)
  console.log(`Requirements by ${key}: ${requirements.length - missing.length} of ${requirements.length} in the first five`)
  assert.ok(missing.length <= requirements.length / 10, `Not in the first five by ${key}: ${missing.join(", ")}`)
}

// A search for a catalog's name returns its list, even one whose only other words are in the title band.
for (const [name, page] of [
  ["needs", "/knowledge/product/needs/"],
  ["constraints", "/knowledge/engineering/constraints/"],
  ["requirements", "/knowledge/engineering/requirements/"],
  ["systems", "/knowledge/engineering/systems/"],
  ["faults", "/knowledge/engineering/faults/"],
  ["rules", "/knowledge/engineering/rules/"],
  ["design rules", "/knowledge/design/rules/"],
  ["schemas", "/knowledge/engineering/schemas/"],
  ["terms", "/knowledge/terms/"],
]) {
  await destroy()
  await options({ basePath, baseUrl: "/" })
  const { results } = await search(name)
  const found = await Promise.all(results.map(result => result.data()))
  const at = found.findIndex(({ url }) => url === page)
  assert.ok(at >= 0, `A search for "${name}" returns ${page}`)
  assert.ok(found[at].meta.section, `${page} has no section in the search for "${name}"`)
  console.log(`List of ${name}: place ${at + 1} of ${found.length}`)
}

for (const [label, pattern, prefix, titleOf] of [
  ["Needs", "docs/src/needs/*.yaml", "/knowledge/product/needs/", data => data.title],
  ["Constraints", "docs/src/constraints/*.yaml", "/knowledge/engineering/constraints/", data => text("Constraint", data).replaceAll("`", "")],
]) {
  const items = load(pattern).map(({ file, data }) => {
    const id = basename(file, ".yaml")
    return { page: `${prefix}${id}/`, id, title: titleOf(data) }
  })
  assert.ok(items.length > 0, label)
  for (const key of ["title", "id"]) {
    const lost = []
    for (const each of items) {
      const at = await place(each[key], [each.page])
      if (at !== 1) lost.push(`${each.id}: place ${at}`)
    }
    console.log(`${label} by ${key}: ${items.length - lost.length} of ${items.length} first`)
    assert.deepEqual(lost, [], `A search for a ${label.toLowerCase()} ${key} lists its page first`)
  }
}

// So does the page of each system but afakt, whose page is the list. Where a term has the same name, it comes right after.
const parts = new Map(load("docs/src/systems/*.yaml").map(({ file, data }) => [basename(file, ".yaml"), data]))
const up = id => parts.get(id)["x-afakt-relations"]?.["part-of"][0]
const address = id => up(id) ? `${address(basename(up(id), ".yaml"))}${id}/` : "/knowledge/engineering/systems/"
const taken = new Set(names.map(([name]) => fold(name)))
for (const [id, { title }] of [...parts].filter(([id]) => up(id))) {
  for (const name of new Set([id, title])) {
    const want = taken.has(fold(name)) ? 2 : 1
    assert.equal(await place(name, [address(id)]), want, `A search for "${name}" lists the page of the system in place ${want}`)
  }
}
