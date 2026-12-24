// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// What each frontmatter `status` means, by document type. The frontmatter
// schema sets which values each type allows. Every allowed value needs a
// meaning here, so the status popover can explain it. The sidebar marks a page
// whose status has `mark`, because its design may not match the code.

const lifecycle = {
  draft: { label: "Draft", variant: "caution", meaning: "This page is still being written. It may change, and parts of it may not match how afakt works yet." },
  stable: { label: "Stable", variant: "success", meaning: "This page is complete and matches how afakt works." },
  deprecated: { label: "Deprecated", variant: "danger", meaning: "This page describes something afakt no longer uses or recommends. It stays for reference." },
}

const architecture = {
  ...lifecycle,
  draft: { ...lifecycle.draft, mark: true, meaning: "This page describes the design afakt is building toward. The code doesn't match it yet." },
  stable: { ...lifecycle.stable, meaning: "The code matches the design this page describes." },
}

const design = {
  draft: { label: "Draft", variant: "caution", meaning: "This design is still under discussion and isn't decided." },
  decided: { label: "Decided", variant: "success", meaning: "This design is decided. Changes to it need a new decision." },
  superseded: { label: "Superseded", variant: "note", meaning: "A newer design replaced this one. It stays as history." },
}

const term = {
  draft: { label: "Draft", variant: "caution", meaning: "This word or its meaning isn't settled yet." },
  approved: { label: "Approved", variant: "success", meaning: "Use this word with this meaning." },
  retired: { label: "Retired", variant: "danger", meaning: "Don't use this word in new text. The page stays so that old links work." },
}

const process = {
  wip: { label: "In progress", variant: "note", meaning: "This page isn't finished. Parts of it are missing." },
  draft: { label: "Draft", variant: "caution", meaning: "This page is finished, but nobody has approved it. You can try it. Check each result." },
  approved: { label: "Approved", variant: "success", meaning: "A review accepted this page. You can rely on it." },
  retired: { label: "Retired", variant: "danger", meaning: "Don't use this page. It stays so that old links work." },
}

const requirement = {
  wip: { label: "In progress", variant: "note", meaning: "This requirement isn't finished. Something in it is undecided." },
  draft: { label: "Draft", variant: "caution", meaning: "This requirement is finished, but nobody has approved it." },
  approved: { label: "Approved", variant: "success", meaning: "afakt has to do this." },
  retired: { label: "Retired", variant: "danger", meaning: "afakt no longer has to do this. The page stays so that old links work." },
}

const constraint = {
  wip: { label: "In progress", variant: "note", meaning: "This constraint isn't finished. Something in it is undecided." },
  draft: { label: "Draft", variant: "caution", meaning: "This constraint is finished, but nobody has approved it." },
  approved: { label: "Approved", variant: "success", meaning: "This limit holds, and afakt has to work within it." },
  retired: { label: "Retired", variant: "danger", meaning: "This limit no longer holds. The entry stays so that old links work." },
}

const system = {
  wip: { label: "In progress", variant: "note", meaning: "This description isn't finished. Something in it is undecided." },
  draft: { label: "Draft", variant: "caution", meaning: "This description is finished, but nobody has approved it." },
  approved: { label: "Approved", variant: "success", meaning: "This system is a part of the finished product." },
  retired: { label: "Retired", variant: "danger", meaning: "This system is no longer a part of the product. The page stays so that old links work." },
}

const need = {
  wip: { label: "In progress", variant: "note", meaning: "This need isn't finished. Something in it is undecided." },
  draft: { label: "Draft", variant: "caution", meaning: "This need is finished, but nobody has approved it." },
  approved: { label: "Approved", variant: "success", meaning: "afakt has to meet this need." },
  retired: { label: "Retired", variant: "danger", meaning: "afakt no longer has to meet this need. It stays so that old links work." },
}

