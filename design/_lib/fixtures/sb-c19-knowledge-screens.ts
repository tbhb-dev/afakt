export const start = '2026-09-02T15:00:00Z'
export const change = '2026-12-08T17:30:00Z'
export const sync = '2026-12-13T18:42:00Z'
export const oldRule = 'A maintainer must approve the release candidate before distribution.'
export const newRule = 'Public releases require approval from both a maintainer and the release lead.'
export const standard = {
  id: 'STD-18', title: 'Release checks', revision: 'r4', state: 'Active',
  updated: start, fields: { Rule: oldRule, Owner: 'Client team', 'Effective revision': 'Required reviewers · r4' },
  relationship: 'Release review', history: 'Mira Chen clarified reviewer eligibility.', evidence: oldRule,
}
export const question = 'Who approves a release candidate?'
export const successor = 'Who approves a public release?'
export const records = [
  ['STD-18', 'Release checks', 'Standard', 'Delivery', 'Project guide', 'Active', 'Required reviewers', newRule],
  ['TERM-7', 'Release', 'Glossary', 'Delivery', 'Team wiki', 'Active', 'Distribution', 'A release is a signed build made available to players.', 'Shipment'],
  ['TERM-9', 'Release', 'Glossary', 'Controls', 'Team wiki', 'Active', 'Input events', 'Release ends a held input when the player lifts a key.', 'Key up'],
  ['DEC-31', question, 'Decision', 'Delivery', 'Team wiki', 'Decided', 'Private releases', oldRule],
  ['STD-18 r4', 'Release checks', 'Standard', 'Delivery', 'Project guide', 'Retired', 'Required reviewers', oldRule],
  ['GUIDE-8', 'Release recovery', 'Guide', 'Delivery', 'Project guide', 'Draft', 'Restore a build', 'Stop distribution if the release manifest differs from the signed build.'],
  ['MEM-42', 'Release checklist', 'Agent memory', 'Delivery', 'Client assistant', 'Retained', 'Review coverage', 'Check both approvals for a public release.'],
  ['GUIDE-11', 'Release notes', 'Guide', 'Delivery', 'Project guide', 'Active', 'Player notices', 'Publish a release summary with each store update.', '', 'Ground Control'],
  ['TERM-14', 'Build', 'Glossary', 'Delivery', 'Team wiki', 'Active', 'Artifacts', 'A compiled version of the game.', 'Binary'],
]
export const paths = [
  ['Review · Store submission · Closed', 'cites', 'Standard · Release checks · Retired', 'The review quotes Required reviewers, STD-18 r4.'],
  ['Standard · Release checks · Retired', 'cites', 'Decision · Release approval · Decided', 'Required reviewers follows DEC-31 for private builds.'],
  ['Runbook · Restore a build · Active', 'cites', 'Decision · Release approval · Decided', 'Before restoring a build, confirm maintainer approval under DEC-31.'],
  ['Incident · Missing build · Resolved', 'uses', 'Runbook · Restore a build · Active', 'Mira restored the signed build using the recovery checklist.'],
]
