// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import { satteri } from "@astrojs/markdown-satteri"
import react from "@astrojs/react"
import starlight from "@astrojs/starlight"
import asMarkdown from "@afakt/starlight-as-markdown"
import registry from "./src/markdown-components.mjs"
import breadcrumbs from "@afakt/starlight-breadcrumbs"
import frontmatter from "@afakt/starlight-frontmatter"
import diagrams from "@afakt/starlight-d2"
import lightbox from "@afakt/starlight-lightbox"
import links from "@afakt/starlight-links"
import theme from "@afakt/starlight-theme"
import { readdirSync, readFileSync } from "node:fs"
import { parse } from "yaml"
import inlineDiagrams from "./src/inline-diagrams.mjs"
import pagefindGuard from "./src/pagefind-guard.mjs"
import writeSearchIndex from "./src/pagefind-index.mjs"
import scopeDesignCss from "./src/scope-design-css.mjs"

// Each language folder under Standards is a sidebar group. Starlight would label it
// with the folder name, so label it from its index page's title, such as "Go" for
// "Go standard". Pages and folders keep Starlight's order, and new ones need no entry here.
const standards = "development/standards"
const standardsDir = new URL(`./src/content/docs/${standards}/`, import.meta.url)
const title = dir => parse(/^---\n([\s\S]*?)\n---/.exec(readFileSync(new URL(`${dir}/index.md`, standardsDir), "utf8"))[1]).title
const standardsItems = [
  { slug: standards },
  ...readdirSync(standardsDir, { withFileTypes: true })
    .filter(entry => entry.isDirectory() || (/\.mdx?$/.test(entry.name) && !/^index\.mdx?$/.test(entry.name)))
    .map(entry => entry.isDirectory()
      ? { name: entry.name, item: {
          label: title(entry.name).replace(/ standard$/, ""),
          collapsed: true,
          items: [{ autogenerate: { directory: `${standards}/${entry.name}`, collapsed: true } }],
        } }
      : { name: entry.name.replace(/\.mdx?$/, ""), item: { slug: `${standards}/${entry.name.replace(/\.mdx?$/, "")}` } })
    .sort((a, b) => a.name.localeCompare(b.name))
    .map(({ item }) => item),
]

// The security pages, in reading order. Starlight would label each set with its folder name.
const security = "knowledge/engineering/security"
const securityItems = [
  { label: "Overview", slug: security },
  { label: "Threat model", collapsed: true, items: [{ autogenerate: { directory: `${security}/threat-model` } }] },
  ...[
    ["Threats", "threats"], ["Controls", "controls"], ["Host guarantees", "guarantees"], ["Boundaries", "boundaries"],
    ["Trust zones", "zones"], ["Threat actors", "actors"], ["Assumptions", "assumptions"], ["Assets", "assets"],
  ].map(([label, name]) => ({
    label, collapsed: true, items: [{ autogenerate: { directory: `${security}/${name}`, collapsed: true } }],
  })),
]

// The pages stay in one folder, so a page can change groups and keep its address.
const workloads = dir => [
  { label: "Overview", slug: dir },
  ...[
    ["Basics", ["model", "lifecycle", "supervision", "identity", "containment", "add-ons"]],
    ["VM", ["vm-init", "vm-images", "vm-disks", "vm-hardening", "vm-control-api"]],
    ["Container", ["container-images", "container-init", "container-filesystem", "container-hardening", "security-presets", "command-execution"]],
    ["Network", ["network-egress", "network-ingress", "network-policies", "network-credentials", "process-identity"]],
    ["Systems", ["macos-vmm", "linux-vmm", "windows-vmm"]],
    ["The code today", ["command-path"]],
  ].map(([label, names]) => ({ label, collapsed: true, items: names.map(name => ({ slug: `${dir}/${name}` })) })),
]

// Each folder under Components is a sidebar group. Starlight would label it with
// the folder name, so give it a sentence-case label instead.
const components = "development/design/components"
const componentGroups = readdirSync(new URL(`./src/content/docs/${components}/`, import.meta.url), { withFileTypes: true })
  .filter(entry => entry.isDirectory())
  .map(entry => entry.name)
  .sort()
  .map(name => ({
    label: name[0].toUpperCase() + name.slice(1).replaceAll("-", " "),
    collapsed: true,
    items: [{ autogenerate: { directory: `${components}/${name}`, collapsed: true } }],
  }))

