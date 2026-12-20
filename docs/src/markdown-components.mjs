// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import { readFileSync } from "node:fs"
import { parse, builtinResolvers } from "react-docgen"
import { dark, light } from "@afakt/tokens/values"
import { luminance } from "@afakt/tokens/luminance"

const text = value => ({ type: "text", value })
const paragraph = children => ({ type: "paragraph", children })
const bold = value => ({ type: "strong", children: [text(value)] })
const line = value => paragraph([bold(value)])
const code = value => ({ type: "inlineCode", value })
const table = rows => ({
  type: "table",
  children: rows.map(row => ({
    type: "tableRow",
    children: row.map(value => ({
      type: "tableCell", children: [typeof value === "string" ? text(value) : value],
    })),
  })),
})

function raw({ imports, source }) {
  const path = imports.get(source)
  if (!path?.startsWith("@afakt/ui/") || !path.endsWith("?raw")) throw new Error("Unknown source " + source)
  return readFileSync(new URL(import.meta.resolve(path.slice(0, -4))), "utf8")
}

function PropsTable(props) {
  const { of } = props
  const docs = parse(raw(props), {
    filename: of + ".tsx", resolver: new builtinResolvers.FindAllDefinitionsResolver(),
  })
  const doc = docs.find(d => d.displayName === of)
  if (!doc) throw new Error("Unknown component " + of)
  const rows = [["Prop", "Type", "Required", "Default", "Description"]]
  for (const [name, prop] of Object.entries(doc.props ?? {})) {
    if (!prop.tsType) continue
    rows.push([code(name), code(prop.tsType.raw || prop.tsType.name), prop.required ? "Yes" : "No",
      prop.defaultValue ? code(prop.defaultValue.value) : "", prop.description ?? ""])
  }
  return table(rows)
}

function TokenTable({ prefix, contrast }) {
  const names = Object.keys(light).filter(name => name.startsWith(prefix + "."))
  const rows = [["Token", "Light", "Dark"]]
  if (contrast) rows[0].push("Light on " + contrast, "Dark on " + contrast)
  for (const name of names) {
    const values = [light, dark].map(mode => mode[name])
    const row = [code(name), ...values.map(v => code(typeof v === "string" ? v : JSON.stringify(v)))]
    if (contrast) {
      for (const mode of [light, dark]) {
        const colors = [mode[name], mode[contrast]]
        if (!colors.every(color => /^#[\da-f]{6}$/i.test(color))) {
          row.push("")
          continue
        }
        const [a, b] = colors.map(luminance).sort((x, y) => y - x)
        row.push(((a + 0.05) / (b + 0.05)).toFixed(2) + ":1")
      }
    }
    rows.push(row)
  }
  return table(rows)
}

function slot(name, children) {
  if (!name) return children
  const body = children.some(node => node.type === "paragraph") ? children : [paragraph(children)]
  return [line(name === "do" ? "Do" : "Don’t"), ...body]
}

// Only these live previews can be represented by their enclosing Example's TSX.
export const previews = [
  "AlarmBadgeHandling", "AlarmBadgePriorities", "AlarmsByPriority", "BlockedByChild", "BuildDurations",
  "BuildLog", "ButtonActions", "ButtonLink", "ButtonLoading", "ButtonPrimary", "ChangedFiles",
  "CheckGroups", "CheckSections", "CountWithUnit", "CountsByArea", "DeliveryUnknown",
  "EvidenceCardMismatch", "FailedChecksByJob", "FeedCheckLog", "FlagInProse", "HoldMergeQueue",
  "IdentifiersInProse", "IssueLinks", "IssueRoute", "IssuesShell", "JobCounts", "LinkToAttempt",
  "MergeQueueRecovery", "QualifiedReadings", "QueueAgeEndLabels", "QueueAgeInRange", "QueueAgeTrend",
  "QueueAgeWithMarkers", "QueueDepthSparklines", "QueuedRuns", "ReleaseChecks", "ReleaseCountdown",
  "ReleaseRunCard", "ReleaseRunRow", "RetryConfig", "RetryExecuting", "RetryIconButton", "RetryNotes",
  "RetryRequest", "RetryThread", "RetryUnavailable", "ReviewHistory", "Reviewers", "RunContact",
  "RunModes", "RunTabs", "RunTimes", "RunToolbar", "RunnerSlotTimeline", "RunnerSlotsAgainstTarget",
  "SearchShortcut", "ShortTimeout", "SignedIn", "StaleRoute", "StaleRuns", "TimeoutChange",
  "TimeoutChangeSplit", "UploadProgress", "WithheldByHandling", "WorkStates",
]

export default {
  ...Object.fromEntries(previews.map(name => [name, () => text(name)])),
  Example: props => ({
    type: "code", lang: "tsx", value: raw(props)
      .replace(/^(\/\/ (SPDX-License-Identifier|Copyright).*\n)+\n?/, "")
      .replace(/from '\.\.?\/[\w/-]+'/g, "from '@afakt/ui'").trimEnd(),
  }),
  PropsTable,
  TokenTable,
  DoDont: ({ rule, children }) => [line(rule), ...children],
  Fragment: props => slot(props.slot, props.children),
  Button: props => slot(props.slot, [{ type: "strong", children: props.children }]),
  TermHelp: ({ term, definition }) => text(term + " — " + definition),
  AlarmBadge: ({ priority, count, cause }) => text("P" + priority + " · " + count + " · " + cause),
  IconButtonName: ({ label }) => text(label),
  RetryLimitField: props => slot(props.slot, [code("<RetryLimitField guided={" + props.guided + "} />")]),
  a: ({ href, children, image }) => ({
    type: "link", url: href === "tokenFile" ? image(href) : href, children,
  }),
}