export const statuses = {
  default: lifecycle,
  Process: process,
  Procedure: process,
  Rules: process,
  Guide: process,
  Requirement: requirement,
  Need: need,
  Constraint: constraint,
  System: system,
  Fault: {
    wip: { label: "In progress", variant: "note", meaning: "This page isn't finished. Parts of it are missing." },
    draft: { label: "Draft", variant: "caution", meaning: "This page is finished, but nobody has approved it. Check a step before you rely on it." },
    approved: { label: "Approved", variant: "success", meaning: "A review accepted this page. The fault can still happen." },
    retired: { label: "Retired", variant: "danger", meaning: "This fault can't happen anymore. The page stays so that old links work." },
  },
  RFC: {
    wip: { label: "In progress", variant: "note", meaning: "People are still writing this proposal. Parts of it are missing." },
    draft: { label: "Draft", variant: "caution", meaning: "This proposal is ready for a decision. Don't build from it yet." },
    approved: { label: "Approved", variant: "success", meaning: "This proposal has approval. Its results are moving to pages of their own." },
    retired: { label: "Retired", variant: "danger", meaning: "This proposal is over. Don't build from it. The page stays so that old links work." },
  },
  Term: term,
  "Term Alias": term,
  Architecture: {
    ...process,
    wip: { ...process.wip, mark: true, meaning: "This design still has open decisions. Don't build from it yet." },
    draft: { ...process.draft, mark: true, meaning: "This design is settled, but the code may not match it yet." },
    approved: { ...process.approved, meaning: "A review accepted this page, and it matches the code." },
  },
  "Architecture Overview": architecture,
  "Design Draft": design,
  "Design Appendix": design,
  Standard: {
    draft: { label: "Draft", variant: "caution", meaning: "This standard is proposed and not yet in force." },
    active: { label: "Active", variant: "success", meaning: "This standard is in force. Follow it." },
    deprecated: { label: "Deprecated", variant: "danger", meaning: "This standard is no longer in force." },
  },
  "Component Reference": {
    draft: { label: "Draft", variant: "caution", meaning: "This component is still being designed. Don't use it yet." },
    experimental: { label: "Experimental", variant: "note", meaning: "You can use this component, but it may change without notice." },
    preview: { label: "Preview", variant: "tip", meaning: "This component is close to stable, but its details may still change." },
    stable: { label: "Stable", variant: "success", meaning: "This component is ready to use, and changes to it stay compatible." },
    deprecated: { label: "Deprecated", variant: "danger", meaning: "Don't use this component in new work." },
  },
  "Incident Report": {
    open: { label: "Open", variant: "danger", meaning: "This incident is still happening." },
    mitigated: { label: "Mitigated", variant: "caution", meaning: "The impact has stopped, but the cause isn't fixed yet." },
    resolved: { label: "Resolved", variant: "success", meaning: "The cause is fixed, and the incident is over." },
  },
  Spike: {
    "not-started": { label: "Not started", variant: "note", meaning: "Nobody has started this spike yet." },
    started: { label: "Started", variant: "note", meaning: "This spike is in progress." },
    blocked: { label: "Blocked", variant: "danger", meaning: "This spike can't go on until something else changes." },
    partial: { label: "Partial", variant: "caution", meaning: "This spike answered some of its questions and stopped." },
    complete: { label: "Complete", variant: "success", meaning: "This spike answered its questions." },
    invalid: { label: "Invalid", variant: "danger", meaning: "This spike's results don't hold, so don't rely on them." },
  },
}

/** A page's status and last-change date. Knowledge base types have a status key of their own, and `generated.at`. */
export function attributes(data) {
  const key = `x-afakt-${data.type?.toLowerCase().replaceAll(" ", "-")}-status`
  const value = data.status ?? data[key]
  // Older pages have a list in `generated`, and a list's own `at` is a function.
  const at = Array.isArray(data.generated) ? undefined : data.generated?.at
  return { state: value && status(data.type, value), updated: data.updated ?? at?.slice(0, 10) }
}

/** The label, badge variant and meaning for a page's status. Throws when the status has no meaning. */
export function status(type, value) {
  const found = (statuses[type] ?? statuses.default)[value]
  if (!found) throw new Error(`No meaning for status "${value}" on type "${type}". Add one in @afakt/starlight-theme/status.mjs.`)
  return found
}