// Each request for comments is a group with its number, because more pages can join its index.
const rfcs = dir => readdirSync(new URL(`./src/content/docs/${dir}/`, import.meta.url), { withFileTypes: true })
  .filter(entry => entry.isDirectory() && /^\d{4}-/.test(entry.name))
  .map(entry => entry.name)
  .sort()
  .map(name => ({
    label: `${name.slice(0, 4)} ${name[5].toUpperCase()}${name.slice(6).replaceAll("-", " ")}`,
    collapsed: true,
    items: [{ autogenerate: { directory: `${dir}/${name}`, collapsed: true } }],
  }))

export default {
  // Keep Starlight’s shared stylesheet linked on every built page.
  vite: {
    build: { cssCodeSplit: false },
    css: { postcss: { plugins: [scopeDesignCss()] } },
    // The design packages ship TypeScript sources, which Vite must transform.
    ssr: { noExternal: ["@afakt/ui", "@afakt/tokens"] },
  },
  markdown: { processor: satteri({ features: { definitionList: true } }) },
  integrations: [react(), inlineDiagrams(), pagefindGuard(), writeSearchIndex(starlight({
    title: "afakt",
    customCss: ["@afakt/tokens/tokens.css", "./src/diagram.css"],
    // Pages opt in to previous and next links with `prev` and `next` in frontmatter.
    pagination: false,
    sidebar: [
      {
        label: "Development",
        collapsed: true,
        items: [
          { label: "Architecture", collapsed: true, items: [{ autogenerate: { directory: "development/architecture", collapsed: true } }] },
          { label: "Standards", collapsed: true, items: standardsItems },
          {
            label: "Design",
            collapsed: true,
            items: [
              { label: "Patterns", collapsed: true, items: [{ autogenerate: { directory: "development/design/patterns" } }] },
              { label: "Components", collapsed: true, items: [{ slug: components }, ...componentGroups] },
            ],
          },
        ],
      },
      {
        label: "Knowledge",
        collapsed: true,
        items: [
          {
            label: "Engineering",
            collapsed: true,
            items: [
              {
                label: "Architecture",
                collapsed: true,
                items: [
                  { label: "Workloads", collapsed: true, items: workloads("knowledge/engineering/architecture/workloads") },
                  { label: "Secrets", collapsed: true, items: [{ autogenerate: { directory: "knowledge/engineering/architecture/secrets", collapsed: true } }] },
                ],
              },
              { label: "Faults", collapsed: true, items: [{ autogenerate: { directory: "knowledge/engineering/faults" } }] },
              { label: "Security", collapsed: true, items: securityItems },
            ],
          },
          {
            label: "Design",
            collapsed: true,
            items: [
              { label: "Overview", slug: "knowledge/design" },
              { label: "Foundations", collapsed: true, items: [{ autogenerate: { directory: "knowledge/design/foundations" } }] },
              { label: "Content", collapsed: true, items: [{ autogenerate: { directory: "knowledge/design/content", collapsed: true } }] },
              { label: "Data visualization", collapsed: true, items: [{ autogenerate: { directory: "knowledge/design/data/visualization", collapsed: true } }] },
            ],
          },
          { label: "Policies", collapsed: true, items: [{ autogenerate: { directory: "knowledge/policies", collapsed: true } }] },
          {
            label: "Processes",
            collapsed: true,
            items: [{ label: "Fault management", collapsed: true, items: [{ autogenerate: { directory: "knowledge/processes/fault-management" } }] }],
          },
          { label: "RFCs", collapsed: true, items: rfcs("knowledge/rfcs") },
        ],
      },
      {
        label: "Explanation",
        collapsed: true,
        items: [
          { label: "Workloads", collapsed: true, items: [{ autogenerate: { directory: "explanation/workloads", collapsed: true } }] },
        ],
      },
      {
        label: "Reference",
        collapsed: true,
        items: [
          { label: "Commands", collapsed: true, items: [{ autogenerate: { directory: "reference/commands/afakt" } }] },
        ],
      },
    ],
    routeMiddleware: "./src/design-tabs.ts",
    plugins: [
      frontmatter, links(parse), diagrams, theme, lightbox, breadcrumbs,
      asMarkdown({ origin: "https://docs.afakt.dev", registry }),
    ],
  }))],
}
