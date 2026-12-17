const received = '2026-12-14T13:08:00Z'
const sample = '2026-12-14T14:21:00Z'

export const examples = {
  epic: {
    id: 'EP-314', title: 'Resume interrupted exports',
    long: 'Resume interrupted exports across regions without uploading verified segments a second time',
    fields: ['A resumed export matches the original checksum.', 'Person · Lena Ortiz', { Verified: 6, Outstanding: 0 }, '2027-01-15'],
    relation: 'Initiative · Reliable data delivery', evidence: 'All child checks passed on a clean runner.',
    check: 'Review the segment manifest', result: 'Accepted after a successful failover drill.',
  },
  estimate: {
    id: 'EST-84', title: 'Export retry budget',
    long: 'Rebuild manifests and verify checksums for archived exports restored from cold storage',
    fields: ['3.5', 'Person · Sal Gupta', 'Engineer days', 'scope-17'],
    relation: 'Issue · Verify restored exports', evidence: 'Median of three comparable restores.',
    check: 'Confirm archive size', result: 'A revised forecast includes the storage migration.',
  },
  feature: {
    id: 'FT-219', title: 'Retry only failed segments',
    long: 'Retry only segments that failed verification after reconnecting to a partially restored workspace',
    fields: ['Verified segments keep their original hashes.', 'Agent · Finch', 'Recover without restarting the export', 'criteria-08'],
    relation: 'Epic · Resume interrupted exports', evidence: 'The reconnect test preserved every verified hash.',
    check: 'Review the reconnect test', result: 'Released to all workspaces.',
  },
  feedback: {
    id: 'FB-619', title: 'Retry clears the progress display',
    long: 'When a large export reconnects, the progress display stays blank until the next segment finishes',
    fields: ['People restart a transfer that is still running.', 'Person · Mina Park', 'Support inbox', received],
    relation: 'Product · Sky Route', evidence: 'Support reproduced the blank display in a test workspace.',
    check: 'Replay the interrupted transfer', result: 'Support confirmed the progress display persists.',
  },
  flag: {
    id: 'FL-73', title: 'exports.resume',
    long: 'exports.cross_region_recovery.verify_manifest_before_resuming_archived_segments',
    fields: ['0% of pilot workspaces', 'Person · Jo Bell', 'Restart the full transfer', 'rule-14'],
    relation: 'Production · Export worker', evidence: 'Pilot workspaces passed the fallback drill.',
    check: 'Review pilot readiness', result: 'Removed the rule after migration.',
  },
  'glossary-term': {
    id: 'TERM-42', title: 'Lease',
    long: 'Exclusive execution lease for a runner attached to a regional recovery pool',
    fields: ['A time-limited reservation of a runner slot for one run.', 'Person · Eli Chen', 'Scheduling', 'r4'],
    relation: 'Related term · Runner slot', evidence: 'The scheduler handbook uses this meaning.',
    check: 'Check usage with the scheduling team', result: 'Replaced by runner reservation.',
  },
  host: {
    id: 'HOST-28', title: 'runner-east-04',
    long: 'runner-east-04.archive-integrity.recovery-pool.production.internal',
    fields: [{ Free: 4, Requested: 2 }, 'Person · Jo Bell', sample, 'Apple silicon · 32 GB'],
    relation: 'Current leases · None', evidence: 'Free capacity covers the pending requests.',
    check: 'Resample slot availability', result: 'Released all leases and removed from rotation.',
    alarm: 'Cooling failed. Move active leases before shutdown.',
  },
  improvement: {
    id: 'IMP-58', title: 'Jitter will reduce retry collisions',
    long: 'Randomizing the first retry after a regional outage will halve simultaneous writes to the manifest store',
    fields: ['Concurrent manifest writes', 'Agent · Kestrel', '1.2% of transfers', 'gen-27'],
    relation: 'Workflow · Restore archive / Metric · Collision rate', evidence: 'A person outside the maker team reviews the comparison.',
    check: 'Review the baseline sample', result: 'One day after adoption the rate fell from 3% to 1.2%.',
  },
  incident: {
    id: 'INC-92', title: 'Exports stalled in the east region',
    long: 'Export workers stopped committing completed segments after the east region switched to its standby manifest store',
    fields: ['Customers cannot download new exports.', 'Person · Mina Park', 'Route writes to the primary store', received],
    relation: 'Problem · Standby rejects writes', evidence: 'Fault node · Standby writer / Detector · Commit lag / Runbook · Restore writes',
    check: 'Verify write throughput', result: 'Writes recovered for an hour and the failover regression passed.',
    alarm: 'Automatic failover exhausted. Restore writes before queued exports expire.',
  },
  initiative: {
    id: 'IN-19', title: 'Improve export reliability',
    long: 'Keep scheduled exports available during planned maintenance across all regional storage clusters',
    fields: ['99.95% successful exports', 'Person · Lena Ortiz', '98.7% successful exports', '2027-03-31'],
    relation: 'Roadmap · Reliable data delivery', evidence: 'The baseline covers the previous quarter.',
    check: 'Confirm the reporting window', result: 'Successful exports reached 99.97% for the quarter.',
  },
}

export const updated = '2026-12-14T14:22:00Z'
export const next = '2026-12-14T15:00:00Z'
